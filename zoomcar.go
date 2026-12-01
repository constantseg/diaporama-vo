package main

// Récupération automatique des annonces sur Zoomcar (anciennement Ouest-France Auto).
// Les annonces sont écrites dans le HTML de la page, sans JavaScript à exécuter :
// on lit la page directement, comme le faisait l'ancien script Python. Si le site
// refuse, on passe par le navigateur installé sur le PC (Edge ou Chrome), sans fenêtre.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Toutes les 2 heures : assez pour suivre les ventes, sans solliciter le site.
const intervalleZoomcar = 2 * time.Hour
const pagesMax = 10

var (
	reCarte    = regexp.MustCompile(`<div class="card [^"]*product-card[^"]*"`)
	reID       = regexp.MustCompile(`data-id="(\d+)"`)
	reTitre    = regexp.MustCompile(`(?s)<h3 class="title[^"]*">(.*?)</h3>`)
	reVersion  = regexp.MustCompile(`(?s)<span class="subtitle[^"]*">(.*?)</span>`)
	reInfos    = regexp.MustCompile(`(?s)<div class="informations">(.*?)</div>`)
	reInfo     = regexp.MustCompile(`<i class="icon-([a-z-]+)"></i>([^<]*)`)
	rePrix     = regexp.MustCompile(`(?s)<div class="price">\s*<span>([^<]*)</span>`)
	rePhoto    = regexp.MustCompile(`data-original="([^"]+)"`)
	rePhotoSrc = regexp.MustCompile(`<img src="(https://[^"]+)"`)
	reLien     = regexp.MustCompile(`data-ole-href="([^"]+)"`)
	reBalise   = regexp.MustCompile(`<[^>]*>`)
	reRecadre  = regexp.MustCompile(`_rcrop_\d+-\d+_\.`)
	reChiffres = regexp.MustCompile(`\D`)
)

func texteBrut(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(reBalise.ReplaceAllString(s, " "))), " ")
}

func nombre(s string) int {
	n, _ := strconv.Atoi(reChiffres.ReplaceAllString(s, ""))
	return n
}

func carburant(s string) string {
	s = strings.ToLower(s)
	switch {
	case strings.Contains(s, "hybride"):
		return "Hybride"
	case strings.Contains(s, "lectrique"):
		return "Électrique"
	case strings.Contains(s, "diesel"):
		return "Diesel"
	case strings.Contains(s, "essence"):
		return "Essence"
	case strings.Contains(s, "gpl"):
		return "GPL"
	case strings.Contains(s, "thanol"):
		return "Éthanol"
	}
	return ""
}

// lireZoomcar extrait les annonces d'une page de la galerie du garage.
func lireZoomcar(page string) map[string]Annonce {
	annonces := map[string]Annonce{}
	debuts := reCarte.FindAllStringIndex(page, -1)
	for i, d := range debuts {
		fin := len(page)
		if i+1 < len(debuts) {
			fin = debuts[i+1][0]
		}
		carte := page[d[0]:fin]
		id := sousChaine(reID, carte)
		h3 := sousChaine(reTitre, carte)
		if id == "" || h3 == "" {
			continue
		}
		a := Annonce{
			Version: texteBrut(sousChaine(reVersion, h3)),
			Titre:   texteBrut(reVersion.ReplaceAllString(h3, "")),
			Prix:    nombre(sousChaine(rePrix, carte)),
		}
		for _, m := range reInfo.FindAllStringSubmatch(sousChaine(reInfos, carte), -1) {
			val := texteBrut(m[2])
			switch m[1] {
			case "calendar":
				a.Annee = nombre(val)
			case "road":
				a.Km = nombre(val)
			case "gas-station":
				a.Carburant = carburant(val)
			}
		}
		photo := sousChaine(rePhoto, carte)
		if photo == "" {
			photo = sousChaine(rePhotoSrc, carte)
		}
		if photo != "" {
			// La miniature recadrée « …_rcrop_420-315_.jpg » existe aussi en grand : « ….jpg ».
			a.Photos = []string{reRecadre.ReplaceAllString(html.UnescapeString(photo), ".")}
		}
		if chemin, err := base64.StdEncoding.DecodeString(sousChaine(reLien, carte)); err == nil && len(chemin) > 0 {
			a.Lien = "https://zoomcar.fr" + string(chemin)
		}
		annonces[id] = a
	}
	return annonces
}

func sousChaine(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// adressePage ajoute « page=N » à l'adresse de la galerie.
func adressePage(base string, n int) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	q.Set("page", strconv.Itoa(n))
	u.RawQuery = q.Encode()
	return u.String()
}

// ---------- Téléchargement ----------

var clientHTTP = &http.Client{Timeout: 30 * time.Second}

