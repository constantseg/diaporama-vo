package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Deux pages de galerie Zoomcar enregistrées le 2026-11-14, réduites aux cartes d'annonces
// et anonymisées (garage, numéros d'annonces) : 12 + 6 véhicules.
func pageTest(t *testing.T, n string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/zoomcar-page" + n + ".html")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLireZoomcar(t *testing.T) {
	p1 := lireZoomcar(pageTest(t, "1"))
	p2 := lireZoomcar(pageTest(t, "2"))
	if len(p1) != 12 || len(p2) != 6 {
		t.Fatalf("%d + %d annonces, attendu 12 + 6", len(p1), len(p2))
	}
	clio, ok := p1["10000001"]
	if !ok {
		t.Fatal("la Clio 5 (10000001) manque")
	}
	attendu := Annonce{Titre: "Renault Clio 5", Version: "Techno E-Tech full hybrid 145 ch GSR2", Prix: 20900, Annee: 2025, Km: 2810, Carburant: "Hybride"}
	if clio.Titre != attendu.Titre || clio.Version != attendu.Version || clio.Prix != attendu.Prix ||
		clio.Annee != attendu.Annee || clio.Km != attendu.Km || clio.Carburant != attendu.Carburant {
		t.Errorf("Clio lue : %+v", clio)
	}
	if len(clio.Photos) != 1 || strings.Contains(clio.Photos[0], "rcrop") || !strings.HasPrefix(clio.Photos[0], "https://img.zoomcar.fr/annonces/10000001_1_") {
		t.Errorf("photo : %v", clio.Photos)
	}
	if !strings.HasPrefix(clio.Lien, "https://zoomcar.fr/pro/garage-exemple-ville-v999/nos-occasions-galerie/renault/") {
		t.Errorf("lien : %s", clio.Lien)
	}
	for id, a := range p2 {
		if a.Titre == "" || a.Prix == 0 || a.Annee == 0 || len(a.Photos) == 0 {
			t.Errorf("annonce %s incomplète : %+v", id, a)
		}
	}
}

func TestPageBloquee(t *testing.T) {
	blocage := `<html><body><iframe id="main-iframe" src="/_Incapsula_Resource?x">Request unsuccessful. Incapsula incident ID: 1-2</iframe></body></html>`
	if !pageBloquee(blocage) {
		t.Error("la page de blocage Imperva n'est pas reconnue")
	}
	if pageBloquee(pageTest(t, "1")) {
		t.Error("une vraie page est prise pour un blocage")
	}
}

// Parcours complet : lecture directe des pages jusqu'à la dernière, puis import.
func TestRecupererZoomcar(t *testing.T) {
	pages := map[string]string{"1": pageTest(t, "1"), "2": pageTest(t, "2")}
	demandes := 0
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		demandes++
		page, ok := pages[r.URL.Query().Get("page")]
		if !ok {
			page = pages["2"] // comme le vrai site : au-delà de la dernière page, on retombe sur la dernière
		}
		w.Write([]byte(page))
	}))
	defer site.Close()

	stock, err := OuvrirStock(filepath.Join(t.TempDir(), "etat.json"))
	if err != nil {
		t.Fatal(err)
	}
	stock.Modifier(func(e *Etat) error { e.Reglages.Sites[1].Lien = site.URL + "/galerie/"; return nil })
	app := &Appli{stock: stock, dossier: t.TempDir(), automate: &Automate{}}

	res, err := app.recupererZoomcar(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Recus != 18 || res.Nouveaux != 18 {
		t.Errorf("import : %+v, attendu 18 véhicules", res)
	}
	if demandes != 3 {
		t.Errorf("%d pages demandées, attendu 3 (la 3e ne contient rien de nouveau)", demandes)
	}
	if e := app.automate.Etat(); e.Methode != "direct" || e.Nombre != 18 || e.Erreur != "" {
		t.Errorf("état : %+v", e)
	}
}

func TestAncienneAdresseRemplacee(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "etat.json")
	os.WriteFile(chemin, []byte(`{"reglages":{"lienLaCentrale":"https://pros.lacentrale.fr/C000000","lienOuestFrance":"https://www.ouestfrance-auto.com/pro/garage-exemple-999/nos-occasions-galerie/?hPP=100"}}`), 0o644)
	s, err := OuvrirStock(chemin)
	if err != nil {
		t.Fatal(err)
	}
	// L'ancienne adresse Ouest-France ne mène plus aux annonces : elle est oubliée.
	if l := s.etat.Reglages.lienSite(SourceOuestFrance); l != "" {
		t.Errorf("adresse : %s", l)
	}
	if l := s.etat.Reglages.lienSite(SourceLaCentrale); l != "https://pros.lacentrale.fr/C000000" {
		t.Errorf("La Centrale : %s", l)
	}
	if len(s.etat.Reglages.Sites) != 3 || s.etat.Reglages.LienOuestFrance != "" {
		t.Errorf("sites : %+v", s.etat.Reglages)
	}
}
