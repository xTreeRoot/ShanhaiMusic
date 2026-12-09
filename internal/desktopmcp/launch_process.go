//go:build !unix || darwin

package desktopmcp

import (
	"os"
	"os/exec"
)

func restart(executable, socket string) error {
	// macOS records the process's audit identity before main. Replacing that
	// process with exec changes its pid version, leaving Dock and MenuBarAgent
	// with a stale identity. A new process registers its own identity instead.
	cmd := exec.Command(executable, os.Args[1:]...)
	cmd.Env = automationEnvironment(socket)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
