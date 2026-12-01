//go:build !windows

package main

import (
	"errors"
	"os/exec"
)

func cacherFenetre(*exec.Cmd) {}

func demarrageActif() bool { return false }

func changerDemarrage(bool) error {
	return errors.New("le lancement automatique ne se règle que sous Windows")
}
