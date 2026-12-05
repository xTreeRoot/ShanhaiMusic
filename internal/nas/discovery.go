package nas

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"mygo-music/internal/discoveryprefs"
	"mygo-music/internal/i18n"
	"mygo-music/internal/local"
	"mygo-music/internal/music"
)

// The wire draft is separate from plugin code. The document/store and edit
// semantics are exactly those used by desktop discovery preferences.
type discoverySelection struct {
	Order   []string        `json:"order"`
	Enabled map[string]bool `json:"enabled"`
}

func (v discoverySelection) native() discoveryprefs.Selection {
	return discoveryprefs.Selection{Order: v.Order, Enabled: v.Enabled}
}
func presentDiscovery(v discoveryprefs.Selection) discoverySelection {
	return discoverySelection{Order: v.Order, Enabled: v.Enabled}
}

func discoveryDefinitions(src music.Source) []music.DiscoverySection {
	info := src.Info()
	if len(info.Discovery) > 0 {
		return info.Discovery
	}
	result := []music.DiscoverySection{{ID: "home", Title: i18n.T("Home"), Builtin: "home"}}
	if _, ok := src.(*local.Source); ok {
		return result
	}
	seen := map[string]bool{"home": true}
	for _, item := range info.Navigation {
		route, kind := item.Page, "page:"
		if route == "" {
			route, kind = item.Builtin, "collection:"
		}
		if route == "" || route == "home" || route == "search" || item.Placement == "personal" {
			continue
		}
		if item.Page == "" && !slices.Contains([]string{"playlists", "liked", "recent", "savedAlbums", "shows", "stations"}, item.Builtin) {
			continue
		}
		sum := sha256.Sum256([]byte(kind + route))
		id := fmt.Sprintf("nav-%x", sum[:12])
		if seen[id] {
			continue
		}
		seen[id] = true
		title := item.Title
		if title == "" {
			title = route
		}
		result = append(result, music.DiscoverySection{ID: id, Title: title, Page: item.Page, Builtin: item.Builtin})
	}
	return result
}
func discoveryDeclarations(src music.Source) []discoveryprefs.Section {
	definitions := discoveryDefinitions(src)
	result := make([]discoveryprefs.Section, 0, len(definitions))
	for _, s := range definitions {
		result = append(result, discoveryprefs.Section{ID: s.ID, DefaultEnabled: s.EnabledByDefault()})
	}
	return result
}
func hasDiscoveryHome(src music.Source) bool {
	for _, s := range discoveryDefinitions(src) {
		if s.Page != "" && src.Can("browse") || s.Builtin != "" && src.Can(s.Builtin) {
			return true
		}
	}
	return false
}
func (u *user) loadDiscoveryPreferences() error {
	u.discoveryPrefs = discoveryprefs.NewStore(filepath.Join(u.dir, "discovery-preferences"))
	doc, err := u.discoveryPrefs.Load()
	if err == nil {
		u.discoveryDoc = doc
	}
	return err
}
func (u *user) discoverySelection(src music.Source) discoveryprefs.Selection {
	u.discoveryMu.RLock()
	defer u.discoveryMu.RUnlock()
	return u.discoveryDoc.Resolve(src.Info().ID, discoveryDeclarations(src))
}
func (u *user) editDiscovery(src music.Source, before, draft discoverySelection) error {
	// Reject stale routes that the current code no longer declares. New sections
	// absent from an older draft remain off, per Document.Resolve's desktop rule.
	allowed := map[string]bool{}
	for _, s := range discoveryDefinitions(src) {
		allowed[s.ID] = true
	}
	if len(before.Order) > 128 || len(draft.Order) > 128 || len(before.Enabled) > 128 || len(draft.Enabled) > 128 {
		return errors.New("too many discovery sections")
	}
	for id := range draft.Enabled {
		if !allowed[id] {
			return errors.New("discovery sections changed; reopen display settings")
		}
	}
	u.discoveryMu.Lock()
	defer u.discoveryMu.Unlock()
	doc, err := u.discoveryPrefs.Update(func(latest discoveryprefs.Document, writer string) (discoveryprefs.Document, error) {
		return latest.Edit(src.Info().ID, before.native(), draft.native(), writer)
	})
	if err == nil {
		u.discoveryDoc = doc
	}
	return err
}

