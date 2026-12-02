// Diaporama VO : affiche les véhicules d'occasion du garage et ses publicités sur un écran.
// Les annonces arrivent depuis La Centrale et Ouest-France Auto grâce au favori
// « Envoyer au diaporama », cliqué par le vendeur dans son navigateur.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

//go:embed web
var fichiersWeb embed.FS

const tailleMaxMedia = 300 << 20 // 300 Mo, pour les vidéos

type Appli struct {
	stock     *Stock
	dossier   string
	medias    string
	adresse   string
	port      int
	automate  *Automate
	acces     *Acces
	ecrans    Ecrans
	demandes  string // dossier des demandes au service root (Raspberry Pi), vide ailleurs
	miseAJour MiseAJour
}

func main() {
	port := flag.Int("port", 8642, "port d'écoute")
	localSeulement := flag.Bool("local", false, "refuser aussi le diaporama aux autres appareils du réseau")
	flag.Bool("reseau", false, "sans effet : le diaporama est toujours visible sur le réseau (option des premières versions)")
	pasDeNavigateur := flag.Bool("sans-navigateur", false, "ne pas ouvrir la page d'accueil au démarrage")
	diaporama := flag.Bool("diaporama", false, "ouvrir le diaporama au démarrage")
	dossierChoisi := flag.String("donnees", "", "dossier des données (par défaut : « donnees » à côté du programme)")
	demandes := flag.String("demandes", "", "dossier où déposer les demandes au service système (redémarrage), sur un Raspberry Pi")
	flag.Parse()

	dossier := *dossierChoisi
	if dossier == "" {
		dossier = dossierDonnees()
	} else if !inscriptible(dossier) {
		log.Fatalf("impossible d'écrire dans %s", dossier)
	}
	medias := filepath.Join(dossier, "medias")
	journal, err := os.OpenFile(filepath.Join(dossier, "journal.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		log.SetOutput(io.MultiWriter(os.Stderr, journal))
	}

	// Le diaporama est visible des autres appareils du réseau ; l'administration
	// reste réservée à ce PC (voir acces.go).
	hote := "0.0.0.0"
	if *localSeulement {
		hote = "127.0.0.1"
	}
	adresseLocale := fmt.Sprintf("http://127.0.0.1:%d", *port)

	ecoute, err := ecouter(fmt.Sprintf("%s:%d", hote, *port), adresseLocale)
	if err != nil {
		log.Print(err)
		alerte(err.Error())
		return
	}
	if ecoute == nil {
		// La même version tourne déjà (double-clic une deuxième fois) : on ouvre juste la page.
		ouvrirNavigateur(adresseLocale + "/admin")
		return
	}

	stock, err := OuvrirStock(filepath.Join(dossier, "etat.json"))
	if err != nil {
		log.Fatalf("lecture de etat.json : %v", err)
	}
	acces, err := OuvrirAcces(filepath.Join(dossier, "acces.json"))
	if err != nil {
		log.Fatal(err)
	}
	app := &Appli{stock: stock, dossier: dossier, medias: medias, adresse: adresseLocale, port: *port, automate: &Automate{}, acces: acces, demandes: *demandes}
	app.lancerAutomate()
	if app.demandes != "" {
		go app.miseAJour.surveiller()
	}

	log.Printf("Diaporama VO %s démarré sur %s (données : %s)", version, adresseLocale, dossier)
	if !*pasDeNavigateur {
		go ouvrirNavigateur(adresseLocale + "/admin")
	}
	if *diaporama {
		go ouvrirNavigateur(adresseLocale + "/diaporama")
	}
	log.Fatal(http.Serve(ecoute, app.routes()))
}

// dossierDonnees : le dossier « donnees » à côté du programme, pour qu'une simple
// copie du dossier suffise à tout sauvegarder. Si on ne peut pas y écrire
// (programme rangé dans « Program Files »), on se rabat sur le dossier de l'utilisateur.
func dossierDonnees() string {
	if exe, err := os.Executable(); err == nil {
		d := filepath.Join(filepath.Dir(exe), "donnees")
		if inscriptible(d) {
			return d
		}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	d := filepath.Join(base, "DiaporamaVO")
	if !inscriptible(d) {
		log.Fatalf("impossible d'écrire dans %s", d)
	}
	return d
}

func inscriptible(dossier string) bool {
	if os.MkdirAll(filepath.Join(dossier, "medias"), 0o755) != nil {
		return false
	}
	essai := filepath.Join(dossier, ".essai")
	if os.WriteFile(essai, nil, 0o644) != nil {
		return false
	}
	os.Remove(essai)
	return true
}

func quitter() { os.Exit(0) }

func ouvrirNavigateur(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("impossible d'ouvrir le navigateur : %v", err)
	}
}

func (a *Appli) routes() http.Handler {
	web, _ := fs.Sub(fichiersWeb, "web")
	m := http.NewServeMux()

	page := func(nom string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, web, nom)
		}
	}
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin", http.StatusFound)
	})
	m.HandleFunc("GET /admin", page("admin.html"))
	m.HandleFunc("GET /diaporama", page("diaporama.html"))
	m.HandleFunc("GET /importer", page("importer.html"))
	m.HandleFunc("GET /connexion", page("connexion.html"))
	m.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(web)))
	m.Handle("GET /medias/", http.StripPrefix("/medias/", http.FileServer(http.Dir(a.medias))))

	m.HandleFunc("GET /api/etat", a.apiEtat)
	m.HandleFunc("GET /api/programme", a.apiProgramme)
	m.HandleFunc("GET /api/favori", a.apiFavori)
	m.HandleFunc("POST /api/import", a.apiImport)
	m.HandleFunc("POST /api/zoomcar", a.apiZoomcar)
	m.HandleFunc("GET /api/version", func(w http.ResponseWriter, r *http.Request) {
		envoyerJSON(w, infoInstance{Nom: "DiaporamaVO", Version: version})
	})
	m.HandleFunc("POST /api/arreter", apiArreter)
	m.HandleFunc("GET /api/connexion", a.apiConnexionEtat)
	m.HandleFunc("POST /api/connexion", a.apiConnexion)
	m.HandleFunc("POST /api/connexion/code", a.apiDemanderCode)
	m.HandleFunc("POST /api/connexion/premiere", a.apiPremiere)
	m.HandleFunc("POST /api/deconnexion", a.apiDeconnexion)
	m.HandleFunc("POST /api/motdepasse", a.apiMotDePasse)
	m.HandleFunc("GET /api/sauvegarde", a.apiSauvegarde)
	m.HandleFunc("POST /api/restauration", a.apiRestauration)
	m.HandleFunc("POST /api/ecran/rapport", a.apiRapportEcran)
	m.HandleFunc("GET /api/ecran", a.apiEcran)
	m.HandleFunc("POST /api/systeme/{action}", a.apiSysteme)
	m.HandleFunc("POST /api/miseajour/verifier", a.apiVerifierMiseAJour)
	m.HandleFunc("POST /api/vehicules/{id}", a.apiVehicule)
	m.HandleFunc("POST /api/ordre", a.apiOrdre)
	m.HandleFunc("POST /api/pubs", a.apiAjouterPub)
	m.HandleFunc("POST /api/pubs/{id}", a.apiModifierPub)
	m.HandleFunc("DELETE /api/pubs/{id}", a.apiSupprimerPub)
	m.HandleFunc("POST /api/reglages", a.apiReglages)
	m.HandleFunc("POST /api/logo", a.apiLogo)
	m.HandleFunc("GET /api/demarrage", func(w http.ResponseWriter, r *http.Request) {
		envoyerJSON(w, map[string]bool{"actif": demarrageActif(), "possible": runtime.GOOS == "windows"})
	})
	m.HandleFunc("POST /api/demarrage", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Actif bool `json:"actif"`
		}
		if err := lireJSON(r, &req); err != nil {
			erreur(w, 400, err.Error())
			return
		}
		if err := changerDemarrage(req.Actif); err != nil {
			erreur(w, 500, err.Error())
			return
		}
		envoyerJSON(w, map[string]bool{"actif": demarrageActif()})
	})
	return a.filtrer(m)
}

func envoyerJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	json.NewEncoder(w).Encode(v)
}

func erreur(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"erreur": msg})
}

func lireJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 10<<20)).Decode(v)
}

func (a *Appli) apiEtat(w http.ResponseWriter, r *http.Request) {
	maintenant := time.Now()
	a.stock.Lire(func(e *Etat) {
		// Jamais null : l'administration attend une liste, même vide (installation neuve).
		pubs := append(make([]*Pub, 0, len(e.Pubs)), e.Pubs...)
		sort.SliceStable(pubs, func(i, j int) bool { return pubs[i].Ordre < pubs[j].Ordre })
		envoyerJSON(w, map[string]any{
			"reglages":       e.Reglages,
			"vehicules":      e.Fiches(maintenant),
			"pubs":           pubs,
			"dernierImport":  e.DernierImport,
			"version":        e.Version,
			"auto":           a.automate.Etat(),
			"versionAppli":   version,
			"adressesReseau": adressesReseau(),
			"port":           a.port,
			"systeme":        runtime.GOOS,
			"ecrans":         a.rapportsEcrans(),
			"actionsSysteme": a.demandes != "",
			"miseAJour":      a.miseAJour.Etat(),
			"connexion": map[string]bool{
				"defini": a.acces.Defini(),
				"local":  local(r),
			},
		})
	})
}

