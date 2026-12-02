//go:build !darwin

package vlc

import "errors"

func New() (Engine, error) {
	return nil, errors.New("universal playback is not available on this desktop platform")
}
