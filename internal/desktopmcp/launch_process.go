//go:build !unix

package desktopmcp

import (
	"os"
	"os/exec"
)

func restart(executable, socket string) error {
	cmd := exec.Command(executable, os.Args[1:]...)
	cmd.Env = automationEnvironment(socket)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
