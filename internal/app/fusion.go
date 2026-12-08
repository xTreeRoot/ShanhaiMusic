package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mygo-music/internal/edge"
	"mygo-music/internal/fusion"
	"mygo-music/internal/local"
	"mygo-music/internal/music"
)

type fusionSource struct {
	source    music.Source
	playlists bool
}

type fusionBackend struct {
	service *edge.Sync
	local   *local.Source
	sources map[string]fusionSource
}

func (a *app) fusionBackend() fusionBackend {
	b := fusionBackend{service: a.edge.service, local: a.local, sources: map[string]fusionSource{}}
	for _, lib := range a.libs {
		if lib.src != nil && lib.src != a.local {
			b.sources[lib.id] = fusionSource{lib.src, lib.can("playlists")}
		}
	}
	return b
}

func portableTrack(source, device string, track music.Track) fusion.Track {
	title := strings.TrimSpace(track.Name)
	if title == "" {
		title = track.ID
	}
	kind := "audio"
	if track.ResourceType == "video" || strings.HasPrefix(track.ResourceType, "video/") {
		kind = "video"
	}
	return fusion.Track{
		Ref:   fusion.Ref{Source: source, ID: track.ID, Device: device},
		Title: title, Artist: track.ArtistNames(), Artwork: fusion.PublicArtwork(track.Album.ImageURL),
		Kind: kind, Duration: track.Duration,
	}
}

