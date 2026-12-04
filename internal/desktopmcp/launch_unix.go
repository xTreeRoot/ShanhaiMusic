//go:build unix

package desktopmcp

import (
	"os"
	"syscall"
)

func restart(executable, socket string) error {
	return syscall.Exec(executable, os.Args, automationEnvironment(socket))
}

func privateMode(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid() && info.Mode().Perm()&0o077 == 0
}