// Load only enabled independent routes. Disabled routes never yield cover URLs
// to the browser, so neither the host nor the page can prefetch their artwork.
func loadDiscovery(ctx context.Context, src music.Source, selection discoveryprefs.Selection) (*music.Browse, error) {
	page := &music.Browse{Title: src.Info().Name}
	definitions := discoveryDefinitions(src)
	for _, id := range selection.Order {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !selection.Enabled[id] {
			continue
		}
		index := slices.IndexFunc(definitions, func(s music.DiscoverySection) bool { return s.ID == id })
		if index < 0 {
			continue
		}
		item := definitions[index]
		if item.Builtin == "home" {
			home, err := src.Home()
			if err != nil && !errors.Is(err, music.ErrUnsupported) {
				page.Sections = append(page.Sections, music.Section{Title: item.Title, Empty: err.Error()})
			}
			if home != nil {
				// Keep legacy Home metadata already exposed by the Web adapter.
				if home.Title != "" {
					page.Title = home.Title
				}
				page.Subtitle = home.Subtitle
				page.ImageURL = home.ImageURL
				page.Description = home.Description
				for _, row := range home.Sections {
					if !slices.ContainsFunc(page.Sections, func(old music.Section) bool { return old.Title == row.Title }) {
						page.Sections = append(page.Sections, row)
					}
				}
			}
			continue
		}
		if slices.ContainsFunc(page.Sections, func(old music.Section) bool {
			return item.Page != "" && old.MorePage == item.Page || old.Title == item.Title
		}) {
			continue
		}
		section := music.Section{Title: item.Title, MorePage: item.Page, MoreBuiltin: item.Builtin}
		var err error
		if item.Page != "" {
			var result *music.Browse
			result, err = src.Browse(item.Page)
			if result != nil {
				for _, row := range result.Sections {
					section.Tracks = append(section.Tracks, row.Tracks...)
					section.Albums = append(section.Albums, row.Albums...)
					section.Artists = append(section.Artists, row.Artists...)
					section.Playlists = append(section.Playlists, row.Playlists...)
					section.Shows = append(section.Shows, row.Shows...)
					section.Stations = append(section.Stations, row.Stations...)
					section.Links = append(section.Links, row.Links...)
					if section.Empty == "" {
						section.Empty = row.Empty
					}
					if row.TrackLayout != "" {
						section.TrackLayout = row.TrackLayout
					}
				}
			}
		} else {
			switch item.Builtin {
			case "playlists":
				section.Playlists, err = src.Playlists()
			case "recent":
				section.Tracks, err = src.Recent()
			case "stations":
				section.Stations, err = src.Stations()
			case "shows":
				section.Shows, err = src.Shows()
			case "liked":
				var result *music.Page
				result, err = src.Liked(0)
				if result != nil {
					section.Tracks = result.Tracks
				}
			case "savedAlbums":
				var result *music.AlbumList
				result, err = src.SavedAlbums(0)
				if result != nil {
					section.Albums = result.Albums
				}
			}
		}
		if err != nil {
			section.Empty = err.Error()
		}
		section.Tracks = section.Tracks[:min(12, len(section.Tracks))]
		section.Albums = section.Albums[:min(12, len(section.Albums))]
		section.Artists = section.Artists[:min(12, len(section.Artists))]
		section.Playlists = section.Playlists[:min(12, len(section.Playlists))]
		section.Shows = section.Shows[:min(12, len(section.Shows))]
		section.Stations = section.Stations[:min(12, len(section.Stations))]
		section.Links = section.Links[:min(12, len(section.Links))]
		page.Sections = append(page.Sections, section)
	}
	return page, nil
}
