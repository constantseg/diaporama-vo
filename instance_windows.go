//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

const consigneArret = "Ouvrez le Gestionnaire des tâches (Ctrl + Maj + Échap), sélectionnez « Diaporama VO », cliquez sur « Fin de tâche », puis relancez."

// arreterAutresInstances arrête les autres « Diaporama VO.exe », sans s'arrêter soi-même.
func arreterAutresInstances() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command("taskkill", "/F", "/IM", filepath.Base(exe), "/FI", fmt.Sprintf("PID ne %d", os.Getpid()))
	cacherFenetre(cmd)
	cmd.Run()
}

// alerte affiche une fenêtre de message : le programme n'a pas de console.
func alerte(message string) {
	titre, _ := syscall.UTF16PtrFromString("Diaporama VO")
	texte, _ := syscall.UTF16PtrFromString(message)
	const mbIconWarning = 0x30
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0,
		uintptr(unsafe.Pointer(texte)), uintptr(unsafe.Pointer(titre)), mbIconWarning)
}