func (a *Appli) apiProgramme(w http.ResponseWriter, r *http.Request) {
	maintenant := time.Now()
	reponse := map[string]any{
		// la page se recharge toute seule quand l'appli a été mise à jour
		"versionAppli": version,
		// le jour fait partie de la version : une pub qui expire à minuit disparaît
		"jour": maintenant.Format("2006-01-02"),
	}
	// Le code pour choisir le mot de passe ne s'affiche que sur l'écran de cette machine.
	if local(r) {
		if code := a.acces.CodeEcran(); code != "" {
			var adresses []string
			for _, ip := range adressesReseau() {
				adresses = append(adresses, fmt.Sprintf("http://%s:%d/admin", ip, a.port))
			}
			reponse["configuration"] = map[string]any{"code": code, "adresses": adresses, "premiere": !a.acces.Defini()}
		}
	}
	a.stock.Lire(func(e *Etat) {
		reponse["reglages"] = e.Reglages
		reponse["elements"] = e.Programme(maintenant)
		reponse["version"] = e.Version
		envoyerJSON(w, reponse)
	})
}

// apiFavori renvoie le code du favori « Envoyer au diaporama », avec la bonne adresse.
func (a *Appli) apiFavori(w http.ResponseWriter, r *http.Request) {
	src, err := fichiersWeb.ReadFile("web/favori.js")
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	code := strings.ReplaceAll(string(src), "__ADRESSE__", a.adresseVue(r))
	envoyerJSON(w, map[string]string{"code": minifier(code)})
}

// minifier retire les commentaires et les retours à la ligne pour tenir dans un favori.
func minifier(code string) string {
	var lignes []string
	for _, l := range strings.Split(code, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "//") {
			continue
		}
		lignes = append(lignes, l)
	}
	return strings.Join(lignes, " ")
}

