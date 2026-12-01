package main

import "testing"

func TestNettoyerSites(t *testing.T) {
	sites := nettoyerSites([]Site{
		{ID: "lacentrale", Nom: "La Centrale", Lien: "https://pros.lacentrale.fr/C000000"},
		{Nom: "Leboncoin pro", Lien: "https://www.leboncoin.fr/boutique/123/garage-exemple"},
		{Nom: "Autosphère", Lien: "https://www.autosphere.fr/garage/garage-exemple"},
		{Nom: "Le Parking Garage"},
		{Nom: "doublon", Lien: "https://pros.lacentrale.fr/autre"},
		{Nom: "", Lien: ""},
	})
	attendus := []string{"lacentrale", "leboncoin", "autosphere.fr", "le-parking-garage"}
	if len(sites) != len(attendus) {
		t.Fatalf("%d sites : %+v", len(sites), sites)
	}
	for i, id := range attendus {
		if sites[i].ID != id {
			t.Errorf("site %d : identifiant %q, attendu %q", i, sites[i].ID, id)
		}
	}
}

// Un import depuis un site absent de la liste l'y ajoute, avec la page où le favori a été cliqué.
func TestNouveauSiteParImport(t *testing.T) {
	r := reglagesParDefaut()
	r.ajouterSite("autosphere.fr", "autosphere.fr", "https://www.autosphere.fr/garage/garage-exemple")
	r.ajouterSite(SourceLeboncoin, "Leboncoin", "https://www.leboncoin.fr/boutique/123/garage-exemple")
	r.ajouterSite(SourceLeboncoin, "Leboncoin", "https://www.leboncoin.fr/boutique/123/garage-exemple?page=2")
	if len(r.Sites) != 4 || r.nomSite("autosphere.fr") != "autosphere.fr" {
		t.Errorf("sites : %+v", r.Sites)
	}
	if l := r.lienSite(SourceLeboncoin); l != "https://www.leboncoin.fr/boutique/123/garage-exemple" {
		t.Errorf("Leboncoin : la première page doit être gardée, pas %s", l)
	}
}

// Trois sites pour le même véhicule : une seule fiche, qui garde les trois liens.
func TestTroisSites(t *testing.T) {
	s, _ := stockDeTest(t)
	clio := func(lien string, km int) []Annonce {
		return []Annonce{{Titre: "Renault Clio 5", Prix: 19990, Annee: 2023, Km: km, Lien: lien, Photos: []string{"p.jpg"}}}
	}
	s.Importer(SourceLaCentrale, clio("lc", 7000))
	s.Importer(SourceOuestFrance, clio("zc", 7012))
	s.Importer(SourceLeboncoin, clio("lbc", 7000))
	var fiches []Fiche
	s.Lire(func(e *Etat) { fiches = e.Fiches(s.horloge()) })
	if len(fiches) != 1 || len(fiches[0].Sources) != 3 {
		t.Fatalf("fiches : %+v", fiches)
	}
	if fiches[0].Km != 7012 {
		t.Errorf("km %d : les textes de Zoomcar doivent passer en dernier", fiches[0].Km)
	}
}
