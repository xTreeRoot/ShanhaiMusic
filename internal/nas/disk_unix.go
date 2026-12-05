//go:build darwin || linux

package nas

import (
	"fmt"
	"syscall"
)

func availableDisk(path string) (int64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, err
	}
	return int64(stat.Bavail) * int64(stat.Bsize), nil
}
func requireDisk(path string, additional int64) error {
	free, err := availableDisk(path)
	if err != nil {
		return err
	}
	if additional < 0 || free < additional+(512<<20) {
		return fmt.Errorf("insufficient disk space for a safe backup/restore; needs %d additional bytes plus 512 MiB reserve", additional)
	}
	return nil
}
