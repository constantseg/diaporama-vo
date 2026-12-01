//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

const cleDemarrage = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
const nomDemarrage = "DiaporamaVO"

// reg.exe évite une dépendance pour lire et écrire le registre ;
// CREATE_NO_WINDOW empêche une fenêtre noire de clignoter.
func reg(args ...string) error {
	cmd := exec.Command("reg", args...)
	cacherFenetre(cmd)
	return cmd.Run()
}

func cacherFenetre(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func demarrageActif() bool {
	return reg("query", cleDemarrage, "/v", nomDemarrage) == nil
}

func changerDemarrage(actif bool) error {
	if !actif {
		if !demarrageActif() {
			return nil
		}
		return reg("delete", cleDemarrage, "/v", nomDemarrage, "/f")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// Au démarrage de Windows, l'appli tourne sans ouvrir la page d'accueil.
	return reg("add", cleDemarrage, "/v", nomDemarrage, "/t", "REG_SZ", "/d", `"`+exe+`" -sans-navigateur -diaporama`, "/f")
}
