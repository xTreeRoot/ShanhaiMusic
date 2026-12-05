package local

import (
	"path/filepath"
)

// PrepareDirectoryMove rebases only this quiesced source's managed paths and
// stable track identities before its private data directory is atomically moved.
// It never copies or opens media in another device's directory.
func (s *Source) PrepareDirectoryMove(destination string) error {
	s.StopScanning()
	old := s.dir
	move := func(p string) string {
		relative, err := filepath.Rel(old, p)
		if err == nil && filepath.IsLocal(relative) {
			return filepath.Join(destination, relative)
		}
		return p
	}
	ids := map[string]string{}
	entries := map[string]entry{}
	for _, item := range s.cat.Load().items {
		e := item.entry
		next := move(e.Path)
		ids[item.id] = makeID("track", next)
		e.Path = next
		entries[next] = e
	}
	remap := func(values []string) {
		for i, v := range values {
			if next, ok := ids[v]; ok {
				values[i] = next
			}
		}
	}
	if err := s.change(func() error {
		for i, p := range s.lib.Folders {
			s.lib.Folders[i] = move(p)
		}
		remap(s.lib.Likes)
		remap(s.lib.Recent)
		for i := range s.lib.Playlists {
			remap(s.lib.Playlists[i].Tracks)
		}
		return nil
	}, false); err != nil {
		return err
	}
	items := make([]entry, 0, len(entries))
	for _, e := range entries {
		items = append(items, e)
	}
	s.cat.Store(buildCatalog(items))
	s.saveIndex(entries)
	s.dir = destination
	return nil
}
