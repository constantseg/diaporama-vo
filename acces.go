package main

// Qui peut voir quoi. L'appli écoute sur tout le réseau local :
// - le diaporama et ce qu'il affiche sont ouverts à tous les écrans du réseau ;
// - l'administration s'ouvre sans mot de passe sur la machine elle-même (127.0.0.1),
//   et avec le mot de passe depuis un autre appareil (voir connexion.go).

import (
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Pages et données ouvertes sans connexion.
func cheminPublic(r *http.Request) bool {
	p := r.URL.Path
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		return p == "/" || p == "/diaporama" || p == "/connexion" || p == "/importer" ||
			p == "/api/programme" || p == "/api/version" || p == "/api/connexion" ||
			strings.HasPrefix(p, "/medias/") || strings.HasPrefix(p, "/static/")
	case http.MethodPost:
		return p == "/api/connexion" || p == "/api/connexion/code" || p == "/api/connexion/premiere" ||
			p == "/api/ecran/rapport"
	}
	return false
}

func depuisCePC(r *http.Request) bool {
	hote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(hote)
	return ip != nil && ip.IsLoopback()
}

// hoteLocal : l'adresse tapée est bien celle de la machine elle-même. Empêche une page web
// piégée de joindre l'administration en faisant pointer son propre nom vers 127.0.0.1.
func hoteLocal(r *http.Request) bool {
	h := r.Host
	if hh, _, err := net.SplitHostPort(h); err == nil {
		h = hh
	}
	h = strings.Trim(h, "[]")
	return h == "localhost" || net.ParseIP(h) != nil && net.ParseIP(h).IsLoopback()
}

// local : la machine elle-même, qui n'a pas besoin du mot de passe.
func local(r *http.Request) bool { return depuisCePC(r) && hoteLocal(r) }

// origineAcceptee : un envoi (POST, DELETE) qui vient d'une page d'un autre site est refusé,
// même avec une session ouverte (protection CSRF en plus du cookie SameSite=Lax).
func origineAcceptee(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	o := r.Header.Get("Origin")
	if o == "" {
		return true // pas un navigateur, ou navigateur ancien : le cookie SameSite protège déjà
	}
	u, err := url.Parse(o)
	return err == nil && u.Host == r.Host
}

func (a *Appli) sessionOuverte(r *http.Request) bool {
	c, err := r.Cookie(nomCookie)
	return err == nil && a.acces.SessionValide(c.Value)
}

func (a *Appli) filtrer(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Pas de liste du dossier des médias : on ne sert que des fichiers nommés.
		if strings.HasPrefix(r.URL.Path, "/medias/") && strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		if !origineAcceptee(r) {
			erreur(w, http.StatusForbidden, "demande venue d'un autre site, refusée")
			return
		}
		connecte := local(r) || a.sessionOuverte(r)
		if r.URL.Path == "/" && r.Method == http.MethodGet {
			if connecte {
				http.Redirect(w, r, "/admin", http.StatusFound)
			} else {
				http.Redirect(w, r, "/diaporama", http.StatusFound)
			}
			return
		}
		if connecte || cheminPublic(r) {
			suivant.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/admin" {
			http.Redirect(w, r, "/connexion", http.StatusFound)
			return
		}
		erreur(w, http.StatusUnauthorized, "connexion nécessaire")
	})
}

var reHote = regexp.MustCompile(`^[A-Za-z0-9.\-]+(:[0-9]{1,5})?$|^\[[0-9A-Fa-f:.]+\](:[0-9]{1,5})?$`)

// adresseVue : l'adresse de l'appli telle que ce navigateur l'a ouverte
// (« http://192.168.1.42:8642 » depuis le réseau, « http://127.0.0.1:8642 » sur la machine).
// Le favori l'utilise pour renvoyer les annonces au même endroit.
func (a *Appli) adresseVue(r *http.Request) string {
	if reHote.MatchString(r.Host) {
		return "http://" + r.Host
	}
	return a.adresse
}

// adressesReseau : les adresses de la machine sur le réseau local, pour afficher sur un autre écran
// « http://192.168.1.20:8642/diaporama ».
func adressesReseau() []string {
	var liste []string
	adresses, _ := net.InterfaceAddrs()
	for _, a := range adresses {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.To4() == nil || n.IP.IsLoopback() || n.IP.IsLinkLocalUnicast() {
			continue
		}
		liste = append(liste, n.IP.String())
	}
	// Les réseaux privés courants (box, entreprise) d'abord, puis le reste (VPN NetBird en 100.x).
	sort.SliceStable(liste, func(i, j int) bool {
		return net.ParseIP(liste[i]).IsPrivate() && !net.ParseIP(liste[j]).IsPrivate()
	})
	return liste
}