func telechargerDirect(ctx context.Context, adresse string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", adresse, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "DiaporamaVO/1.0 (affichage des occasions en concession)")
	req.Header.Set("Accept-Language", "fr-FR,fr;q=0.9")
	rep, err := clientHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer rep.Body.Close()
	corps, err := io.ReadAll(io.LimitReader(rep.Body, 20<<20))
	if err != nil {
		return "", err
	}
	if rep.StatusCode != 200 {
		return "", fmt.Errorf("le site a répondu %d", rep.StatusCode)
	}
	return string(corps), nil
}

// pageBloquee reconnaît la page de vérification anti-robots (Imperva) : quelques
// centaines d'octets, « Incapsula incident », et aucune annonce. Une vraie page
// sans annonce (après la dernière page) fait plusieurs dizaines de Ko.
func pageBloquee(page string) bool {
	if reCarte.MatchString(page) {
		return false
	}
	return strings.Contains(page, "Incapsula incident") || len(page) < 5000
}

// navigateurs de la famille Chrome installés sur le PC, chacun sous la forme
// d'une commande (programme + éventuels arguments, pour Flatpak). Firefox et ses
// dérivés (Zen, LibreWolf…) ne savent pas rendre la page en ligne de commande.
func navigateursInstalles() [][]string {
	var liste [][]string
	if runtime.GOOS == "windows" {
		for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
			if base == "" {
				continue
			}
			for _, rel := range []string{
				`Google\Chrome\Application\chrome.exe`,
				`Microsoft\Edge\Application\msedge.exe`,
				`BraveSoftware\Brave-Browser\Application\brave.exe`,
				`Vivaldi\Application\vivaldi.exe`,
			} {
				if p := filepath.Join(base, rel); existe(p) {
					liste = append(liste, []string{p})
				}
			}
		}
		return liste
	}
	for _, nom := range []string{"chromium-headless-shell", "google-chrome", "google-chrome-stable", "chromium",
		"chromium-browser", "microsoft-edge", "microsoft-edge-stable", "brave-browser", "brave", "vivaldi", "vivaldi-stable"} {
		if p, err := exec.LookPath(nom); err == nil {
			liste = append(liste, []string{p})
		}
	}
	// Navigateurs installés par Flatpak (fréquent sur les distributions récentes).
	if flatpak, err := exec.LookPath("flatpak"); err == nil {
		for _, id := range []string{"org.chromium.Chromium", "com.google.Chrome", "com.brave.Browser", "com.microsoft.Edge"} {
			if exec.Command(flatpak, "info", id).Run() == nil {
				liste = append(liste, []string{flatpak, "run", id})
			}
		}
	}
	return liste
}

func existe(chemin string) bool {
	_, err := os.Stat(chemin)
	return err == nil
}

// telechargerNavigateur ouvre la page dans le navigateur du PC, sans fenêtre,
// et récupère la page telle qu'il l'affiche. Profil séparé : le navigateur du
// vendeur, s'il est ouvert, n'est pas touché.
func (a *Appli) telechargerNavigateur(ctx context.Context, adresse string, refusDirect error) (string, error) {
	var derniere error
	for _, commande := range navigateursInstalles() {
		exe := strings.Join(commande, " ")
		ctx, annuler := context.WithTimeout(ctx, 90*time.Second)
		args := []string{"--headless", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
			"--user-data-dir=" + filepath.Join(a.dossier, "navigateur"),
			"--virtual-time-budget=8000", "--dump-dom", adresse}
		if runtime.GOOS == "linux" && os.Geteuid() == 0 {
			args = append([]string{"--no-sandbox"}, args...) // Chromium refuse de tourner en root sans cette option
		}
		cmd := exec.CommandContext(ctx, commande[0], append(commande[1:], args...)...)
		cacherFenetre(cmd)
		sortie, err := cmd.Output()
		annuler()
		if err != nil {
			var sortieErr *exec.ExitError
			if errors.As(err, &sortieErr) {
				if lignes := strings.Split(strings.TrimSpace(string(sortieErr.Stderr)), "\n"); lignes[len(lignes)-1] != "" {
					err = fmt.Errorf("%v : %s", err, lignes[len(lignes)-1])
				}
			}
			log.Printf("navigateur %s : %v", exe, err)
			derniere = err
			continue
		}
		return string(sortie), nil
	}
	if derniere != nil {
		return "", fmt.Errorf("le site n'a pas pu être lu, même avec le navigateur (%v)", derniere)
	}
	return "", fmt.Errorf("lecture directe refusée (%v) et aucun navigateur Chrome, Edge, Chromium ou Brave n'a été trouvé pour prendre le relais (Firefox et Zen ne conviennent pas)", refusDirect)
}

