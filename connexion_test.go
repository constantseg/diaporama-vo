package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestMotDePasse(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "acces.json")
	a, _ := OuvrirAcces(chemin)
	if a.Defini() {
		t.Fatal("mot de passe défini au départ")
	}
	if _, err := a.Connecter("ip", "1234"); err == nil {
		t.Error("connexion sans mot de passe défini")
	}
	if _, err := a.ChangerMotDePasse("123"); err != errMdpTropCourt {
		t.Errorf("mot de passe trop court accepté : %v", err)
	}
	if _, err := a.ChangerMotDePasse("1234"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Connecter("ip", "4321"); err == nil {
		t.Error("mauvais mot de passe accepté")
	}
	jeton, err := a.Connecter("ip", "1234")
	if err != nil || !a.SessionValide(jeton) {
		t.Fatalf("connexion : %v", err)
	}

	// Relu depuis le disque : mot de passe et session survivent au redémarrage.
	b, err := OuvrirAcces(chemin)
	if err != nil || !b.Defini() || !b.SessionValide(jeton) {
		t.Fatalf("relecture : %v", err)
	}
	b.Deconnecter(jeton)
	if b.SessionValide(jeton) {
		t.Error("session encore valide après déconnexion")
	}

	// Une session expire au bout de 30 jours.
	j2, _ := b.Connecter("ip", "1234")
	b.horloge = func() time.Time { return time.Now().Add(dureeSession + time.Hour) }
	if b.SessionValide(j2) {
		t.Error("session expirée acceptée")
	}
}

func TestTropDEssais(t *testing.T) {
	a, _ := OuvrirAcces(filepath.Join(t.TempDir(), "acces.json"))
	a.ChangerMotDePasse("1234")
	for i := 0; i < essaisParIPMax; i++ {
		a.Connecter("10.0.0.9", "faux")
	}
	if _, err := a.Connecter("10.0.0.9", "1234"); err != errTropDEssais {
		t.Errorf("pas de blocage après %d erreurs : %v", essaisParIPMax, err)
	}
	if _, err := a.Connecter("10.0.0.8", "1234"); err != nil {
		t.Errorf("une autre adresse est bloquée : %v", err)
	}
	maintenant := time.Now()
	a.horloge = func() time.Time { return maintenant.Add(fenetreEssais + time.Second) }
	if _, err := a.Connecter("10.0.0.9", "1234"); err != nil {
		t.Errorf("toujours bloqué après %v : %v", fenetreEssais, err)
	}
}

func TestCodeEcran(t *testing.T) {
	a, _ := OuvrirAcces(filepath.Join(t.TempDir(), "acces.json"))
	code := a.CodeEcran()
	if len(code) != 6 || a.CodeEcran() != code {
		t.Fatalf("code de première configuration : %q", code)
	}
	if _, err := a.DefinirAvecCode("ip", "000000x", "1234"); err != errCodeFaux {
		t.Errorf("faux code accepté : %v", err)
	}
	jeton, err := a.DefinirAvecCode("ip", code, "abcd")
	if err != nil || !a.SessionValide(jeton) {
		t.Fatalf("première configuration : %v", err)
	}
	if a.CodeEcran() != "" {
		t.Error("le code reste affiché une fois le mot de passe choisi")
	}

	// Mot de passe oublié : un code pendant 15 minutes, et une seule demande toutes les 30 s.
	if err := a.DemanderCode(); err != nil {
		t.Fatal(err)
	}
	if err := a.DemanderCode(); err == nil {
		t.Error("deux demandes de code coup sur coup")
	}
	oubli := a.CodeEcran()
	if oubli == "" || oubli == code {
		t.Fatalf("code d'oubli : %q", oubli)
	}
	if _, err := a.DefinirAvecCode("ip2", oubli, "nouveau"); err != nil {
		t.Fatal(err)
	}
	if a.SessionValide(jeton) {
		t.Error("l'ancienne session survit au changement de mot de passe")
	}
	if _, err := a.Connecter("ip3", "nouveau"); err != nil {
		t.Errorf("nouveau mot de passe refusé : %v", err)
	}

	// Cinq erreurs sur le code l'annulent.
	a.dernier = time.Time{}
	a.DemanderCode()
	vrai := a.CodeEcran()
	for i := 0; i < essaisCodeMax; i++ {
		a.DefinirAvecCode("ip-"+string(rune('a'+i)), "999999x", "nouveau2")
	}
	if a.CodeEcran() != "" {
		t.Error("le code reste valable après 5 erreurs")
	}
	if _, err := a.DefinirAvecCode("ip-z", vrai, "nouveau2"); err == nil {
		t.Error("code annulé encore accepté")
	}
}
