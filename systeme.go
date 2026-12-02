package main

// Actions sur l'appareil lui-même (Raspberry Pi), demandées depuis l'administration.
//
// L'appli tourne sans droits. Pour redémarrer le Pi, elle dépose une demande dans le dossier
// donné par -demandes (/run/diaporama-vo sur le Pi) ; un service root de systemd, déclenché par
// l'arrivée du fichier, l'exécute s'il fait partie de sa liste fermée (deploiement/installer.sh).
// /run est en mémoire : une demande ne survit pas au redémarrage qu'elle provoque.

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var actionsSysteme = map[string]string{
	"redemarrer":     "redémarrage de l'appareil",
	"relancer-ecran": "relance de l'affichage",
	"mettre-a-jour":  "mise à jour de l'appli",
}

func (a *Appli) apiSysteme(w http.ResponseWriter, r *http.Request) {
	if a.demandes == "" {
		erreur(w, http.StatusNotFound, "action possible seulement sur un Raspberry Pi installé avec l'installateur")
		return
	}
	action := r.PathValue("action")
	quoi, ok := actionsSysteme[action]
	if !ok {
		erreur(w, http.StatusBadRequest, "action inconnue")
		return
	}
	chemin := filepath.Join(a.demandes, "demande-"+action)
	contenu := fmt.Sprintf("%s depuis %s\n", time.Now().Format(time.RFC3339), ipDe(r))
	if err := os.WriteFile(chemin, []byte(contenu), 0o640); err != nil {
		erreur(w, http.StatusInternalServerError, "demande impossible : "+err.Error())
		return
	}
	log.Printf("%s demandé depuis %s", quoi, ipDe(r))
	envoyerJSON(w, map[string]bool{"ok": true})
}
