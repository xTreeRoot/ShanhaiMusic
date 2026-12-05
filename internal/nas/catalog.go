package nas

import (
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"mygo-music/internal/local"
	"mygo-music/internal/music"
)

var errCatalogChanged = errors.New("catalog context changed")

func validCatalogContext(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// A continuation contains only a read operation and an opaque source revision.
// It has no credential fields. Plugin-owned opaque page tokens stay private
// and are only passed back to the same Source, never opened as browser URLs.
type queueContinuation struct {
	Source  string           `json:"source"`
	Context string           `json:"context"`
	Method  string           `json:"method"`
	ID      string           `json:"id,omitempty"`
	Query   string           `json:"query,omitempty"`
	Kind    music.SearchKind `json:"kind,omitempty"`
	Offset  int              `json:"offset"`
	Page    string           `json:"page,omitempty"`
	Visited []string         `json:"visited,omitempty"`
	Label   string           `json:"label,omitempty"`
}

func (page *queueContinuation) valid() bool {
	if len(page.Source) == 0 || len(page.Source) > 128 || !validCatalogContext(page.Context) || len(page.ID) > 4096 || len(page.Query) > 8192 || page.Offset < 0 || page.Offset > 10000000 {
		return false
	}
	if page.Method == "stationNext" {
		return page.ID != "" && len(page.Label) <= 240 && page.Query == "" && page.Kind == "" && page.Offset == 0 && page.Page == "" && len(page.Visited) == 0
	}
	if page.Label != "" {
		return false
	}
	if page.Method == "browse" {
		if page.Page == "" || len(page.Page) > 4096 || len(page.Visited) == 0 || len(page.Visited) > 2000 || page.ID != "" || page.Query != "" || page.Kind != "" || page.Offset != 0 {
			return false
		}
		seen := map[string]bool{}
		total := 0
		for _, token := range page.Visited {
			total += len(token)
			if len(token) > 4096 || seen[token] || token == page.Page || total > 131072 {
				return false
			}
			seen[token] = true
		}
		return true
	}
	if page.Page != "" || len(page.Visited) != 0 {
		return false
	}
	switch page.Method {
	case "search":
		switch page.Kind {
		case "", music.SearchTracks, music.SearchResources, music.SearchAlbums, music.SearchArtists, music.SearchPlaylists, music.SearchShows:
			return true
		}
	case "liked":
		return true
	case "playlist", "artist", "show":
		return page.ID != ""
	}
	return false
}

func invalidateCatalog(state *State, source string) {
	if state.SourceContexts == nil {
		state.SourceContexts = map[string]string{}
	}
	state.SourceContexts[source] = randomID()
	if state.Continuation != nil && state.Continuation.Source == source {
		state.Continuation = nil
	}
}

func (u *user) rotateCatalog(source string) error {
	return u.change(func(state *State) error { invalidateCatalog(state, source); return nil })
}

func (u *user) ensureCatalogContexts() error {
	ids := []string{local.ID}
	for id := range u.plugins {
		ids = append(ids, id)
	}
	missing := false
	for _, id := range ids {
		missing = missing || !validCatalogContext(u.state.SourceContexts[id])
	}
	if !missing {
		return nil
	}
	return u.change(func(state *State) error {
		for _, id := range ids {
			if !validCatalogContext(state.SourceContexts[id]) {
				invalidateCatalog(state, id)
			}
		}
		return nil
	})
}

func catalogMatches(state *State, source, context string) bool {
	return !state.Disabled[source] && context != "" && state.SourceContexts[source] == context
}

func (u *user) catalogMatches(source, context string) bool {
	u.promptMu.Lock()
	pending := u.prompts[source] != nil && u.prompts[source].Status == "pending"
	u.promptMu.Unlock()
	if pending {
		return false
	}
	u.stateMu.Lock()
	defer u.stateMu.Unlock()
	return catalogMatches(&u.state, source, context)
}

func catalogConflict(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusConflict)
	reply(w, map[string]string{"code": "catalog_context_changed", "error": "catalog source or account changed"})
}
