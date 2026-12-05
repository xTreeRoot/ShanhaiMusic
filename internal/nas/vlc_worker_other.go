//go:build !darwin

package nas

import (
	"errors"
	"io"
)

func RunVLCWorker(io.Reader) error {
	return errors.New("VLC bridge runtime is not available on this platform")
}
