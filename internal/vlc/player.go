// Package vlc adapts the pinned libVLC 3 ABI without replacing Shanhai's queue or UI.
package vlc

import "time"

type Track struct {
	ID   int32
	Name string
}

// Engine methods are called on the main thread. libVLC owns its decoder threads.
type Engine interface {
	Open(string, map[string]string, time.Duration, bool) error
	Close()
	Play(bool)
	Seek(time.Duration)
	Position() time.Duration
	Duration() time.Duration
	State() int32
	Volume(float64)
	SetDrawable(uintptr)
	Rate(float32) error
	Tracks(bool) []Track
	SelectTrack(bool, int32)
	SetAspect(string)
	AddSubtitle(string) error
}
