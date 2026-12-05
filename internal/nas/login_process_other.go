//go:build !darwin && !linux

package nas

import "os/exec"

func configureLoginProcess(cmd *exec.Cmd) {}
func killLoginProcess(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
