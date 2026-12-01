package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ancienExport lit le fichier produit par les anciens scripts Python :
// 10 annonces La Centrale puis 16 Ouest-France, souvent pour les mêmes véhicules.
func ancienExport(t *testing.T) (lc, of []Annonce) {
	t.Helper()
	data, err := os.ReadFile("testdata/ancien-export.json")
	if err != nil {
		t.Fatal(err)
	}
	var brut []struct {
		Title           string   `json:"title"`
		Subtitle        string   `json:"subtitle"`
		Price           string   `json:"price"`
		Characteristics []string `json:"characteristics"`
		Images          []string `json:"images"`
	}
	if err := json.Unmarshal(data, &brut); err != nil {
		t.Fatal(err)
	}
	chiffres := regexp.MustCompile(`\D`)
	nombre := func(s string) int { n, _ := strconv.Atoi(chiffres.ReplaceAllString(s, "")); return n }
	for i, b := range brut {
		a := Annonce{Titre: b.Title, Version: b.Subtitle, Prix: nombre(b.Price), Photos: b.Images, Lien: "annonce-" + strconv.Itoa(i)}
		for _, c := range b.Characteristics {
			switch {
			case len(c) == 4 && nombre(c) > 1900:
				a.Annee = nombre(c)
			case strings.HasSuffix(c, "km"):
				a.Km = nombre(c)
			case c == "Auto" || c == "Manuelle":
				a.Boite = c
			default:
				a.Carburant = c
			}
		}
		if strings.Contains(b.Images[0], "lacentrale") {
			lc = append(lc, a)
		} else {
			of = append(of, a)
		}
	}
	return lc, of
}

func stockDeTest(t *testing.T) (*Stock, *time.Time) {
	t.Helper()
	s, err := OuvrirStock(filepath.Join(t.TempDir(), "etat.json"))
	if err != nil {
		t.Fatal(err)
	}
	maintenant := time.Date(2026, 11, 14, 10, 0, 0, 0, time.Local)
	s.horloge = func() time.Time { return maintenant }
	return s, &maintenant
}

func TestFusionDesDeuxSites(t *testing.T) {
	lc, of := ancienExport(t)
	if len(lc) != 10 || len(of) != 16 {
		t.Fatalf("jeu de test inattendu : %d La Centrale, %d Ouest-France", len(lc), len(of))
	}
	s, _ := stockDeTest(t)

	res, err := s.Importer(SourceLaCentrale, lc)
	if err != nil {
		t.Fatal(err)
	}
	if res.Nouveaux != 10 {
		t.Errorf("La Centrale : %d nouveaux, attendu 10", res.Nouveaux)
	}
	res, _ = s.Importer(SourceOuestFrance, of)
	// Les 10 véhicules de La Centrale sont aussi sur Ouest-France : 6 seulement sont nouveaux.
	if res.Nouveaux != 6 {
		t.Errorf("Ouest-France : %d nouveaux, attendu 6", res.Nouveaux)
	}

	var fiches []Fiche
	s.Lire(func(e *Etat) { fiches = e.Fiches(s.horloge()) })
	if len(fiches) != 16 {
		t.Fatalf("%d véhicules, attendu 16", len(fiches))
	}
	for _, f := range fiches {
		if f.Titre == "Renault Arkana" {
			if len(f.Sources) != 2 {
				t.Errorf("Arkana : sources %v, attendu les deux sites", f.Sources)
			}
			if len(f.Photos) != 3 {
				t.Errorf("Arkana : %d photos, attendu les 3 de La Centrale", len(f.Photos))
			}
			if f.Km != 23500 || f.Boite != "Auto" {
				t.Errorf("Arkana : km %d boîte %q, attendu le km d'Ouest-France et la boîte de La Centrale", f.Km, f.Boite)
			}
		}
	}

	// Réimporter la même page ne crée pas de doublons.
	res, _ = s.Importer(SourceOuestFrance, of)
	if res.Nouveaux != 0 {
		t.Errorf("réimport : %d nouveaux, attendu 0", res.Nouveaux)
	}
}

