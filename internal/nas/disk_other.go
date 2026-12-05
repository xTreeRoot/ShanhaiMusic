//go:build !darwin && !linux

package nas

import "errors"

func availableDisk(string) (int64, error) {
	return 0, errors.New("backup disk-budget check unavailable on this host")
}
func requireDisk(string, int64) error {
	return errors.New("backup disk-budget check unavailable on this host")
}
