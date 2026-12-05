package nas

import (
	"errors"
	"regexp"

	"mygo-music/internal/music"
)

var (
	errSessionChanged = errors.New("playback session changed in another page")
	writerID          = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,96}$`)
)

// Writer revisions fence an old page after a newer page claims playback.
// They order state writes only; authentication remains the existing app grant.
type sessionLease struct {
	ID       string `json:"id,omitempty"`
	Revision string `json:"revision"`
	Sequence uint64 `json:"sequence"`
}

type sessionWrite struct {
	ID       string `json:"id"`
	Base     string `json:"base"`
	Sequence uint64 `json:"sequence"`
}

func acceptSessionWrite(state *State, write *sessionWrite, progress bool) (stale bool, err error) {
	if write == nil {
		if progress {
			return false, errors.New("progress writer required")
		}
		state.SessionWrite = &sessionLease{Revision: randomID()}
		return false, nil
	}
	if !writerID.MatchString(write.ID) || write.Sequence == 0 || write.Sequence > 1<<53-1 || write.Base != "" && !validCatalogContext(write.Base) {
		return false, errors.New("invalid playback writer")
	}
	current := state.SessionWrite
	if current != nil && current.ID == write.ID {
		if write.Sequence <= current.Sequence {
			return true, nil
		}
		current.Sequence = write.Sequence
		return false, nil
	}
	revision := ""
	if current != nil {
		revision = current.Revision
	}
	if progress || write.Base != revision {
		return false, errSessionChanged
	}
	state.SessionWrite = &sessionLease{ID: write.ID, Revision: randomID(), Sequence: write.Sequence}
	return false, nil
}

func sameSessionTrack(a, b music.Track) bool {
	return a.Source == b.Source && a.ID == b.ID && a.Device == b.Device
}