func TestVehiculeVendu(t *testing.T) {
	lc, of := ancienExport(t)
	s, maintenant := stockDeTest(t)
	s.Importer(SourceLaCentrale, lc)
	s.Importer(SourceOuestFrance, of)

	// Le lendemain, le Kadjar (seulement sur Ouest-France) a disparu de la page.
	*maintenant = maintenant.Add(24 * time.Hour)
	var reste []Annonce
	for _, a := range of {
		if a.Titre != "Renault Kadjar" {
			reste = append(reste, a)
		}
	}
	res, _ := s.Importer(SourceOuestFrance, reste)
	if res.Disparus != 1 {
		t.Errorf("%d disparus, attendu 1", res.Disparus)
	}

	var prog []Element
	s.Lire(func(e *Etat) { prog = e.Programme(*maintenant) })
	for _, el := range prog {
		if el.Vehicule.Titre == "Renault Kadjar" {
			t.Error("le Kadjar vendu est encore dans le diaporama")
		}
	}
	// Les véhicules aussi sur La Centrale restent : La Centrale n'a pas été réimportée,
	// et l'Arkana est toujours sur Ouest-France.
	if len(prog) != 15 {
		t.Errorf("%d véhicules dans le diaporama, attendu 15", len(prog))
	}
}

func TestPubsDansLeProgramme(t *testing.T) {
	lc, _ := ancienExport(t)
	s, maintenant := stockDeTest(t)
	s.Importer(SourceLaCentrale, lc[:7])
	s.Modifier(func(e *Etat) error {
		e.Reglages.PubTousLes = 3
		e.Pubs = []*Pub{
			{ID: "a", Nom: "Révision", Active: true, Ordre: 1},
			{ID: "b", Nom: "Promo finie", Active: true, Fin: "2026-11-13", Ordre: 2},
			{ID: "c", Nom: "Pneus", Active: true, Fin: "2026-11-14", Ordre: 3},
			{ID: "d", Nom: "Désactivée", Active: false, Ordre: 4},
		}
		return nil
	})
	var prog []Element
	s.Lire(func(e *Etat) { prog = e.Programme(*maintenant) })
	var suite []string
	for _, el := range prog {
		if el.Type == "pub" {
			suite = append(suite, el.Pub.ID)
		} else {
			suite = append(suite, "v")
		}
	}
	// 7 véhicules, une pub tous les 3, en alternant les deux pubs valables.
	if got, want := strings.Join(suite, ""), "vvvavvvcv"; got != want {
		t.Errorf("programme %s, attendu %s", got, want)
	}
}

func TestJoliTitre(t *testing.T) {
	cas := map[string]string{
		"RENAULT CLIO V":            "Renault Clio V",
		"RENAULT MEGANE IV phase 2": "Renault Megane IV phase 2",
		"BMW SERIE 1":               "BMW Serie 1",
		"RENAULT ZOE":               "Renault Zoe",
		"Renault Captur":            "Renault Captur",
		"PEUGEOT 208":               "Peugeot 208",
	}
	for entree, attendu := range cas {
		if got := joliTitre(entree); got != attendu {
			t.Errorf("joliTitre(%q) = %q, attendu %q", entree, got, attendu)
		}
	}
}

// Installation neuve : listes vides, jamais null (sinon le diaporama et l'administration plantent).
func TestListesVidesJamaisNull(t *testing.T) {
	s, _ := OuvrirStock(filepath.Join(t.TempDir(), "etat.json"))
	s.Lire(func(e *Etat) {
		data, _ := json.Marshal(map[string]any{"elements": e.Programme(time.Now()), "fiches": e.Fiches(time.Now())})
		if strings.Contains(string(data), "null") {
			t.Errorf("liste null : %s", data)
		}
	})
}
