package nas

import (
	"errors"
	"os"
)

// swapBackupDirectory changes only fully staged private directories. A failed
// reload closes candidate VMs before restoring the exact previous directory.
// Failed rollback leaves recovery paths intact and returns every concrete error.
func swapBackupDirectory(current, candidate, previous string, reload func() error, closeCandidate func(), rename func(string, string) error) error {
	if rename == nil {
		rename = os.Rename
	}
	if err := rename(current, previous); err != nil {
		return errors.Join(err, reload())
	}
	if err := rename(candidate, current); err != nil {
		if rollback := rename(previous, current); rollback != nil {
			return errors.Join(err, rollback)
		}
		return errors.Join(err, reload())
	}
	if err := reload(); err != nil {
		closeCandidate()
		if failed := rename(current, candidate); failed != nil {
			return errors.Join(err, failed)
		}
		if rollback := rename(previous, current); rollback != nil {
			return errors.Join(err, rollback)
		}
		return errors.Join(err, reload())
	}
	return nil
}
