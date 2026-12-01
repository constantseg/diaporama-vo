package main

import (
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestAcces(t *testing.T) {
	stock, err := OuvrirStock(filepath.Join(t.TempDir(), "etat.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := &Appli{stock: stock, dossier: t.TempDir(), medias: t.TempDir(), adresse: "http://127.0.0.1:8642", port: 8642, automate: &Automate{}}
	h := app.routes()

	cas := []struct {
		quoi, methode, chemin, depuis, hote string
		attendu                             int
	}{
		{"diaporama depuis un autre écran", "GET", "/diaporama", "192.168.1.30:51000", "192.168.1.20:8642", 200},
		{"programme du diaporama", "GET", "/api/programme", "192.168.1.30:51000", "192.168.1.20:8642", 200},
		{"accueil redirigé vers le diaporama", "GET", "/", "192.168.1.30:51000", "192.168.1.20:8642", 302},
		{"administration refusée", "GET", "/admin", "192.168.1.30:51000", "192.168.1.20:8642", 403},
		{"état refusé", "GET", "/api/etat", "192.168.1.30:51000", "192.168.1.20:8642", 403},
		{"import refusé", "POST", "/api/import", "192.168.1.30:51000", "192.168.1.20:8642", 403},
		{"réglages refusés", "POST", "/api/reglages", "192.168.1.30:51000", "192.168.1.20:8642", 403},
		{"liste des médias refusée", "GET", "/medias/", "192.168.1.30:51000", "192.168.1.20:8642", 404},
		{"administration sur le PC", "GET", "/admin", "127.0.0.1:51000", "127.0.0.1:8642", 200},
		{"état sur le PC", "GET", "/api/etat", "127.0.0.1:51000", "localhost:8642", 200},
		// Une page web piégée qui fait pointer son nom vers 127.0.0.1 : le nom ne correspond pas.
		{"nom piégé vers 127.0.0.1", "GET", "/api/etat", "127.0.0.1:51000", "piege.exemple:8642", 403},
	}
	for _, c := range cas {
		req := httptest.NewRequest(c.methode, c.chemin, nil)
		req.RemoteAddr = c.depuis
		req.Host = c.hote
		rep := httptest.NewRecorder()
		h.ServeHTTP(rep, req)
		if rep.Code != c.attendu {
			t.Errorf("%s : %d, attendu %d", c.quoi, rep.Code, c.attendu)
		}
	}
}
