package main

// Qui peut voir quoi. L'appli écoute sur le réseau local pour que d'autres écrans
// affichent le diaporama, mais l'administration reste réservée au PC vendeur.

import (
	"net"
	"net/http"
	"sort"
	"strings"
)

// Ce qu'un autre appareil du réseau peut demander : le diaporama et ce qu'il affiche.
func cheminPublic(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	p := r.URL.Path
	return p == "/" || p == "/diaporama" || p == "/api/programme" || p == "/api/version" ||
		strings.HasPrefix(p, "/medias/")
}

func depuisCePC(r *http.Request) bool {
	hote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(hote)
	return ip != nil && ip.IsLoopback()
}

// hoteLocal : l'adresse tapée est bien celle du PC lui-même. Empêche une page web
// piégée de joindre l'administration en faisant pointer son propre nom vers 127.0.0.1.
func hoteLocal(r *http.Request) bool {
	h := r.Host
	if hh, _, err := net.SplitHostPort(h); err == nil {
		h = hh
	}
	h = strings.Trim(h, "[]")
	return h == "localhost" || net.ParseIP(h) != nil && net.ParseIP(h).IsLoopback()
}

// filtrer laisse passer tout ce qui vient du PC vendeur, et seulement le diaporama
// pour les autres appareils.
func filtrer(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Pas de liste du dossier des médias : on ne sert que des fichiers nommés.
		if strings.HasPrefix(r.URL.Path, "/medias/") && strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		if depuisCePC(r) && hoteLocal(r) {
			suivant.ServeHTTP(w, r)
			return
		}
		if cheminPublic(r) {
			if r.URL.Path == "/" {
				http.Redirect(w, r, "/diaporama", http.StatusFound)
				return
			}
			suivant.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`<!doctype html><meta charset="utf-8"><title>Accès réservé</title>
<body style="font-family:system-ui,sans-serif;max-width:520px;margin:15vh auto;padding:0 20px;color:#18191b">
<h1 style="font-size:22px">Administration réservée au PC vendeur</h1>
<p>Depuis cet appareil, seul le diaporama est accessible.</p>
<p><a href="/diaporama">Ouvrir le diaporama</a></p></body>`))
	})
}

// adressesReseau : les adresses du PC sur le réseau local, pour afficher sur un autre écran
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
	// Les réseaux privés courants (box, entreprise) d'abord.
	sort.SliceStable(liste, func(i, j int) bool {
		return net.ParseIP(liste[i]).IsPrivate() && !net.ParseIP(liste[j]).IsPrivate()
	})
	return liste
}
