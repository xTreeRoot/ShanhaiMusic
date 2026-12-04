// Package fusion defines the portable library shared by Shanhai clients.
package fusion

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid fusion library data")
	ErrMissing  = errors.New("fusion playlist not found")
	ErrTooLarge = errors.New("fusion library exceeds the node record limit")
	identifier  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
)

const MaxPayload = 95 << 10

// Ref is a platform identity. A local reference also names its owning device.
type Ref struct {
	Source string `json:"source"`
	ID     string `json:"id"`
	Device string `json:"device,omitempty"`
}

// Media points to the encrypted chunks owned by the local source device.
type Media struct {
	Index     string `json:"index"`
	Platform  string `json:"platform"`
	Created   int64  `json:"created"`
	Bytes     int64  `json:"bytes"`
	SHA256    string `json:"sha256"`
	Extension string `json:"extension"`
}

var mediaIndex = regexp.MustCompile(`^[a-f0-9]{32}$`)
var mediaHash = regexp.MustCompile(`^[a-f0-9]{64}$`)
var mediaExtension = regexp.MustCompile(`^[a-z0-9]{1,8}$`)

func (m Media) Valid() bool {
	return mediaIndex.MatchString(m.Index) && mediaHash.MatchString(m.SHA256) && mediaExtension.MatchString(m.Extension) &&
		(m.Platform == "desktop" || m.Platform == "ios" || m.Platform == "android") && m.Bytes > 0 && m.Bytes <= 16<<30
}

type Track struct {
	Ref
	Title    string `json:"title"`
	Artist   string `json:"artist,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Artwork  string `json:"artwork,omitempty"`
	Duration int64  `json:"duration,omitempty"`
	Media    *Media `json:"media,omitempty"`
}

type Link struct {
	Ref
	Title   string `json:"title"`
	Artwork string `json:"artwork,omitempty"`
	Count   int    `json:"count,omitempty"`
}

type Playlist struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Artwork string  `json:"artwork,omitempty"`
	Tracks  []Track `json:"tracks"`
}

type Library struct {
	Version   int        `json:"version"`
	Playlists []Playlist `json:"playlists"`
	Links     []Link     `json:"links"`
}

func Empty() Library {
	return Library{Version: 1, Playlists: []Playlist{}, Links: []Link{}}
}

func cleanText(s string, limit int, required bool) bool {
	return utf8.ValidString(s) && len(s) <= limit && (!required || strings.TrimSpace(s) != "") &&
		!strings.ContainsFunc(s, unicode.IsControl)
}

func (ref Ref) Valid() bool {
	return identifier.MatchString(ref.Source) && cleanText(ref.ID, 1024, true) &&
		(ref.Device == "" || (ref.Source == "local" && cleanText(ref.Device, 64, true))) &&
		(ref.Source != "local" || ref.Device != "")
}

// PublicArtwork excludes local paths and signed or credential-bearing URLs.
func PublicArtwork(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !cleanText(raw, 2048, true) {
		return ""
	}
	return raw
}

func (l Library) Validate() error {
	if l.Version != 1 || l.Playlists == nil || l.Links == nil {
		return ErrInvalid
	}
	ids := make(map[string]bool, len(l.Playlists))
	for _, list := range l.Playlists {
		if !identifier.MatchString(list.ID) || ids[list.ID] || !cleanText(list.Title, 240, true) ||
			PublicArtwork(list.Artwork) != list.Artwork || list.Tracks == nil {
			return ErrInvalid
		}
		ids[list.ID] = true
		tracks := make(map[Ref]bool, len(list.Tracks))
		for _, track := range list.Tracks {
			if !track.Ref.Valid() || tracks[track.Ref] || !cleanText(track.Title, 512, true) ||
				!cleanText(track.Artist, 512, false) || (track.Kind != "" && track.Kind != "audio" && track.Kind != "video") ||
				PublicArtwork(track.Artwork) != track.Artwork || track.Duration < 0 ||
				(track.Media != nil && (track.Device == "" || !track.Media.Valid())) {
				return ErrInvalid
			}
			tracks[track.Ref] = true
		}
	}
	links := make(map[Ref]bool, len(l.Links))
	for _, link := range l.Links {
		if !link.Ref.Valid() || link.Source == "local" || links[link.Ref] || !cleanText(link.Title, 512, true) ||
			PublicArtwork(link.Artwork) != link.Artwork || link.Count < 0 {
			return ErrInvalid
		}
		links[link.Ref] = true
	}
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if len(data) > MaxPayload {
		return ErrTooLarge
	}
	return nil
}

func (l *Library) Find(id string) *Playlist {
	for i := range l.Playlists {
		if l.Playlists[i].ID == id {
			return &l.Playlists[i]
		}
	}
	return nil
}

// Append keeps the first occurrence and preserves both input and playlist order.
func (p *Playlist) Append(tracks []Track) int {
	seen := make(map[Ref]bool, len(p.Tracks)+len(tracks))
	for _, track := range p.Tracks {
		seen[track.Ref] = true
	}
	before := len(p.Tracks)
	for _, track := range tracks {
		if !seen[track.Ref] {
			seen[track.Ref] = true
			p.Tracks = append(p.Tracks, track)
		}
	}
	return len(p.Tracks) - before
}

func (p *Playlist) Remove(ref Ref) {
	p.Tracks = slices.DeleteFunc(p.Tracks, func(track Track) bool { return track.Ref == ref })
}

func (l *Library) SetLink(link Link) {
	for i, old := range l.Links {
		if old.Ref == link.Ref {
			l.Links[i] = link
			return
		}
	}
	l.Links = append(l.Links, link)
}

func (l *Library) Unlink(ref Ref) {
	l.Links = slices.DeleteFunc(l.Links, func(link Link) bool { return link.Ref == ref })
}
