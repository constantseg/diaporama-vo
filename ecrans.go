package main

// Écrans qui affichent le diaporama. Chaque page du diaporama envoie de temps en temps
// ce qu'elle mesure (définition, rendu graphique, images par seconde pendant les fondus),
// pour voir dans l'administration si l'affichage est fluide, sans aller devant l'écran.

import (
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Réglages de l'affichage.
const (
	AnimationsAuto      = "auto"      // allégées sur un appareil modeste (Raspberry Pi 3…)
	AnimationsCompletes = "completes" // zoom lent sur les photos, fondus longs
	AnimationsLegeres   = "legeres"   // fondus courts, pas de zoom
)

func reglageAnimations(v string) string {
	switch v {
	case AnimationsCompletes, AnimationsLegeres:
		return v
	}
	return AnimationsAuto
}

// Définitions proposées pour l'écran branché sur le Raspberry Pi ; "" = automatique.
var resolutions = map[string]bool{"": true, "1920x1080": true, "1280x720": true}

func reglageResolution(v string) string {
	if resolutions[v] {
		return v
	}
	return ""
}

type RapportEcran struct {
	IP         string    `json:"ip"`
	Vu         time.Time `json:"vu"`
	Largeur    int       `json:"largeur"`
	Hauteur    int       `json:"hauteur"`
	Densite    float64   `json:"densite"`
	Rendu      string    `json:"rendu"`
	Logiciel   bool      `json:"logiciel"`
	Memoire    float64   `json:"memoire"`
	IPS        float64   `json:"ips"`
	Mesures    int       `json:"mesures"`
	Leger      bool      `json:"leger"`
	Version    string    `json:"version"`
	Navigateur string    `json:"navigateur"`
}

type Ecrans struct {
	mu    sync.Mutex
	liste map[string]*RapportEcran
}

const ecransMax = 20

func (a *Appli) apiRapportEcran(w http.ResponseWriter, r *http.Request) {
	var rap RapportEcran
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := lireJSON(r, &rap); err != nil {
		erreur(w, 400, "rapport illisible")
		return
	}
	rap.IP, rap.Vu = ipDe(r), time.Now()
	coupe := func(s string, n int) string {
		if len(s) > n {
			return s[:n]
		}
		return s
	}
	rap.Rendu, rap.Version, rap.Navigateur = coupe(rap.Rendu, 120), coupe(rap.Version, 40), coupe(rap.Navigateur, 60)

	e := &a.ecrans
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.liste == nil {
		e.liste = map[string]*RapportEcran{}
	}
	e.liste[rap.IP] = &rap
	// On oublie les écrans silencieux depuis un jour, et on n'en garde que 20.
	for ip, x := range e.liste {
		if time.Since(x.Vu) > 24*time.Hour {
			delete(e.liste, ip)
		}
	}
	if len(e.liste) > ecransMax {
		var plusVieux string
		for ip, x := range e.liste {
			if plusVieux == "" || x.Vu.Before(e.liste[plusVieux].Vu) {
				plusVieux = ip
			}
		}
		delete(e.liste, plusVieux)
	}
	envoyerJSON(w, map[string]bool{"ok": true})
}

func (a *Appli) rapportsEcrans() []RapportEcran {
	e := &a.ecrans
	e.mu.Lock()
	defer e.mu.Unlock()
	liste := make([]RapportEcran, 0, len(e.liste))
	for _, x := range e.liste {
		liste = append(liste, *x)
	}
	// L'écran branché sur cette machine d'abord, puis les plus récents.
	sort.Slice(liste, func(i, j int) bool {
		li, lj := strings.HasPrefix(liste[i].IP, "127."), strings.HasPrefix(liste[j].IP, "127.")
		if li != lj {
			return li
		}
		return liste[i].Vu.After(liste[j].Vu)
	})
	return liste
}

// apiEcran : réglages de l'écran branché sur le Raspberry Pi, lus par le script du kiosque.
func (a *Appli) apiEcran(w http.ResponseWriter, r *http.Request) {
	var res string
	a.stock.Lire(func(e *Etat) { res = e.Reglages.Resolution })
	envoyerJSON(w, map[string]string{"resolution": res})
}