func (b fusionBackend) platformLists(ctx context.Context, source string) ([]fusion.Link, error) {
	plugin, found := b.sources[source]
	if !found || !plugin.playlists {
		return nil, fmt.Errorf("%s: %w", source, music.ErrUnsupported)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lists, err := plugin.source.Playlists()
	if err != nil {
		return nil, err
	}
	out := make([]fusion.Link, 0, len(lists))
	for _, list := range lists {
		ref := fusion.Ref{Source: source, ID: list.ID}
		if ref.Valid() && strings.TrimSpace(list.Name) != "" {
			out = append(out, fusion.Link{Ref: ref, Title: list.Name, Artwork: fusion.PublicArtwork(list.ImageURL), Count: list.TrackCount})
		}
	}
	return out, nil
}

func (b fusionBackend) platformPlaylist(ctx context.Context, ref fusion.Ref, includeTracks bool) (fusion.Link, []fusion.Track, error) {
	plugin, found := b.sources[ref.Source]
	if !found || !ref.Valid() || ref.Device != "" {
		return fusion.Link{}, nil, music.ErrUnsupported
	}
	if err := ctx.Err(); err != nil {
		return fusion.Link{}, nil, err
	}
	page, err := plugin.source.Playlist(ref.ID)
	if err != nil {
		return fusion.Link{}, nil, err
	}
	if page == nil {
		return fusion.Link{}, nil, fusion.ErrMissing
	}
	link := fusion.Link{Ref: ref, Title: strings.TrimSpace(page.Name), Artwork: fusion.PublicArtwork(page.ImageURL), Count: max(page.TrackCount, len(page.Tracks))}
	if link.Title == "" || link.Artwork == "" {
		lists, err := b.platformLists(ctx, ref.Source)
		if err != nil && link.Title == "" {
			return fusion.Link{}, nil, err
		}
		for _, choice := range lists {
			if choice.Ref == ref {
				link.Title = choice.Title
				if link.Artwork == "" {
					link.Artwork = choice.Artwork
				}
				link.Count = max(link.Count, choice.Count)
				break
			}
		}
		if link.Title == "" {
			return fusion.Link{}, nil, fusion.ErrMissing
		}
	}
	if link.Artwork == "" {
		for _, track := range page.Tracks {
			if image := fusion.PublicArtwork(track.Album.ImageURL); image != "" {
				link.Artwork = image
				break
			}
		}
	}
	if !includeTracks {
		return link, nil, nil
	}
	var tracks []fusion.Track
	for offset, pages := 0, 0; ; pages++ {
		if pages >= 200 {
			return link, nil, fusion.ErrTooLarge
		}
		if len(page.Tracks) > 2500-len(tracks) {
			return link, nil, fusion.ErrTooLarge
		}
		for _, track := range page.Tracks {
			item := portableTrack(ref.Source, "", track)
			if page.TrackLayout == music.TrackLayoutVideos {
				item.Kind = "video"
			}
			tracks = append(tracks, item)
		}
		if !page.More {
			break
		}
		pager, ok := plugin.source.(music.PlaylistPager)
		if !ok {
			return link, nil, music.ErrUnsupported
		}
		next := page.NextOffset
		if next == 0 && len(page.Tracks) != 0 {
			next = offset + len(page.Tracks)
		}
		if next <= offset {
			return link, nil, errors.New("platform playlist pagination did not advance")
		}
		if err := ctx.Err(); err != nil {
			return link, nil, err
		}
		offset = next
		page, err = pager.PlaylistPage(ref.ID, offset)
		if err != nil {
			return link, nil, err
		}
		if page == nil {
			return link, nil, fusion.ErrMissing
		}
	}
	return link, tracks, nil
}

func (b fusionBackend) run(ctx context.Context, req fusion.Request) (fusion.Result, error) {
	var result fusion.Result
	switch req.Operation {
	case "items":
		if len(req.Lists) != 1 {
			return result, fusion.ErrInvalid
		}
		ref := req.Lists[0]
		if ref.Source != "local" {
			_, entries, err := b.platformPlaylist(ctx, ref, true)
			result.Tracks = entries
			return result, err
		}
		if b.local == nil {
			return result, music.ErrUnsupported
		}
		playlist, err := b.local.Playlist(ref.ID)
		if err != nil {
			return result, err
		}
		device := ""
		if b.service != nil {
			device = b.service.FusionDevice()
		}
		for _, tr := range playlist.Tracks {
			result.Tracks = append(result.Tracks, portableTrack("local", device, tr))
		}
		return result, nil
	case "choices":
		var err error
		result.Choices, err = b.platformLists(ctx, req.Source)
		return result, err
	case "local":
		if b.local != nil {
			lists, err := b.local.Playlists()
			if err != nil {
				return result, err
			}
			for _, list := range lists {
				result.Local = append(result.Local, fusion.Link{Ref: fusion.Ref{Source: "local", ID: list.ID}, Title: list.Name, Count: list.TrackCount})
			}
		}
		return result, nil
	}
	if b.service == nil {
		return result, errors.New("connect to Shanhai Service to sync playlists")
	}
	if req.Operation == "share" {
		return b.shareLocal(ctx, req)
	}
	if req.Operation == "list" {
		doc, pending, _, err := b.service.FusionCached(ctx, nil)
		if err == nil {
			result.Library, result.Pending = &doc, pending
		}
		return result, err
	}
	if len(req.Lists) > 100 || len(req.Tracks) > 500 || (req.Operation == "merge" && len(req.Lists) < 2) ||
		(req.Operation == "append" && len(req.Tracks) == 0 && len(req.Lists) == 0 || req.Operation == "remove" && len(req.Tracks) == 0) {
		return result, fusion.ErrInvalid
	}
	var links []fusion.Link
	var tracks []fusion.Track
	nowDevice := b.service.FusionDevice()
	seenLists := map[fusion.Ref]bool{}
	if req.Operation == "link" || req.Operation == "merge" || req.Operation == "unlink" || req.Operation == "append" && len(req.Lists) > 0 {
		for _, ref := range req.Lists {
			if !ref.Valid() || ref.Source == "local" || seenLists[ref] {
				return result, fusion.ErrInvalid
			}
			seenLists[ref] = true
			if req.Operation == "unlink" {
				continue
			}
			link, items, err := b.platformPlaylist(ctx, ref, req.Operation == "merge" || req.Operation == "append")
			if err != nil {
				return result, err
			}
			links, tracks = append(links, link), append(tracks, items...)
		}
	}
	if req.Operation == "create" || req.Operation == "append" || req.Operation == "remove" {
		for _, track := range req.Tracks {
			if req.Operation != "remove" {
				track.Media = nil
				if track.Source == "local" {
					if b.local == nil || nowDevice == "" || (track.Device != "" && track.Device != nowDevice) {
						return result, fusion.ErrInvalid
					}
					actual, found := b.local.TrackByID(track.ID)
					if !found {
						return result, errors.New("local track is no longer available")
					}
					track = portableTrack("local", nowDevice, actual)
				} else {
					if _, found := b.sources[track.Source]; !found {
						return result, music.ErrUnsupported
					}
					track.Artwork = fusion.PublicArtwork(track.Artwork)
					if track.Title == "" {
						track.Title = track.ID
					}
				}
			}
			if !track.Ref.Valid() {
				return result, fusion.ErrInvalid
			}
			tracks = append(tracks, track)
		}
	}
	id, _, err := fusion.Edit(req, links, tracks)
	if err != nil {
		return result, err
	}
	req.Playlist = id
	req.Tracks = nil
	mutation := fusion.Mutation{Request: req, Links: links, Tracks: tracks}
	doc, pending, added, err := b.service.FusionCached(ctx, &mutation)
	if err != nil {
		return fusion.Result{}, err
	}
	if req.Operation == "append" || req.Operation == "create" || req.Operation == "merge" {
		result.Added, result.Skipped = added, len(tracks)-added
	}
	result.Library, result.Playlist, result.Pending = &doc, id, pending
	return result, nil
}

func (b fusionBackend) shareLocal(ctx context.Context, req fusion.Request) (fusion.Result, error) {
	var result fusion.Result
	owner := b.service.FusionDevice()
	if len(req.Tracks) != 1 || b.local == nil || owner == "" {
		return result, fusion.ErrInvalid
	}
	ref := fusion.Ref{Source: "local", Device: owner, ID: req.Tracks[0].ID}
	doc, err := b.service.FusionLibrary(ctx, nil)
	if err != nil {
		return result, err
	}
	found := false
	for _, list := range doc.Playlists {
		for _, track := range list.Tracks {
			if track.Ref != ref {
				continue
			}
			if track.Media != nil {
				return fusion.Result{Library: &doc}, nil
			}
			found = true
		}
	}
	if !found {
		return result, fusion.ErrMissing
	}
	stream, err := b.local.Stream(ref.ID, "")
	if err != nil {
		return result, err
	}
	path, ok := music.PathOf(stream.URL)
	if !ok {
		return result, fusion.ErrInvalid
	}
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	if extension == "" {
		return result, fusion.ErrInvalid
	}
	file, err := os.Open(path)
	if err != nil {
		return result, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return result, music.ErrUnavailable
	}
	upload, err := b.service.UploadDeviceBackup(ctx, file, "desktop", 0)
	if err != nil {
		return result, err
	}
	media := fusion.Media{Index: upload.Index, Platform: upload.Platform, Created: upload.Created,
		Bytes: upload.Bytes, SHA256: upload.SHA256, Extension: extension}
	if !media.Valid() {
		b.removeUnpublishedMedia(upload)
		return result, fusion.ErrInvalid
	}
	published, err := b.service.FusionLibrary(ctx, func(doc *fusion.Library) error {
		found := false
		for i := range doc.Playlists {
			for j := range doc.Playlists[i].Tracks {
				track := &doc.Playlists[i].Tracks[j]
				if track.Ref != ref {
					continue
				}
				found = true
				if track.Media == nil {
					track.Media = &media
				}
			}
		}
		if !found {
			return fusion.ErrMissing
		}
		return nil
	})
	if errors.Is(err, fusion.ErrMissing) || errors.Is(err, fusion.ErrInvalid) || errors.Is(err, fusion.ErrTooLarge) {
		b.removeUnpublishedMedia(upload)
	}
	if err != nil {
		return result, err
	}
	for _, list := range published.Playlists {
		for _, track := range list.Tracks {
			if track.Media != nil && track.Media.Index == media.Index {
				return fusion.Result{Library: &published, Added: 1}, nil
			}
		}
	}
	b.removeUnpublishedMedia(upload) // a concurrent upload won the same track
	return fusion.Result{Library: &published}, nil
}

func (b fusionBackend) removeUnpublishedMedia(ref edge.DeviceBackupReference) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = b.service.DeleteDeviceBackup(ctx, ref)
}

