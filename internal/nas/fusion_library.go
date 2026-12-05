package nas

import (
	"context"
	"errors"
	"strings"

	"mygo-music/internal/fusion"
	"mygo-music/internal/music"
)

// resolveFusionLists follows the desktop's platform-playlist contract. Metadata
// and entries are resolved from the installed source, never accepted from a client.
func (u *user) resolveFusionLists(ctx context.Context, request fusion.Request) ([]fusion.Link, []fusion.Track, error) {
	if request.Operation != "link" && request.Operation != "unlink" && request.Operation != "merge" {
		return nil, nil, nil
	}
	if len(request.Lists) == 0 || len(request.Lists) > 100 {
		return nil, nil, fusion.ErrInvalid
	}
	var links []fusion.Link
	var tracks []fusion.Track
	for _, ref := range request.Lists {
		if !ref.Valid() || request.Operation != "unlink" && ref.Source == "local" && ref.Device != u.localDevice() {
			return nil, nil, fusion.ErrInvalid
		}
		if request.Operation == "unlink" {
			continue
		}
		source := u.source(ref.Source)
		if source == nil || !source.Can("playlist") {
			return nil, nil, music.ErrUnsupported
		}
		page, err := source.Playlist(ref.ID)
		if err != nil {
			return nil, nil, err
		}
		if page == nil {
			return nil, nil, fusion.ErrMissing
		}
		link := fusion.Link{Ref: ref, Title: strings.TrimSpace(page.Name), Artwork: fusion.PublicArtwork(page.ImageURL), Count: max(page.TrackCount, len(page.Tracks))}
		if link.Title == "" {
			return nil, nil, fusion.ErrMissing
		}
		links = append(links, link)
		if request.Operation != "merge" {
			continue
		}
		for offset, pages := 0, 0; ; pages++ {
			if pages >= 200 || len(page.Tracks) > 2500-len(tracks) {
				return nil, nil, fusion.ErrTooLarge
			}
			for _, track := range page.Tracks {
				title := strings.TrimSpace(track.Name)
				if title == "" {
					title = track.ID
				}
				kind := "audio"
				if page.TrackLayout == music.TrackLayoutVideos || track.ResourceType == "video" || strings.HasPrefix(track.ResourceType, "video/") {
					kind = "video"
				}
				tracks = append(tracks, fusion.Track{Ref: fusion.Ref{Source: ref.Source, ID: track.ID, Device: ref.Device}, Title: title, Artist: track.ArtistNames(), Artwork: fusion.PublicArtwork(track.Album.ImageURL), Duration: track.Duration, Kind: kind})
			}
			if !page.More {
				break
			}
			pager, ok := source.(music.PlaylistPager)
			if !ok {
				return nil, nil, music.ErrUnsupported
			}
			next := page.NextOffset
			if next == 0 && len(page.Tracks) > 0 {
				next = offset + len(page.Tracks)
			}
			if next <= offset {
				return nil, nil, errors.New("platform playlist pagination did not advance")
			}
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
			offset = next
			page, err = pager.PlaylistPage(ref.ID, offset)
			if err != nil {
				return nil, nil, err
			}
			if page == nil {
				return nil, nil, fusion.ErrMissing
			}
		}
	}
	return links, tracks, nil
}
