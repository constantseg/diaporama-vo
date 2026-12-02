package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPlusRecente(t *testing.T) {
	cas := []struct {
		a, b    string
		attendu bool
	}{
		{"2026.12.02-2", "2026.12.02-1", true},
		{"2026.12.02-10", "2026.12.02-9", true},
		{"2026.12.02-9", "2026.12.02-10", false},
		{"2027.01.01-1", "2026.12.31-5", true},
		{"2026.12.02-1", "2026.12.02-1", false},
		{"", "2026.12.02-1", false},
		{"n'importe quoi", "2026.12.02-1", false},
	}
	for _, c := range cas {
		if got := plusRecente(c.a, c.b); got != c.attendu {
			t.Errorf("plusRecente(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestDerniereVersion(t *testing.T) {
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			w.WriteHeader(403)
			return
		}
		w.Write([]byte(`{"tag_name":"v2099.01.01-1","name":"Diaporama VO 2099.01.01-1"}`))
	}))
	defer gh.Close()
	ancienne := adresseDerniereVersion
	adresseDerniereVersion = gh.URL
	defer func() { adresseDerniereVersion = ancienne }()

	var m MiseAJour
	m.verifier(context.Background())
	if e := m.Etat(); e.Disponible != "2099.01.01-1" || e.Installee != version || e.Erreur != "" {
		t.Errorf("état : %+v", e)
	}
}