func (a *Appli) apiImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Source    string    `json:"source"`
		NomSite   string    `json:"nomSite"` // pour un site pas encore dans la liste
		Page      string    `json:"page"`    // adresse de la page où le favori a été cliqué
		Vehicules []Annonce `json:"vehicules"`
	}
	if err := lireJSON(r, &req); err != nil {
		erreur(w, 400, "données illisibles : "+err.Error())
		return
	}
	if !reIDSite.MatchString(req.Source) {
		erreur(w, 400, "site non reconnu : "+req.Source)
		return
	}
	if len(req.Vehicules) == 0 {
		erreur(w, 400, "aucun véhicule trouvé sur la page")
		return
	}
	res, err := a.stock.Importer(req.Source, req.Vehicules)
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	// Premier import depuis un nouveau site : il rejoint la liste de la page d'accueil.
	a.stock.Modifier(func(e *Etat) error {
		e.Reglages.ajouterSite(req.Source, req.NomSite, req.Page)
		return nil
	})
	log.Printf("import %s : %+v", req.Source, res)
	var nom string
	a.stock.Lire(func(e *Etat) { nom = e.Reglages.nomSite(req.Source) })
	envoyerJSON(w, map[string]any{"recus": res.Recus, "nouveaux": res.Nouveaux, "modifies": res.Modifies, "disparus": res.Disparus, "site": nom})
}

// apiZoomcar lance tout de suite la récupération automatique (bouton « Mettre à jour maintenant »).
func (a *Appli) apiZoomcar(w http.ResponseWriter, r *http.Request) {
	ctx, annuler := context.WithTimeout(r.Context(), 5*time.Minute)
	defer annuler()
	res, err := a.recupererZoomcar(ctx)
	if err != nil {
		erreur(w, 502, err.Error())
		return
	}
	envoyerJSON(w, res)
}

func (a *Appli) apiVehicule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Masque bool `json:"masque"`
	}
	if err := lireJSON(r, &req); err != nil {
		erreur(w, 400, err.Error())
		return
	}
	id := r.PathValue("id")
	err := a.stock.Modifier(func(e *Etat) error {
		for _, v := range e.Vehicules {
			if v.ID == id {
				v.Masque = req.Masque
				return nil
			}
		}
		return fmt.Errorf("véhicule introuvable")
	})
	if err != nil {
		erreur(w, 404, err.Error())
		return
	}
	envoyerJSON(w, map[string]bool{"ok": true})
}

// apiOrdre reçoit la liste des identifiants (véhicules ou pubs) dans le nouvel ordre.
func (a *Appli) apiOrdre(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Type string   `json:"type"`
		IDs  []string `json:"ids"`
	}
	if err := lireJSON(r, &req); err != nil {
		erreur(w, 400, err.Error())
		return
	}
	pos := map[string]int{}
	for i, id := range req.IDs {
		pos[id] = i + 1
	}
	a.stock.Modifier(func(e *Etat) error {
		if req.Type == "pubs" {
			for _, p := range e.Pubs {
				if n, ok := pos[p.ID]; ok {
					p.Ordre = n
				}
			}
			return nil
		}
		for _, v := range e.Vehicules {
			if n, ok := pos[v.ID]; ok {
				v.Ordre = n
			}
		}
		return nil
	})
	envoyerJSON(w, map[string]bool{"ok": true})
}

var extensionsImage = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true}
var extensionsVideo = map[string]bool{".mp4": true, ".webm": true}

// enregistrerFichier copie le fichier envoyé dans le dossier des médias, sous un nom unique.
func (a *Appli) enregistrerFichier(r *http.Request, champ string) (nom, ext string, err error) {
	f, entete, err := r.FormFile(champ)
	if err != nil {
		return "", "", fmt.Errorf("aucun fichier reçu")
	}
	defer f.Close()
	ext = strings.ToLower(filepath.Ext(entete.Filename))
	if !extensionsImage[ext] && !extensionsVideo[ext] {
		return "", "", fmt.Errorf("format non pris en charge (%s) : utilisez une image JPG/PNG ou une vidéo MP4", ext)
	}
	nom = nouvelID() + ext
	dst, err := os.Create(cheminMedia(a.medias, nom))
	if err != nil {
		return "", "", err
	}
	defer dst.Close()
	if _, err := io.Copy(dst, f); err != nil {
		return "", "", err
	}
	return nom, ext, nil
}

