package fusion

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
)

type Request struct {
	Operation string  `json:"operation"`
	Playlist  string  `json:"playlist,omitempty"`
	Title     string  `json:"title,omitempty"`
	Source    string  `json:"source,omitempty"`
	Lists     []Ref   `json:"lists,omitempty"`
	Tracks    []Track `json:"tracks,omitempty"`
}

// Mutation contains the resolved identities and metadata to retry an edit after reconnecting.
type Mutation struct {
	Request Request `json:"request"`
	Links   []Link  `json:"links,omitempty"`
	Tracks  []Track `json:"tracks,omitempty"`
}

type Result struct {
	Tracks   []Track  `json:"tracks,omitempty"`
	Pending  bool     `json:"pending,omitempty"`
	Library  *Library `json:"library,omitempty"`
	Choices  []Link   `json:"choices,omitempty"`
	Local    []Link   `json:"local,omitempty"`
	Playlist string   `json:"playlist,omitempty"`
	Added    int      `json:"added,omitempty"`
	Skipped  int      `json:"skipped,omitempty"`
}

func NewID() string {
	var bytes [16]byte
	rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}

// Edit prepares an idempotent change before the network CAS loop starts.
func Edit(req Request, links []Link, tracks []Track) (string, func(*Library) error, error) {
	id := req.Playlist
	title := strings.TrimSpace(req.Title)
	switch req.Operation {
	case "create", "merge":
		if !cleanText(title, 240, true) {
			return "", nil, errors.New("enter a valid playlist name")
		}
		if id == "" {
			id = NewID()
		}
		return id, func(doc *Library) error {
			if doc.Find(id) != nil {
				return nil
			}
			for _, list := range doc.Playlists {
				if list.Title == title {
					return errors.New("a playlist with that name already exists")
				}
			}
			list := Playlist{ID: id, Title: title, Tracks: []Track{}}
			if len(links) != 0 {
				list.Artwork = links[0].Artwork
			}
			list.Append(doc.withSharedMedia(tracks))
			doc.Playlists = append(doc.Playlists, list)
			return nil
		}, nil
	case "link", "unlink":
		if len(req.Lists) == 0 {
			return "", nil, ErrInvalid
		}
		return "", func(doc *Library) error {
			for _, link := range links {
				doc.SetLink(link)
			}
			if req.Operation == "unlink" {
				for _, ref := range req.Lists {
					doc.Unlink(ref)
				}
			}
			return nil
		}, nil
	case "rename", "append", "remove":
		if id == "" || req.Operation == "rename" && !cleanText(title, 240, true) {
			return "", nil, ErrInvalid
		}
		return id, func(doc *Library) error {
			list := doc.Find(id)
			if list == nil {
				return ErrMissing
			}
			switch req.Operation {
			case "rename":
				for _, other := range doc.Playlists {
					if other.ID != id && other.Title == title {
						return errors.New("a playlist with that name already exists")
					}
				}
				list.Title = title
			case "append":
				list.Append(doc.withSharedMedia(tracks))
			case "remove":
				for _, track := range tracks {
					list.Remove(track.Ref)
				}
			}
			return nil
		}, nil
	default:
		return "", nil, ErrInvalid
	}
}

func (l *Library) withSharedMedia(tracks []Track) []Track {
	var copies []Track
	for i, track := range tracks {
		if track.Device == "" || track.Media != nil {
			continue
		}
		for _, list := range l.Playlists {
			for _, existing := range list.Tracks {
				if existing.Ref != track.Ref || existing.Media == nil {
					continue
				}
				if copies == nil {
					copies = append([]Track(nil), tracks...)
				}
				copies[i].Media = existing.Media
				break
			}
		}
	}
	if copies == nil {
		return tracks
	}
	return copies
}
