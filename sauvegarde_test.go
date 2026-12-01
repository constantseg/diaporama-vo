package main

import (
	"archive/zip"
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSauvegardeAllerRetour(t *testing.T) {
	src := appliDeTest(t)
	os.WriteFile(filepath.Join(src.medias, "logo.png"), []byte("PNG"), 0o644)
	os.WriteFile(filepath.Join(src.medias, "pub1.mp4"), []byte("MP4"), 0o644)
	src.stock.Modifier(func(e *Etat) error {
		e.Reglages.NomGarage = "Garage Exemple"
		e.Reglages.Logo = "logo.png"
		e.Reglages.Resolution = "1280x720"
		e.Pubs = []*Pub{{ID: "p1", Nom: "Révision", Fichier: "pub1.mp4", Type: "video", Active: true}}
		return nil
	})
	src.stock.Importer(SourceLaCentrale, []Annonce{{Titre: "Renault Clio 5", Prix: 15000, Annee: 2021, Km: 30000, Lien: "a1"}})

	rep := httptest.NewRecorder()
	src.apiSauvegarde(rep, httptest.NewRequest("GET", "/api/sauvegarde", nil))
	zipPath := filepath.Join(t.TempDir(), "s.zip")
	os.WriteFile(zipPath, rep.Body.Bytes(), 0o644)

	dst := appliDeTest(t)
	res, err := dst.restaurer(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if res.Vehicules != 1 || res.Pubs != 1 || res.Medias != 2 {
		t.Errorf("restauration : %+v", res)
	}
	dst.stock.Lire(func(e *Etat) {
		if e.Reglages.NomGarage != "Garage Exemple" || e.Reglages.Resolution != "1280x720" || len(e.Vehicules) != 1 {
			t.Errorf("état restauré : %+v", e.Reglages)
		}
	})
	if b, _ := os.ReadFile(filepath.Join(dst.medias, "pub1.mp4")); string(b) != "MP4" {
		t.Error("vidéo non restaurée")
	}
	if _, err := os.Stat(filepath.Join(dst.dossier, "etat.avant-restauration.json")); err != nil {
		// pas d'état avant la restauration dans un dossier neuf : rien à garder
		_ = err
	}
}

// Le dossier « donnees » d'une installation Windows, zippé tel quel, avec un fichier piégé.
func TestRestaurationAncienDossier(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	ajouter := func(nom, contenu string) {
		f, _ := z.Create(nom)
		f.Write([]byte(contenu))
	}
	ajouter("DiaporamaVO/Lisez-moi.txt", "…")
	ajouter("DiaporamaVO/donnees/etat.json", `{"reglages":{"nomGarage":"Ancien","dureeVehicule":0,"sites":[]},"vehicules":[],"pubs":[]}`)
	ajouter("DiaporamaVO/donnees/medias/logo.png", "PNG")
	ajouter("DiaporamaVO/donnees/medias/../../piege.txt", "non")
	ajouter("DiaporamaVO/donnees/medias/sous/dossier.png", "non")
	ajouter("DiaporamaVO/donnees/journal.txt", "…")
	z.Close()
	chemin := filepath.Join(t.TempDir(), "ancien.zip")
	os.WriteFile(chemin, buf.Bytes(), 0o644)

	app := appliDeTest(t)
	res, err := app.restaurer(chemin)
	if err != nil {
		t.Fatal(err)
	}
	if res.Medias != 1 {
		t.Errorf("%d médias, attendu 1 (logo seulement)", res.Medias)
	}
	app.stock.Lire(func(e *Etat) {
		if e.Reglages.NomGarage != "Ancien" || e.Reglages.DureeVehicule != 10 || e.Reglages.Animations != AnimationsAuto {
			t.Errorf("réglages : %+v", e.Reglages)
		}
	})
	if _, err := os.Stat(filepath.Join(filepath.Dir(app.medias), "piege.txt")); err == nil {
		t.Error("fichier écrit hors du dossier des médias")
	}

	if _, err := app.restaurer(filepath.Join(t.TempDir(), "absent.zip")); err == nil {
		t.Error("fichier absent accepté")
	}
}
