package main

// Mises à jour du Raspberry Pi depuis l'administration. L'appli regarde la dernière version
// publiée sur GitHub (au démarrage puis toutes les 6 heures) ; le bouton « Mettre à jour »
// dépose une demande que le service root exécute avec l'installateur de cette version
// (empreinte SHA-256 vérifiée), comme la commande d'installation tapée à la main.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const depotGitHub = "constantseg/diaporama-vo"

var adresseDerniereVersion = "https://api.github.com/repos/" + depotGitHub + "/releases/latest"

type MiseAJour struct {
	mu         sync.Mutex
	disponible string
	verifiee   time.Time
	erreur     string
}

type etatMiseAJour struct {
	Installee  string    `json:"installee"`
	Disponible string    `json:"disponible"` // vide : à jour, ou pas encore vérifié
	Verifiee   time.Time `json:"verifiee"`
	Erreur     string    `json:"erreur,omitempty"`
}

func (m *MiseAJour) Etat() etatMiseAJour {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := etatMiseAJour{Installee: version, Verifiee: m.verifiee, Erreur: m.erreur}
	if plusRecente(m.disponible, version) {
		e.Disponible = m.disponible
	}
	return e
}

func derniereVersion(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adresseDerniereVersion, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "DiaporamaVO/"+version)
	rep, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub répond %s", rep.Status)
	}
	var r struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(rep.Body).Decode(&r); err != nil {
		return "", err
	}
	v := strings.TrimPrefix(r.Tag, "v")
	if numeros(v) == nil {
		return "", fmt.Errorf("numéro de version inattendu : %q", r.Tag)
	}
	return v, nil
}

func (m *MiseAJour) verifier(ctx context.Context) {
	ctx, annuler := context.WithTimeout(ctx, 30*time.Second)
	defer annuler()
	v, err := derniereVersion(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.verifiee = time.Now()
	if err != nil {
		m.erreur = err.Error()
		log.Printf("vérification des mises à jour : %v", err)
		return
	}
	m.disponible, m.erreur = v, ""
}

// surveiller vérifie au démarrage (après une minute, le temps que le réseau soit là),
// puis toutes les 6 heures.
func (m *MiseAJour) surveiller() {
	time.Sleep(time.Minute)
	for {
		m.verifier(context.Background())
		time.Sleep(6 * time.Hour)
	}
}

// numeros : « 2026.12.02-10 » → [2026 12 2 10] ; nil si le format ne convient pas.
func numeros(v string) []int {
	parties := strings.FieldsFunc(v, func(r rune) bool { return r == '.' || r == '-' })
	if len(parties) != 4 {
		return nil
	}
	n := make([]int, len(parties))
	for i, p := range parties {
		x, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		n[i] = x
	}
	return n
}

// plusRecente : a est une version postérieure à b (« 2026.12.02-10 » après « 2026.12.02-9 »).
func plusRecente(a, b string) bool {
	na, nb := numeros(a), numeros(b)
	if na == nil || nb == nil {
		return false
	}
	for i := range na {
		if na[i] != nb[i] {
			return na[i] > nb[i]
		}
	}
	return false
}

// apiVerifierMiseAJour : bouton « Vérifier maintenant ».
func (a *Appli) apiVerifierMiseAJour(w http.ResponseWriter, r *http.Request) {
	a.miseAJour.verifier(r.Context())
	envoyerJSON(w, a.miseAJour.Etat())
}
