package edge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"mygo-music/internal/fusion"
)

const fusionLibraryKey = "fusion-library"

// FusionDevice identifies this binding without exposing its authorization.
func (s *Sync) FusionDevice() string {
	op, _ := s.settingsOperation()
	if op.usable() {
		return op.grant.DeviceID
	}
	return ""
}

// FusionLibrary reads or conditionally changes the encrypted library. A mutation
// is replayed against the latest revision upon conflict, so it must be idempotent.
func (s *Sync) FusionLibrary(ctx context.Context, mutate func(*fusion.Library) error) (fusion.Library, error) {
	op, err := s.settingsOperation()
	if err != nil {
		return fusion.Library{}, err
	}
	current := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.current(ctx, "", op)
	}
	var retry error
	for range 6 {
		if !current() {
			return fusion.Library{}, context.Canceled
		}
		doc := fusion.Empty()
		envelope, tag, err := s.client.getData(ctx, op.grant, "app", fusionLibraryKey)
		switch {
		case err == nil:
			if envelope.Format != 1 || openData(op.recovery, op.grant.SpaceID, "app", fusionLibraryKey, envelope, &doc) != nil {
				return fusion.Library{}, fusion.ErrInvalid
			}
			if err = doc.Validate(); err != nil {
				return fusion.Library{}, err
			}
		case dataStatus(err, http.StatusNotFound, "not_found"):
			tag = "*"
		case retryData(err):
			retry = err
			continue
		default:
			return fusion.Library{}, err
		}
		if !current() {
			return fusion.Library{}, context.Canceled
		}
		if mutate == nil {
			return doc, nil
		}
		before, err := json.Marshal(doc)
		if err != nil {
			return fusion.Library{}, err
		}
		if err = mutate(&doc); err != nil {
			return fusion.Library{}, err
		}
		if err = doc.Validate(); err != nil {
			return fusion.Library{}, err
		}
		after, err := json.Marshal(doc)
		if err != nil {
			return fusion.Library{}, err
		}
		if bytes.Equal(before, after) {
			return doc, nil
		}
		sealed, err := sealData(op.recovery, op.grant.SpaceID, "app", fusionLibraryKey, 1, doc)
		if err != nil {
			return fusion.Library{}, err
		}
		if !current() {
			return fusion.Library{}, context.Canceled
		}
		err = s.client.changeData(ctx, op.grant, "app", fusionLibraryKey, tag, &sealed)
		if err == nil && current() {
			return doc, nil
		}
		if err == nil {
			return fusion.Library{}, context.Canceled
		}
		if !dataStatus(err, http.StatusPreconditionFailed, "") && !retryData(err) {
			return fusion.Library{}, err
		}
		retry = err
	}
	if retryData(retry) {
		return fusion.Library{}, retry
	}
	return fusion.Library{}, errors.New("fusion library changed during sync; retry")
}

type fusionCache struct {
	Document fusion.Library    `json:"document"`
	Pending  []fusion.Mutation `json:"pending,omitempty"`
}

// Pending edits are kept per binding and replayed in order against the latest
// remote revision. An ambiguous write can be retried with the same playlist ID.
func (s *Sync) FusionCached(ctx context.Context, mutation *fusion.Mutation) (fusion.Library, bool, int, error) {
	s.fusion.Lock()
	defer s.fusion.Unlock()
	op, err := s.settingsOperation()
	if err != nil {
		return fusion.Library{}, false, 0, err
	}
	current := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.current(ctx, "", op)
	}
	binding := sha256.Sum256([]byte(op.grant.SpaceID + "\x00" + op.grant.DeviceID))
	path := filepath.Join(filepath.Dir(s.file), "fusion-"+hex.EncodeToString(binding[:])+".json")
	cache := fusionCache{Document: fusion.Empty()}
	raw, err := os.ReadFile(path)
	if err == nil {
		if len(raw) > 2<<20 || json.Unmarshal(raw, &cache) != nil || cache.Document.Validate() != nil {
			return fusion.Library{}, false, 0, fusion.ErrInvalid
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fusion.Library{}, false, 0, err
	}

	changes := cache.Pending
	if mutation != nil {
		changes = append(changes, *mutation)
	}
	added := 0
	apply := func(doc *fusion.Library) error {
		for i, m := range changes {
			_, edit, err := fusion.Edit(m.Request, m.Links, m.Tracks)
			if err != nil {
				return err
			}
			before := 0
			if list := doc.Find(m.Request.Playlist); list != nil {
				before = len(list.Tracks)
			}
			if err = edit(doc); err != nil {
				return err
			}
			if list := doc.Find(m.Request.Playlist); list != nil && mutation != nil && i == len(changes)-1 {
				added = max(0, len(list.Tracks)-before)
			}
		}
		return doc.Validate()
	}
	var edit func(*fusion.Library) error
	if len(changes) > 0 {
		edit = apply
	}
	doc, err := s.FusionLibrary(ctx, edit)
	if !current() {
		return fusion.Library{}, false, 0, context.Canceled
	}
	if err == nil {
		synced, encodeErr := json.Marshal(fusionCache{Document: doc})
		if encodeErr != nil {
			return fusion.Library{}, false, 0, encodeErr
		}
		if err := writePrivate(path, synced); err != nil {
			return fusion.Library{}, false, 0, err
		}
		return doc, false, added, nil
	}
	if !retryData(err) {
		return fusion.Library{}, false, 0, err
	}
	if len(changes) == 0 {
		if raw == nil {
			return fusion.Library{}, false, 0, err
		}
		return cache.Document, false, 0, nil
	}
	optimistic := fusion.Empty()
	// Replay from the last synchronized document without mutating that document.
	if raw != nil {
		var clone fusionCache
		if json.Unmarshal(raw, &clone) != nil {
			return fusion.Library{}, false, 0, fusion.ErrInvalid
		}
		optimistic = clone.Document
	}
	if err = apply(&optimistic); err != nil {
		return fusion.Library{}, false, 0, err
	}
	cache.Pending = changes
	payload, err := json.Marshal(cache)
	if err != nil {
		return fusion.Library{}, false, 0, err
	}
	if len(payload) > 2<<20 {
		return fusion.Library{}, false, 0, fusion.ErrTooLarge
	}
	if err = writePrivate(path, payload); err != nil {
		return fusion.Library{}, false, 0, err
	}
	return optimistic, true, added, nil
}
