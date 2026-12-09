//go:build unix && !darwin

package desktopmcp

import (
	"os"
	"syscall"
)

func restart(executable, socket string) error {
	return syscall.Exec(executable, os.Args, automationEnvironment(socket))
}