func (a *app) fusionMCP(ctx context.Context, req fusion.Request) (fusion.Result, error) {
	backends := make(chan fusionBackend, 1)
	a.post(func() { backends <- a.fusionBackend() })
	var backend fusionBackend
	select {
	case backend = <-backends:
	case <-ctx.Done():
		return fusion.Result{}, ctx.Err()
	}
	result, err := backend.run(ctx, req)
	if err == nil && result.Library != nil {
		a.post(func() {
			if a.edge.service == backend.service {
				a.fusion.doc, a.fusion.pending = result.Library, result.Pending
			}
		})
	}
	return result, err
}

func (a *app) runFusion(req fusion.Request, done func(fusion.Result)) {
	state := &a.fusion
	if state.busy {
		return
	}
	b := a.fusionBackend()
	state.busy, state.message = true, ""
	state.job++
	job := state.job
	parent := a.edge.context
	if parent == nil {
		parent = context.Background()
	}
	timeout := 55 * time.Second
	if req.Operation == "share" {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	go func() {
		defer cancel()
		result, err := b.run(ctx, req)
		a.post(func() {
			if a.fusion.job != job || a.edge.service != b.service {
				return
			}
			state.busy = false
			if err != nil {
				state.message = fusionError(err)
				if req.Operation != "list" {
					a.toast = state.message
				}
				return
			}
			if result.Library != nil {
				state.doc, state.pending = result.Library, result.Pending
			}
			if done != nil {
				done(result)
			}
		})
	}()
}

func fusionError(err error) string {
	switch {
	case errors.Is(err, fusion.ErrTooLarge):
		return T("This playlist library exceeds the node storage limit.")
	case errors.Is(err, music.ErrSignIn):
		return T("Sign in to the source and try again.")
	case errors.Is(err, music.ErrUnsupported):
		return T("This source is unavailable.")
	default:
		return edgeError(err)
	}
}