func (a *Appli) apiAjouterPub(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, tailleMaxMedia)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		erreur(w, 400, "fichier trop gros ou illisible (300 Mo maximum)")
		return
	}
	nom, ext, err := a.enregistrerFichier(r, "fichier")
	if err != nil {
		erreur(w, 400, err.Error())
		return
	}
	p := &Pub{ID: nouvelID(), Fichier: nom, Type: "image", Duree: 8, Active: true}
	if extensionsVideo[ext] {
		p.Type = "video"
	}
	_, entete, _ := r.FormFile("fichier")
	p.Nom = strings.TrimSuffix(entete.Filename, filepath.Ext(entete.Filename))
	a.stock.Modifier(func(e *Etat) error {
		for _, autre := range e.Pubs {
			p.Ordre = max(p.Ordre, autre.Ordre)
		}
		p.Ordre++
		e.Pubs = append(e.Pubs, p)
		return nil
	})
	envoyerJSON(w, p)
}

func (a *Appli) apiModifierPub(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Nom    *string `json:"nom"`
		Duree  *int    `json:"duree"`
		Active *bool   `json:"active"`
		Fin    *string `json:"fin"`
	}
	if err := lireJSON(r, &req); err != nil {
		erreur(w, 400, err.Error())
		return
	}
	id := r.PathValue("id")
	err := a.stock.Modifier(func(e *Etat) error {
		for _, p := range e.Pubs {
			if p.ID != id {
				continue
			}
			if req.Nom != nil {
				p.Nom = *req.Nom
			}
			if req.Duree != nil && *req.Duree >= 2 && *req.Duree <= 120 {
				p.Duree = *req.Duree
			}
			if req.Active != nil {
				p.Active = *req.Active
			}
			if req.Fin != nil {
				p.Fin = *req.Fin
			}
			return nil
		}
		return fmt.Errorf("publicité introuvable")
	})
	if err != nil {
		erreur(w, 404, err.Error())
		return
	}
	envoyerJSON(w, map[string]bool{"ok": true})
}

func (a *Appli) apiSupprimerPub(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var fichier string
	a.stock.Modifier(func(e *Etat) error {
		garde := e.Pubs[:0]
		for _, p := range e.Pubs {
			if p.ID == id {
				fichier = p.Fichier
				continue
			}
			garde = append(garde, p)
		}
		e.Pubs = garde
		return nil
	})
	if fichier != "" {
		os.Remove(cheminMedia(a.medias, fichier))
	}
	envoyerJSON(w, map[string]bool{"ok": true})
}

func (a *Appli) apiReglages(w http.ResponseWriter, r *http.Request) {
	var req Reglages
	if err := lireJSON(r, &req); err != nil {
		erreur(w, 400, err.Error())
		return
	}
	a.stock.Modifier(func(e *Etat) error {
		req.Logo = e.Reglages.Logo // le logo change par /api/logo
		req.DureeVehicule = min(max(req.DureeVehicule, 3), 120)
		req.PubTousLes = min(max(req.PubTousLes, 1), 50)
		req.Sites = nettoyerSites(req.Sites)
		req.Animations = reglageAnimations(req.Animations)
		req.Resolution = reglageResolution(req.Resolution)
		e.Reglages = req
		return nil
	})
	envoyerJSON(w, map[string]bool{"ok": true})
}

func (a *Appli) apiLogo(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		erreur(w, 400, "image trop grosse ou illisible")
		return
	}
	nom, ext, err := a.enregistrerFichier(r, "fichier")
	if err != nil {
		erreur(w, 400, err.Error())
		return
	}
	if !extensionsImage[ext] {
		os.Remove(cheminMedia(a.medias, nom))
		erreur(w, 400, "le logo doit être une image")
		return
	}
	var ancien string
	a.stock.Modifier(func(e *Etat) error {
		ancien = e.Reglages.Logo
		e.Reglages.Logo = nom
		return nil
	})
	if ancien != "" {
		os.Remove(cheminMedia(a.medias, ancien))
	}
	envoyerJSON(w, map[string]string{"logo": nom})
}
