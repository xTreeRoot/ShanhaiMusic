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

// The Windows user profile supplies the ACL for its AF_UNIX socket.
func privateMode(os.FileInfo) bool { return true }
