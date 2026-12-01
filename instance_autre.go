//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

const consigneArret = "Arrêtez-la avec la commande « pkill -x diaporama-vo », puis relancez."

// arreterAutresInstances arrête les autres processus lancés depuis un programme du
// même nom (diaporama-vo), sans s'arrêter soi-même. Lit /proc : Linux seulement.
func arreterAutresInstances() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	nom := filepath.Base(exe)
	dossiers, _ := os.ReadDir("/proc")
	for _, d := range dossiers {
		pid, err := strconv.Atoi(d.Name())
		if err != nil || pid == os.Getpid() {
			continue
		}
		cible, err := os.Readlink(filepath.Join("/proc", d.Name(), "exe"))
		if err == nil && filepath.Base(cible) == nom {
			syscall.Kill(pid, syscall.SIGTERM)
		}
	}
}

// alerte écrit le message dans le terminal et, si possible, dans une fenêtre.
func alerte(message string) {
	fmt.Fprintln(os.Stderr, message)
	if p, err := exec.LookPath("zenity"); err == nil {
		exec.Command(p, "--error", "--title=Diaporama VO", "--text="+message).Run()
	} else if p, err := exec.LookPath("notify-send"); err == nil {
		exec.Command(p, "Diaporama VO", message).Run()
	}
}
