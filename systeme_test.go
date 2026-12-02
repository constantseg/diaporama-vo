package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestActionsSysteme(t *testing.T) {
	app := appliDeTest(t)
	h := app.routes()
	demander := func(action, depuis, hote string) int {
		req := httptest.NewRequest("POST", "/api/systeme/"+action, strings.NewReader(""))
		req.RemoteAddr, req.Host = depuis, hote
		rep := httptest.NewRecorder()
		h.ServeHTTP(rep, req)
		return rep.Code
	}
	// Sans -demandes (Windows, tests) : pas d'action.
	if c := demander("redemarrer", "127.0.0.1:1", "127.0.0.1:8642"); c != 404 {
		t.Errorf("sans dossier de demandes : %d", c)
	}
	app.demandes = t.TempDir()
	if c := demander("redemarrer", "192.168.1.30:1", "192.168.1.20:8642"); c != 401 {
		t.Errorf("sans session depuis le réseau : %d", c)
	}
	if c := demander("eteindre-tout", "127.0.0.1:1", "127.0.0.1:8642"); c != 400 {
		t.Errorf("action hors liste : %d", c)
	}
	if c := demander("redemarrer", "127.0.0.1:1", "127.0.0.1:8642"); c != 200 {
		t.Errorf("redémarrage : %d", c)
	}
	if _, err := os.Stat(filepath.Join(app.demandes, "demande-redemarrer")); err != nil {
		t.Error("pas de fichier de demande")
	}
	fichiers, _ := os.ReadDir(app.demandes)
	if len(fichiers) != 1 {
		t.Errorf("%d fichiers dans le dossier des demandes", len(fichiers))
	}
}
