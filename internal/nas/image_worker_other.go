//go:build !darwin

package nas

import (
	"errors"
	"io"
)

const nativeImageAvailable = false

func RunImageWorker(io.Reader, io.Writer) error {
	return errors.New("system HEIF decoder is not available on this platform")
}
