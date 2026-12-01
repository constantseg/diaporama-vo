package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func appliDeTest(t *testing.T) *Appli {
	t.Helper()
	dossier := t.TempDir()
	stock, err := OuvrirStock(filepath.Join(dossier, "etat.json"))
	if err != nil {
		t.Fatal(err)
	}
	acces, err := OuvrirAcces(filepath.Join(dossier, "acces.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &Appli{stock: stock, dossier: dossier, medias: t.TempDir(), adresse: "http://127.0.0.1:8642", port: 8642, automate: &Automate{}, acces: acces}
}

func TestAcces(t *testing.T) {
	app := appliDeTest(t)
	h := app.routes()
	jeton, err := app.acces.ChangerMotDePasse("1234")
	if err != nil {
		t.Fatal(err)
	}
	const pc, autre, hote = "127.0.0.1:51000", "192.168.1.30:51000", "192.168.1.20:8642"

	cas := []struct {
		quoi, methode, chemin, depuis, hote, cookie, origine string
		attendu                                              int
	}{
		{"diaporama depuis un autre écran", "GET", "/diaporama", autre, hote, "", "", 200},
		{"programme du diaporama", "GET", "/api/programme", autre, hote, "", "", 200},
		{"accueil sans session : diaporama", "GET", "/", autre, hote, "", "", 302},
		{"page de connexion", "GET", "/connexion", autre, hote, "", "", 200},
		{"page d'import (demande le mot de passe elle-même)", "GET", "/importer", autre, hote, "", "", 200},
		{"administration sans session : vers la connexion", "GET", "/admin", autre, hote, "", "", 302},
		{"état sans session", "GET", "/api/etat", autre, hote, "", "", 401},
		{"import sans session", "POST", "/api/import", autre, hote, "", "", 401},
		{"sauvegarde sans session", "GET", "/api/sauvegarde", autre, hote, "", "", 401},
		{"faux jeton", "GET", "/api/etat", autre, hote, "faux", "", 401},
		{"administration avec session", "GET", "/admin", autre, hote, jeton, "", 200},
		{"état avec session", "GET", "/api/etat", autre, hote, jeton, "", 200},
		{"réglages avec session, même origine", "POST", "/api/reglages", autre, hote, jeton, "http://" + hote, 400},
		{"réglages envoyés par un autre site", "POST", "/api/reglages", autre, hote, jeton, "https://piege.exemple", 403},
		{"liste des médias refusée", "GET", "/medias/", autre, hote, jeton, "", 404},
		{"administration sur la machine", "GET", "/admin", pc, "127.0.0.1:8642", "", "", 200},
		{"état sur la machine", "GET", "/api/etat", pc, "localhost:8642", "", "", 200},
		{"envoi sur la machine depuis un autre site", "POST", "/api/reglages", pc, "127.0.0.1:8642", "", "https://piege.exemple", 403},
		// Une page web piégée qui fait pointer son nom vers 127.0.0.1 : le nom ne correspond pas.
		{"nom piégé vers 127.0.0.1", "GET", "/api/etat", pc, "piege.exemple:8642", "", "", 401},
	}
	for _, c := range cas {
		req := httptest.NewRequest(c.methode, c.chemin, strings.NewReader("{"))
		req.RemoteAddr = c.depuis
		req.Host = c.hote
		if c.cookie != "" {
			req.AddCookie(&http.Cookie{Name: nomCookie, Value: c.cookie})
		}
		if c.origine != "" {
			req.Header.Set("Origin", c.origine)
		}
		rep := httptest.NewRecorder()
		h.ServeHTTP(rep, req)
		if rep.Code != c.attendu {
			t.Errorf("%s : %d, attendu %d", c.quoi, rep.Code, c.attendu)
		}
	}
}

// Le code de configuration n'est donné qu'à l'écran de la machine, jamais au réseau.
func TestCodeSeulementSurLaMachine(t *testing.T) {
	app := appliDeTest(t)
	h := app.routes()
	lire := func(depuis, hote string) string {
		req := httptest.NewRequest("GET", "/api/programme", nil)
		req.RemoteAddr, req.Host = depuis, hote
		rep := httptest.NewRecorder()
		h.ServeHTTP(rep, req)
		return rep.Body.String()
	}
	code := app.acces.CodeEcran()
	if !strings.Contains(lire("127.0.0.1:5000", "127.0.0.1:8642"), code) {
		t.Error("l'écran de la machine ne reçoit pas le code")
	}
	if strings.Contains(lire("192.168.1.30:5000", "192.168.1.20:8642"), code) {
		t.Error("le code part sur le réseau")
	}
}

func TestFavoriVersAdresseVue(t *testing.T) {
	app := appliDeTest(t)
	req := httptest.NewRequest("GET", "/api/favori", nil)
	req.Host = "192.168.1.20:8642"
	if got := app.adresseVue(req); got != "http://192.168.1.20:8642" {
		t.Errorf("adresse : %s", got)
	}
	req.Host = `piege"+alert(1)+"`
	if got := app.adresseVue(req); got != app.adresse {
		t.Errorf("adresse piégée acceptée : %s", got)
	}
}
