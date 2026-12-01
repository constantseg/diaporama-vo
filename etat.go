package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Identifiants des sites reconnus par le favori. Un site inconnu est identifié
// par son nom de domaine (par exemple « autosphere.fr »).
const (
	SourceLaCentrale  = "lacentrale"
	SourceOuestFrance = "ouestfrance" // Zoomcar, ex-Ouest-France Auto : l'identifiant reste pour les données déjà enregistrées
	SourceLeboncoin   = "leboncoin"
)

// Site : un site d'annonces où le garage publie, affiché sur la page d'accueil.
type Site struct {
	ID   string `json:"id"`
	Nom  string `json:"nom"`
	Lien string `json:"lien"` // page des annonces du garage sur ce site
}

var reIDSite = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,59}$`)

// Les adresses propres au garage se règlent dans l'administration, ou dans
// garage.conf au moment de construire le paquet. Sans adresse, la page sur
// laquelle le favori est cliqué la première fois est retenue.
func sitesParDefaut() []Site {
	return []Site{
		{ID: SourceLaCentrale, Nom: "La Centrale"},
		{ID: SourceOuestFrance, Nom: "Zoomcar"},
		{ID: SourceLeboncoin, Nom: "Leboncoin"},
	}
}

// nomSite : le nom affiché d'un site, ou son identifiant s'il n'est pas dans la liste.
func (r *Reglages) nomSite(id string) string {
	for _, s := range r.Sites {
		if s.ID == id {
			return s.Nom
		}
	}
	return id
}

// lienSite : la page des annonces du garage sur ce site.
func (r *Reglages) lienSite(id string) string {
	for _, s := range r.Sites {
		if s.ID == id {
			return s.Lien
		}
	}
	return ""
}

// Un véhicule absent des imports de son site depuis plus longtemps que ce délai
// est considéré comme vendu : il disparaît du diaporama.
const delaiAbsence = 2 * time.Hour

// Les véhicules vendus sont oubliés au bout de ce délai.
const delaiOubli = 30 * 24 * time.Hour

// Annonce : ce qu'un site affiche pour un véhicule.
type Annonce struct {
	Titre     string    `json:"titre"`
	Version   string    `json:"version"`
	Prix      int       `json:"prix"`
	Annee     int       `json:"annee"`
	Km        int       `json:"km"`
	Carburant string    `json:"carburant"`
	Boite     string    `json:"boite"`
	Photos    []string  `json:"photos"`
	Lien      string    `json:"lien"`
	VuLe      time.Time `json:"vuLe"`
}

// Vehicule : un véhicule du stock, éventuellement publié sur les deux sites.
type Vehicule struct {
	ID       string              `json:"id"`
	Ordre    int                 `json:"ordre"`
	Masque   bool                `json:"masque"`
	AjouteLe time.Time           `json:"ajouteLe"`
	Annonces map[string]*Annonce `json:"annonces"`
}

// Pub : une publicité choisie par le vendeur (image ou vidéo).
type Pub struct {
	ID      string `json:"id"`
	Nom     string `json:"nom"`
	Fichier string `json:"fichier"`
	Type    string `json:"type"` // "image" ou "video"
	Duree   int    `json:"duree"`
	Active  bool   `json:"active"`
	Fin     string `json:"fin"` // AAAA-MM-JJ, vide = pas de date de fin
	Ordre   int    `json:"ordre"`
}

type Reglages struct {
	NomGarage     string `json:"nomGarage"`
	Logo          string `json:"logo"`
	DureeVehicule int    `json:"dureeVehicule"`
	PubTousLes    int    `json:"pubTousLes"`
	Sites         []Site `json:"sites"`
	AutoZoomcar   bool   `json:"autoZoomcar"` // lecture automatique de Zoomcar (souvent bloquée par le site)
	Animations    string `json:"animations"`  // auto, completes ou legeres (voir ecrans.go)
	Resolution    string `json:"resolution"`  // définition de l'écran du Raspberry Pi, "" = automatique

	// Anciens réglages, lus une fois pour remplir Sites.
	LienLaCentrale  string `json:"lienLaCentrale,omitempty"`
	LienOuestFrance string `json:"lienOuestFrance,omitempty"`
}

type Etat struct {
	Reglages      Reglages             `json:"reglages"`
	Vehicules     []*Vehicule          `json:"vehicules"`
	Pubs          []*Pub               `json:"pubs"`
	DernierImport map[string]time.Time `json:"dernierImport"`
	Version       int64                `json:"version"`
}

func reglagesParDefaut() Reglages {
	return Reglages{
		NomGarage:     "Véhicules d'occasion",
		DureeVehicule: 10,
		PubTousLes:    3,
		Sites:         sitesParDefaut(),
		Animations:    AnimationsAuto,
	}
}

// Stock garde l'état en mémoire et l'écrit dans un fichier JSON à chaque changement.
type Stock struct {
	mu      sync.Mutex
	chemin  string
	etat    Etat
	horloge func() time.Time
}

func OuvrirStock(chemin string) (*Stock, error) {
	s := &Stock{chemin: chemin, horloge: time.Now}
	s.etat.Reglages = reglagesParDefaut()
	data, err := os.ReadFile(chemin)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.etat); err != nil {
		return nil, err
	}
	s.etat.Reglages.migrer()
	return s, nil
}

// ajouterSite ajoute à la liste un site d'où vient un import, s'il n'y est pas.
func (r *Reglages) ajouterSite(id, nom, page string) {
	for i, s := range r.Sites {
		if s.ID == id {
			if s.Lien == "" {
				r.Sites[i].Lien = page // Leboncoin : on retient la page du garage au premier import
			}
			return
		}
	}
	if nom == "" {
		nom = id
	}
	r.Sites = append(r.Sites, Site{ID: id, Nom: nom, Lien: page})
}

// nettoyerSites valide la liste envoyée par la page des réglages. Un site ajouté
// à la main reçoit comme identifiant le domaine de son adresse : c'est celui que
// le favori enverra depuis ce site.
func nettoyerSites(sites []Site) []Site {
	var propres []Site
	vus := map[string]bool{}
	for _, s := range sites {
		s.Nom = strings.TrimSpace(s.Nom)
		s.Lien = strings.TrimSpace(s.Lien)
		if s.ID == "" {
			s.ID = idDepuisLien(s.Lien)
		}
		if s.ID == "" {
			s.ID = idDepuisNom(s.Nom) // site ajouté sans adresse : l'adresse viendra au premier import
		}
		if !reIDSite.MatchString(s.ID) || vus[s.ID] {
			continue
		}
		if s.Nom == "" {
			s.Nom = s.ID
		}
		vus[s.ID] = true
		propres = append(propres, s)
	}
	return propres
}

// idDepuisLien : le même identifiant que celui calculé par le favori.
func idDepuisLien(lien string) string {
	u, err := url.Parse(lien)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	switch {
	case strings.HasSuffix(h, "lacentrale.fr"):
		return SourceLaCentrale
	case strings.HasSuffix(h, "zoomcar.fr"), strings.HasSuffix(h, "ouestfrance-auto.com"):
		return SourceOuestFrance
	case strings.HasSuffix(h, "leboncoin.fr"):
		return SourceLeboncoin
	}
	return strings.TrimPrefix(h, "www.")
}

var reHorsID = regexp.MustCompile(`[^a-z0-9]+`)

func idDepuisNom(nom string) string {
	r := strings.NewReplacer("é", "e", "è", "e", "ê", "e", "à", "a", "â", "a", "ô", "o", "î", "i", "ç", "c", "ù", "u")
	return strings.Trim(reHorsID.ReplaceAllString(r.Replace(strings.ToLower(nom)), "-"), "-")
}

// migrer passe des deux liens fixes des premières versions à la liste des sites.
func (r *Reglages) migrer() {
	if len(r.Sites) == 0 {
		r.Sites = sitesParDefaut()
	}
	for k := range r.Sites {
		switch r.Sites[k].ID {
		case SourceLaCentrale:
			if r.LienLaCentrale != "" {
				r.Sites[k].Lien = r.LienLaCentrale
			}
		case SourceOuestFrance:
			// Ouest-France Auto est devenu Zoomcar : l'ancienne adresse ne mène plus à la liste.
			if r.LienOuestFrance != "" && !strings.Contains(r.LienOuestFrance, "ouestfrance-auto.com") {
				r.Sites[k].Lien = r.LienOuestFrance
			}
			if r.Sites[k].Nom == "Ouest-France" || r.Sites[k].Nom == "Ouest-France Auto" {
				r.Sites[k].Nom = "Zoomcar"
			}
		}
	}
	r.LienLaCentrale, r.LienOuestFrance = "", ""
}

// enregistrer écrit l'état dans un fichier temporaire puis le renomme,
// pour ne jamais laisser un fichier à moitié écrit si le PC s'éteint.
func (s *Stock) enregistrer() error {
	s.etat.Version = s.horloge().UnixNano()
	data, err := json.MarshalIndent(s.etat, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.chemin + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.chemin)
}

// Modifier applique fn à l'état puis l'enregistre.
func (s *Stock) Modifier(fn func(e *Etat) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.etat); err != nil {
		return err
	}
	return s.enregistrer()
}

func (s *Stock) Lire(fn func(e *Etat)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.etat)
}

func nouvelID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------- Import ----------

type ResultatImport struct {
	Recus    int `json:"recus"`
	Nouveaux int `json:"nouveaux"`
	Modifies int `json:"modifies"`
	Disparus int `json:"disparus"`
}

// Importer fusionne les annonces envoyées depuis un site.
// Un véhicule déjà connu (même lien, ou même véhicule vu sur l'autre site) est mis à jour.
func (s *Stock) Importer(source string, annonces []Annonce) (ResultatImport, error) {
	var res ResultatImport
	err := s.Modifier(func(e *Etat) error {
		maintenant := s.horloge()
		if e.DernierImport == nil {
			e.DernierImport = map[string]time.Time{}
		}
		enLigneAvant := map[string]bool{}
		for _, v := range e.Vehicules {
			enLigneAvant[v.ID] = e.enLigne(v, maintenant)
		}
		for i := range annonces {
			a := annonces[i]
			a.VuLe = maintenant
			res.Recus++
			v := e.trouver(source, &a)
			if v == nil {
				v = &Vehicule{ID: nouvelID(), Ordre: e.ordreSuivant(), AjouteLe: maintenant, Annonces: map[string]*Annonce{}}
				e.Vehicules = append(e.Vehicules, v)
				res.Nouveaux++
			} else if ancienne := v.Annonces[source]; ancienne != nil && ancienne.Prix != a.Prix {
				res.Modifies++
			}
			v.Annonces[source] = &a
		}
		e.DernierImport[source] = maintenant
		for _, v := range e.Vehicules {
			if enLigneAvant[v.ID] && !e.enLigne(v, maintenant) {
				res.Disparus++
			}
		}
		e.oublierVendus(maintenant)
		return nil
	})
	return res, err
}

// trouver cherche le véhicule correspondant à une annonce :
// d'abord par le lien de l'annonce, puis par ressemblance avec l'annonce de l'autre site.
func (e *Etat) trouver(source string, a *Annonce) *Vehicule {
	for _, v := range e.Vehicules {
		if old := v.Annonces[source]; old != nil && a.Lien != "" && old.Lien == a.Lien {
			return v
		}
	}
	for _, v := range e.Vehicules {
		if v.Annonces[source] != nil {
			continue // déjà associé à une autre annonce de ce site
		}
		for _, autre := range v.Annonces {
			if memeVehicule(autre, a) {
				return v
			}
		}
	}
	return nil
}

// memeVehicule : même année et même prix, et un kilométrage proche.
// Les deux sites n'affichent pas toujours le même kilométrage (20 000 contre 23 500 km).
func memeVehicule(a, b *Annonce) bool {
	if a.Annee == 0 || a.Prix == 0 || a.Annee != b.Annee || a.Prix != b.Prix {
		return false
	}
	if a.Km == 0 || b.Km == 0 {
		return true
	}
	ecart := a.Km - b.Km
	if ecart < 0 {
		ecart = -ecart
	}
	plusGrand := max(a.Km, b.Km)
	return ecart <= 2000 || float64(ecart) <= 0.25*float64(plusGrand)
}

func (e *Etat) ordreSuivant() int {
	m := 0
	for _, v := range e.Vehicules {
		m = max(m, v.Ordre)
	}
	return m + 1
}

// enLigne : le véhicule a été vu lors du dernier import d'au moins un de ses sites.
func (e *Etat) enLigne(v *Vehicule, maintenant time.Time) bool {
	for src, a := range v.Annonces {
		dernier := e.DernierImport[src]
		if !a.VuLe.Before(dernier.Add(-delaiAbsence)) {
			return true
		}
	}
	return false
}

func (e *Etat) oublierVendus(maintenant time.Time) {
	garde := e.Vehicules[:0]
	for _, v := range e.Vehicules {
		dernierVu := time.Time{}
		for _, a := range v.Annonces {
			if a.VuLe.After(dernierVu) {
				dernierVu = a.VuLe
			}
		}
		if e.enLigne(v, maintenant) || maintenant.Sub(dernierVu) < delaiOubli {
			garde = append(garde, v)
		}
	}
	e.Vehicules = garde
}

// ---------- Vues pour les pages ----------

// Fiche : ce qu'on affiche d'un véhicule (les deux annonces fusionnées).
type Fiche struct {
	ID        string            `json:"id"`
	Titre     string            `json:"titre"`
	Version   string            `json:"version"`
	Prix      int               `json:"prix"`
	Annee     int               `json:"annee"`
	Km        int               `json:"km"`
	Carburant string            `json:"carburant"`
	Boite     string            `json:"boite"`
	Photos    []string          `json:"photos"`
	Sources   []string          `json:"sources"`
	Liens     map[string]string `json:"liens"`
	Masque    bool              `json:"masque"`
	EnLigne   bool              `json:"enLigne"`
	Ordre     int               `json:"ordre"`
	AjouteLe  time.Time         `json:"ajouteLe"`
	VuLe      time.Time         `json:"vuLe"`
}

// ordreSources : l'ordre de fusion des annonces. Le dernier site gagne pour les
// textes : Zoomcar (titres mieux écrits) passe après La Centrale et les autres.
func ordreSources(annonces map[string]*Annonce) []string {
	rang := func(id string) int {
		switch id {
		case SourceLaCentrale:
			return 0
		case SourceOuestFrance:
			return 2
		}
		return 1
	}
	ids := make([]string, 0, len(annonces))
	for id := range annonces {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if rang(ids[i]) != rang(ids[j]) {
			return rang(ids[i]) < rang(ids[j])
		}
		return ids[i] < ids[j]
	})
	return ids
}

// fiche fusionne les annonces d'un même véhicule : textes du site le mieux écrit,
// photos du site qui en a le plus (La Centrale en donne plusieurs, en grand format).
func (e *Etat) fiche(v *Vehicule, maintenant time.Time) Fiche {
	f := Fiche{ID: v.ID, Masque: v.Masque, Ordre: v.Ordre, AjouteLe: v.AjouteLe, Liens: map[string]string{}}
	f.EnLigne = e.enLigne(v, maintenant)
	for _, src := range ordreSources(v.Annonces) {
		a := v.Annonces[src]
		f.Sources = append(f.Sources, src)
		f.Liens[src] = a.Lien
		if a.VuLe.After(f.VuLe) {
			f.VuLe = a.VuLe
		}
		remplir(&f.Titre, joliTitre(a.Titre))
		remplir(&f.Version, a.Version)
		remplirInt(&f.Prix, a.Prix)
		remplirInt(&f.Annee, a.Annee)
		remplirInt(&f.Km, a.Km)
		remplir(&f.Carburant, a.Carburant)
		if f.Boite == "" {
			f.Boite = a.Boite // tous les sites ne donnent pas la boîte
		}
		if len(a.Photos) > len(f.Photos) {
			f.Photos = a.Photos
		}
	}
	return f
}

func remplir(dst *string, val string) {
	if val != "" {
		*dst = val
	}
}

func remplirInt(dst *int, val int) {
	if val != 0 {
		*dst = val
	}
}

// Mots qui restent en majuscules : chiffres romains et sigles de marques.
var resteEnMajuscules = map[string]bool{
	"II": true, "III": true, "IV": true, "V": true, "VI": true, "VII": true,
	"BMW": true, "DS": true, "MG": true, "VW": true, "GT": true, "RS": true, "SUV": true,
}

// joliTitre : « RENAULT MEGANE IV phase 2 » devient « Renault Megane IV phase 2 ».
func joliTitre(t string) string {
	mots := strings.Fields(t)
	for i, m := range mots {
		if resteEnMajuscules[m] || len(m) <= 2 || m != strings.ToUpper(m) || strings.ContainsAny(m, "0123456789") {
			continue
		}
		r := []rune(strings.ToLower(m))
		r[0] = unicode.ToUpper(r[0])
		mots[i] = string(r)
	}
	return strings.Join(mots, " ")
}

func (e *Etat) Fiches(maintenant time.Time) []Fiche {
	fiches := make([]Fiche, 0, len(e.Vehicules))
	for _, v := range e.Vehicules {
		fiches = append(fiches, e.fiche(v, maintenant))
	}
	sort.SliceStable(fiches, func(i, j int) bool { return fiches[i].Ordre < fiches[j].Ordre })
	return fiches
}

// Element : une diapositive du diaporama, véhicule ou publicité.
type Element struct {
	Type     string `json:"type"` // "vehicule" ou "pub"
	Vehicule *Fiche `json:"vehicule,omitempty"`
	Pub      *Pub   `json:"pub,omitempty"`
}

// pubActive : la pub est cochée et sa date de fin n'est pas passée.
func pubActive(p *Pub, maintenant time.Time) bool {
	if !p.Active {
		return false
	}
	if p.Fin == "" {
		return true
	}
	fin, err := time.ParseInLocation("2006-01-02", p.Fin, maintenant.Location())
	if err != nil {
		return true
	}
	return maintenant.Before(fin.AddDate(0, 0, 1)) // la pub reste jusqu'au soir du dernier jour
}

// Programme : la suite des diapositives, avec une pub tous les N véhicules.
func (e *Etat) Programme(maintenant time.Time) []Element {
	var vehicules []Fiche
	for _, f := range e.Fiches(maintenant) {
		if f.EnLigne && !f.Masque && len(f.Photos) > 0 {
			vehicules = append(vehicules, f)
		}
	}
	var pubs []*Pub
	for _, p := range e.Pubs {
		if pubActive(p, maintenant) {
			pubs = append(pubs, p)
		}
	}
	sort.SliceStable(pubs, func(i, j int) bool { return pubs[i].Ordre < pubs[j].Ordre })

	n := e.Reglages.PubTousLes
	if n < 1 {
		n = 1
	}
	prog := []Element{} // jamais null : le diaporama attend une liste, même vide
	ip := 0
	for i := range vehicules {
		prog = append(prog, Element{Type: "vehicule", Vehicule: &vehicules[i]})
		if len(pubs) > 0 && (i+1)%n == 0 {
			prog = append(prog, Element{Type: "pub", Pub: pubs[ip%len(pubs)]})
			ip++
		}
	}
	// Peu de véhicules : on montre quand même chaque pub une fois.
	for ; ip < len(pubs); ip++ {
		prog = append(prog, Element{Type: "pub", Pub: pubs[ip]})
	}
	return prog
}

// ---------- Fichiers des médias ----------

func cheminMedia(dossier, nom string) string {
	return filepath.Join(dossier, filepath.Base(nom))
}