// ---------- Mise à jour ----------

// EtatAuto : où en est la récupération automatique, affiché sur la page d'accueil.
type EtatAuto struct {
	EnCours  bool      `json:"enCours"`
	Derniere time.Time `json:"derniere"`
	Reussie  time.Time `json:"reussie"`
	Erreur   string    `json:"erreur"`
	Methode  string    `json:"methode"`
	Nombre   int       `json:"nombre"`
}

type Automate struct {
	mu   sync.Mutex
	etat EtatAuto
}

func (au *Automate) Etat() EtatAuto {
	au.mu.Lock()
	defer au.mu.Unlock()
	return au.etat
}

// recupererZoomcar lit toutes les pages de la galerie, puis importe le tout d'un coup :
// un véhicule absent de l'ensemble des pages est considéré comme vendu.
func (a *Appli) recupererZoomcar(ctx context.Context) (ResultatImport, error) {
	au := a.automate
	au.mu.Lock()
	if au.etat.EnCours {
		au.mu.Unlock()
		return ResultatImport{}, errors.New("une mise à jour est déjà en cours")
	}
	au.etat.EnCours = true
	au.mu.Unlock()

	res, methode, nb, err := a.lireToutesLesPages(ctx)

	au.mu.Lock()
	defer au.mu.Unlock()
	au.etat.EnCours = false
	au.etat.Derniere = time.Now()
	au.etat.Methode = methode
	if err != nil {
		au.etat.Erreur = err.Error()
		log.Printf("Zoomcar : %v", err)
		return res, err
	}
	au.etat.Erreur = ""
	au.etat.Reussie = au.etat.Derniere
	au.etat.Nombre = nb
	log.Printf("Zoomcar (%s) : %+v", methode, res)
	return res, nil
}

func (a *Appli) lireToutesLesPages(ctx context.Context) (ResultatImport, string, int, error) {
	var base string
	a.stock.Lire(func(e *Etat) { base = e.Reglages.lienSite(SourceOuestFrance) })
	if base == "" {
		return ResultatImport{}, "", 0, errors.New("l'adresse de la page Zoomcar n'est pas réglée")
	}

	// Lecture directe d'abord ; si le site la refuse, le navigateur prend le relais pour toutes les pages.
	methode := "direct"
	var refus error
	lire := func(adresse string) (string, error) {
		if methode == "direct" {
			page, err := telechargerDirect(ctx, adresse)
			if err == nil && !pageBloquee(page) {
				return page, nil
			}
			if err == nil {
				err = errors.New("page de vérification anti-robots")
			}
			log.Printf("lecture directe refusée (%v), passage par le navigateur", err)
			methode = "navigateur"
			refus = err
		}
		return a.telechargerNavigateur(ctx, adresse, refus)
	}

	tout := map[string]Annonce{}
	for n := 1; n <= pagesMax; n++ {
		page, err := lire(adressePage(base, n))
		if err != nil {
			return ResultatImport{}, methode, 0, err
		}
		nouvelles := 0
		for id, an := range lireZoomcar(page) {
			if _, deja := tout[id]; !deja {
				tout[id] = an
				nouvelles++
			}
		}
		// Une page sans annonce nouvelle : on a dépassé la dernière page.
		if nouvelles == 0 {
			break
		}
		time.Sleep(time.Second) // une page par seconde, pour ne pas charger le site
	}
	if len(tout) == 0 && methode == "navigateur" {
		// Lecture directe refusée, et le navigateur sans fenêtre ne reçoit pas les annonces non plus.
		return ResultatImport{}, methode, 0, errors.New("Zoomcar bloque la lecture automatique (protection anti-robots). Utilisez le bouton « Envoyer au diaporama » depuis la page du garage")
	}
	if len(tout) == 0 {
		return ResultatImport{}, methode, 0, errors.New("aucun véhicule trouvé sur la page : le site a peut-être changé")
	}
	annonces := make([]Annonce, 0, len(tout))
	for _, an := range tout {
		annonces = append(annonces, an)
	}
	res, err := a.stock.Importer(SourceOuestFrance, annonces)
	return res, methode, len(annonces), err
}

// lancerAutomate fait une première mise à jour peu après le démarrage, puis toutes
// les 2 heures, si l'option est cochée dans les réglages (Zoomcar bloque souvent
// les programmes : par défaut, on passe par le bouton du navigateur).
func (a *Appli) lancerAutomate() {
	go func() {
		time.Sleep(15 * time.Second)
		for {
			var actif bool
			a.stock.Lire(func(e *Etat) { actif = e.Reglages.AutoZoomcar })
			if actif {
				a.recupererZoomcar(context.Background())
			}
			time.Sleep(intervalleZoomcar)
		}
	}()
}
