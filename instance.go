package main

// Une seule instance à la fois. Si une autre version de Diaporama VO occupe déjà
// le port (ancienne version restée ouverte), la nouvelle l'arrête et prend sa place :
// sinon le vendeur verrait l'ancienne page en croyant utiliser la nouvelle.

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

// Version affichée en bas de la page d'accueil. Les versions publiées sur GitHub
// la fixent à la compilation (-ldflags "-X main.version=…") ; sinon, la changer à chaque paquet livré.
var version = "2026.12.02-1"

type infoInstance struct {
	Nom     string `json:"nom"`
	Version string `json:"version"`
}

// quiEcoute regarde ce qui répond sur l'adresse : une version de Diaporama VO
// (vide si elle est trop ancienne pour le dire), ou un autre programme.
func quiEcoute(adresse string) (diaporama bool, versionAutre string) {
	client := &http.Client{Timeout: 3 * time.Second}
	if rep, err := client.Get(adresse + "/api/version"); err == nil {
		var info infoInstance
		err := json.NewDecoder(rep.Body).Decode(&info)
		rep.Body.Close()
		if err == nil && info.Nom == "DiaporamaVO" {
			return true, info.Version
		}
	}
	// Les premières versions n'avaient pas /api/version : on reconnaît leur page d'accueil.
	if rep, err := client.Get(adresse + "/admin"); err == nil {
		corps, _ := io.ReadAll(io.LimitReader(rep.Body, 1<<20))
		rep.Body.Close()
		if strings.Contains(string(corps), "Diaporama VO") || strings.Contains(string(corps), "Envoyer au diaporama") {
			return true, ""
		}
	}
	return false, ""
}

// ecouter ouvre le port. Renvoie nil, nil si la même version tourne déjà.
func ecouter(hotePort, adresseLocale string) (net.Listener, error) {
	ecoute, err := net.Listen("tcp", hotePort)
	if err == nil {
		return ecoute, nil
	}
	diaporama, versionAutre := quiEcoute(adresseLocale)
	if !diaporama {
		return nil, fmt.Errorf("le port %s est déjà utilisé par un autre programme.\n"+
			"Fermez ce programme, ou lancez Diaporama VO sur un autre port (option -port 8643).", hotePort)
	}
	if versionAutre == version {
		log.Printf("Diaporama VO %s tourne déjà : ouverture de la page", version)
		return nil, nil
	}
	if versionAutre == "" {
		versionAutre = "ancienne"
	}
	log.Printf("une autre version de Diaporama VO (%s) tourne déjà : arrêt pour la remplacer par %s", versionAutre, version)
	demanderArret(adresseLocale)
	arreterAutresInstances()

	for i := 0; i < 20; i++ {
		time.Sleep(500 * time.Millisecond)
		if ecoute, err = net.Listen("tcp", hotePort); err == nil {
			return ecoute, nil
		}
	}
	return nil, fmt.Errorf("une ancienne version de Diaporama VO tourne encore et n'a pas pu être arrêtée.\n%s", consigneArret)
}

// demanderArret : les versions qui ont /api/arreter s'arrêtent proprement.
func demanderArret(adresse string) {
	req, _ := http.NewRequest("POST", adresse+"/api/arreter", nil)
	req.Header.Set("X-Diaporama", "arreter")
	if rep, err := (&http.Client{Timeout: 3 * time.Second}).Do(req); err == nil {
		rep.Body.Close()
	}
}

// apiArreter : seulement depuis le PC lui-même. L'en-tête X-Diaporama empêche
// qu'une page web visitée par le vendeur l'envoie à sa place (le navigateur ne
// peut pas ajouter cet en-tête sans autorisation du serveur).
func apiArreter(w http.ResponseWriter, r *http.Request) {
	hote, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(hote); ip == nil || !ip.IsLoopback() || r.Header.Get("X-Diaporama") != "arreter" {
		erreur(w, 403, "interdit")
		return
	}
	envoyerJSON(w, map[string]bool{"ok": true})
	log.Printf("arrêt demandé par une nouvelle version")
	go func() {
		time.Sleep(200 * time.Millisecond)
		quitter()
	}()
}
