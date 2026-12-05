package plugin

import (
	"context"
	"errors"
	"log"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/MoeForge/moejs"

	"mygo-music/internal/cenc"
	"mygo-music/internal/music"
)

// The answers of a plugin name their tracks without their source, which is
// the plugin: it can't get that wrong, and needn't know its own ID.

var keywordHighlight = regexp.MustCompile(`(?is)<em\s+class\s*=\s*(?:"keyword"|'keyword'|keyword)\s*>(.*?)</em\s*>`)

func plainTitle(text string) string {
	return keywordHighlight.ReplaceAllString(text, "$1")
}

func (p *Plugin) stamp(tracks []music.Track) {
	for i := range tracks {
		tracks[i].Source = p.manifest.ID
		tracks[i].Name = plainTitle(tracks[i].Name)
		tracks[i].Album.Name = plainTitle(tracks[i].Album.Name)
		for j := range tracks[i].Artists {
			tracks[i].Artists[j].Name = plainTitle(tracks[i].Artists[j].Name)
		}
	}
}

func (p *Plugin) stampBrowse(b *music.Browse) {
	for i := range b.Sections {
		s := &b.Sections[i]
		p.stamp(s.Tracks)
		for k := range s.Playlists {
			p.stamp(s.Playlists[k].Tracks)
		}
	}
}

func (p *Plugin) SignIn() (*music.Account, error) {
	p.resetLikeSnapshot("")
	var a music.Account
	if err := p.callWithin(signInTimeout, "signIn", nil, &a); err != nil {
		return nil, err
	}
	p.resetLikeSnapshot(a.ID)
	return &a, nil
}

// CancelSignIn queues cancellation in the active runtime without blocking the UI.
func (p *Plugin) CancelSignIn() {
	if !p.Can("cancelSignIn") {
		return
	}
	v := p.current()
	if v == nil {
		return
	}
	v.loop.RunOnLoop(func(*moejs.Runtime) {
		v.ask("cancelSignIn", nil, func(answer) {})
	})
}

func (p *Plugin) SignOut() error {
	err := p.call("signOut", nil, nil)
	if err == nil {
		p.resetLikeSnapshot("")
	}
	return err
}

// Account is who is signed in, or nil if nobody is.
func (p *Plugin) Account() (*music.Account, error) {
	p.likesMu.Lock()
	epoch := p.likesEpoch
	p.likesMu.Unlock()
	var a *music.Account
	if err := p.call("account", nil, &a); err != nil {
		return nil, err
	}
	who := ""
	if a != nil {
		who = a.ID
	}
	p.likesMu.Lock()
	if p.likesEpoch == epoch && p.likesWho != who {
		p.likesEpoch++
		p.likesWho, p.likesIDs, p.likesAt = who, nil, time.Time{}
	}
	p.likesMu.Unlock()
	return a, nil
}

func (p *Plugin) Search(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
	var r music.SearchResult
	err := p.call("search", map[string]any{"query": query, "kind": kind, "offset": offset}, &r)
	if err != nil {
		return nil, err
	}
	p.stamp(r.Tracks)
	for i := range r.Albums {
		r.Albums[i].Name = plainTitle(r.Albums[i].Name)
	}
	for i := range r.Artists {
		r.Artists[i].Name = plainTitle(r.Artists[i].Name)
	}
	for i := range r.Shows {
		r.Shows[i].Name = plainTitle(r.Shows[i].Name)
	}
	for i := range r.Playlists {
		r.Playlists[i].Name = plainTitle(r.Playlists[i].Name)
		p.stamp(r.Playlists[i].Tracks)
	}
	return &r, nil
}

func (p *Plugin) Suggest(query string) ([]string, error) {
	var out []string
	if err := p.call("suggest", map[string]string{"query": query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (p *Plugin) Home() (*music.Browse, error) {
	var b music.Browse
	if err := p.call("home", nil, &b); err != nil {
		return nil, err
	}
	p.stampBrowse(&b)
	return &b, nil
}

func (p *Plugin) Browse(page string) (*music.Browse, error) {
	var b music.Browse
	if err := p.call("browse", map[string]string{"page": page}, &b); err != nil {
		return nil, err
	}
	p.stampBrowse(&b)
	return &b, nil
}

func (p *Plugin) Playlists() ([]music.Playlist, error) {
	var ps []music.Playlist
	if err := p.call("playlists", nil, &ps); err != nil {
		return nil, err
	}
	for i := range ps {
		p.stamp(ps[i].Tracks)
	}
	return ps, nil
}

func (p *Plugin) Playlist(id string) (*music.Playlist, error) {
	return p.PlaylistPage(id, 0)
}

func (p *Plugin) PlaylistPage(id string, offset int) (*music.Playlist, error) {
	var pl music.Playlist
	if err := p.call("playlist", map[string]any{"id": id, "offset": offset}, &pl); err != nil {
		return nil, err
	}
	pl.Name = plainTitle(pl.Name)
	p.stamp(pl.Tracks)
	return &pl, nil
}

func (p *Plugin) Album(id string) (*music.AlbumPage, error) {
	var a music.AlbumPage
	if err := p.call("album", map[string]string{"id": id}, &a); err != nil {
		return nil, err
	}
	p.stamp(a.Tracks)
	return &a, nil
}

func (p *Plugin) Artist(id string) (*music.ArtistPage, error) {
	return p.ArtistPage(id, 0)
}

func (p *Plugin) ArtistPage(id string, offset int) (*music.ArtistPage, error) {
	var a music.ArtistPage
	if err := p.call("artist", map[string]any{"id": id, "offset": offset}, &a); err != nil {
		return nil, err
	}
	p.stamp(a.Tracks)
	return &a, nil
}

func (p *Plugin) Liked(offset int) (*music.Page, error) {
	var page music.Page
	if err := p.call("liked", map[string]int{"offset": offset}, &page); err != nil {
		return nil, err
	}
	p.stamp(page.Tracks)
	return &page, nil
}

func (p *Plugin) Recent() ([]music.Track, error) {
	var tracks []music.Track
	if err := p.call("recent", nil, &tracks); err != nil {
		return nil, err
	}
	p.stamp(tracks)
	return tracks, nil
}

func (p *Plugin) IsLiked(ids []string) (map[string]bool, error) {
	var liked map[string]bool
	if p.exports["isLiked"] {
		if err := p.call("isLiked", map[string][]string{"ids": ids}, &liked); err == nil {
			complete := true
			for _, id := range ids {
				if _, ok := liked[id]; !ok {
					complete = false
					break
				}
			}
			if complete {
				return liked, nil
			}
		} else if !p.exports["liked"] {
			return nil, err
		}
	}
	return p.likesFromList(ids)
}

func (p *Plugin) Like(id string, on bool) error {
	err := p.call("like", map[string]any{"id": id, "on": on}, nil)
	if err == nil {
		p.likesMu.Lock()
		p.likesEpoch++
		p.likesAt = time.Time{}
		p.likesIDs = nil
		p.likesMu.Unlock()
	}
	return err
}

func (p *Plugin) LikeEpisode(id string, on bool) error {
	return p.call("likeEpisode", map[string]any{"id": id, "on": on}, nil)
}

func (p *Plugin) CreatePlaylist(name string) (*music.Playlist, error) {
	var pl music.Playlist
	if err := p.call("createPlaylist", map[string]string{"name": name}, &pl); err != nil {
		return nil, err
	}
	return &pl, nil
}

func (p *Plugin) RenamePlaylist(id, name string) error {
	return p.call("renamePlaylist", map[string]string{"id": id, "name": name}, nil)
}

func (p *Plugin) DeletePlaylist(id string) error {
	return p.call("deletePlaylist", map[string]string{"id": id}, nil)
}

func (p *Plugin) AddToPlaylist(id string, trackIDs []string) error {
	err := p.call("addToPlaylist", map[string]any{"id": id, "trackIds": trackIDs}, nil)
	if err == nil {
		p.invalidateLikeSnapshot()
	}
	return err
}

func (p *Plugin) RemoveFromPlaylist(id string, trackIDs []string) error {
	err := p.call("removeFromPlaylist", map[string]any{"id": id, "trackIds": trackIDs}, nil)
	if err == nil {
		p.invalidateLikeSnapshot()
	}
	return err
}

func (p *Plugin) MovePlaylistTrack(id string, from, to int) error {
	return p.call("movePlaylistTrack", map[string]any{"id": id, "from": from, "to": to}, nil)
}

func (p *Plugin) SavePlaylist(id string, on bool) error {
	return p.call("savePlaylist", map[string]any{"id": id, "on": on}, nil)
}

func (p *Plugin) FollowArtist(id string, on bool) error {
	return p.call("followArtist", map[string]any{"id": id, "on": on}, nil)
}

func (p *Plugin) SaveAlbum(id string, on bool) error {
	return p.call("saveAlbum", map[string]any{"id": id, "on": on}, nil)
}

func (p *Plugin) SavedAlbums(offset int) (*music.AlbumList, error) {
	var l music.AlbumList
	if err := p.call("savedAlbums", map[string]int{"offset": offset}, &l); err != nil {
		return nil, err
	}
	return &l, nil
}

func (p *Plugin) Shows() ([]music.Show, error) {
	var out []music.Show
	if err := p.call("shows", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (p *Plugin) Show(id string, offset int) (*music.ShowPage, error) {
	var page music.ShowPage
	if err := p.call("show", map[string]any{"id": id, "offset": offset}, &page); err != nil {
		return nil, err
	}
	p.stamp(page.Episodes)
	return &page, nil
}

func (p *Plugin) SubscribeShow(id string, on bool) error {
	return p.call("subscribeShow", map[string]any{"id": id, "on": on}, nil)
}

func (p *Plugin) Stations() ([]music.Station, error) {
	var out []music.Station
	if err := p.call("stations", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (p *Plugin) StationNext(id string) ([]music.Track, error) {
	var tracks []music.Track
	if err := p.call("stationNext", map[string]string{"id": id}, &tracks); err != nil {
		return nil, err
	}
	p.stamp(tracks)
	return tracks, nil
}

func (p *Plugin) Comments(trackID string, offset int) (*music.CommentPage, error) {
	var page music.CommentPage
	if err := p.call("comments", map[string]any{"trackId": trackID, "offset": offset}, &page); err != nil {
		return nil, err
	}
	return &page, nil
}

func (p *Plugin) LikeComment(trackID, commentID string, on bool) error {
	return p.call("likeComment", map[string]any{"trackId": trackID, "commentId": commentID, "on": on}, nil)
}

func (p *Plugin) PostComment(trackID, text string) (*music.Comment, error) {
	var cm music.Comment
	if err := p.call("postComment", map[string]string{"trackId": trackID, "text": text}, &cm); err != nil {
		return nil, err
	}
	return &cm, nil
}

// Played tells the plugin a track plays, if it has "played": for its recent
// list, or whatever else it wants to know that for.
func (p *Plugin) Played(t music.Track) {
	if err := p.call("played", map[string]any{"id": t.ID}, nil); err != nil && !errors.Is(err, music.ErrUnsupported) {
		log.Printf("plugin %s: played: %v", p.manifest.ID, err)
	}
}

func (p *Plugin) Lyrics(id string) (*music.Lyrics, error) {
	var l music.Lyrics
	if err := p.call("lyrics", map[string]string{"id": id}, &l); err != nil {
		return nil, err
	}
	return &l, nil
}

func (p *Plugin) Stream(id, quality string) (*music.Stream, error) {
	return p.StreamContext(context.Background(), id, quality)
}

func (p *Plugin) StreamContext(ctx context.Context, id, quality string) (*music.Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var s music.Stream
	if err := p.call("stream", map[string]string{"id": id, "quality": quality}, &s); err != nil {
		return nil, err
	}
	if err := p.authorizeResourceStream(s.URL); err != nil {
		return nil, err
	}
	// The plugin's requestHeaders for audio go with it, under what the
	// stream says itself.
	if u, err := url.Parse(s.URL); err == nil {
		if isTorrentStream(u) {
			if s.Encryption != nil {
				return nil, cenc.ErrInvalid
			}
			s.Headers = nil
			return &s, nil
		}
		for k, v := range p.HeadersFor(u, KindAudio) {
			if s.Headers == nil {
				s.Headers = map[string]string{}
			}
			if !hasHeader(s.Headers, k) {
				s.Headers[k] = v
			}
		}
	}
	if s.Encryption != nil {
		p.mu.Lock()
		prepare := p.prepareCENC
		p.mu.Unlock()
		if prepare == nil {
			return nil, music.Fail(music.ErrUnsupported, "this host cannot prepare authorized encrypted audio")
		}
		if s.Encryption.Scheme != "cenc" || s.Type != "m4a" {
			return nil, cenc.ErrInvalid
		}
		if address, err := url.Parse(s.URL); err != nil || address.Scheme != "https" || address.User != nil || address.Host == "" {
			return nil, cenc.ErrInvalid
		}
		if _, err := cenc.Key(s.Encryption.Key); err != nil {
			return nil, err
		}
		return prepare(ctx, &s)
	}
	return &s, nil
}

// Video asks an optional platform strategy for the picture of a track.
func (p *Plugin) Video(id, quality string) (*music.VideoStream, error) {
	var video music.VideoStream
	if err := p.call("video", map[string]string{"id": id, "quality": quality}, &video); err != nil {
		return nil, err
	}
	if err := p.authorizeResourceStream(video.URL); err != nil {
		return nil, err
	}
	if u, err := url.Parse(video.URL); err == nil && isTorrentStream(u) {
		video.Headers = nil
	}
	return &video, nil
}

func (p *Plugin) RemotePlay(ids []string, start int, position int64) error {
	return p.call("remotePlay", map[string]any{"ids": ids, "start": start, "position": position}, nil)
}

func (p *Plugin) RemotePause() error  { return p.call("remotePause", nil, nil) }
func (p *Plugin) RemoteResume() error { return p.call("remoteResume", nil, nil) }

func (p *Plugin) RemoteSeek(position int64) error {
	return p.call("remoteSeek", map[string]int64{"position": position}, nil)
}

func (p *Plugin) RemoteVolume(percent int) error {
	return p.call("remoteVolume", map[string]int{"percent": percent}, nil)
}

// RemoteState is what the plugin is playing, or nil if nothing is.
func (p *Plugin) RemoteState() (*music.RemoteState, error) {
	var s *music.RemoteState
	if err := p.call("remoteState", nil, &s); err != nil {
		return nil, err
	}
	return s, nil
}

func (p *Plugin) RemoteDevices() ([]music.Device, error) {
	var ds []music.Device
	if err := p.call("remoteDevices", nil, &ds); err != nil {
		return nil, err
	}
	return ds, nil
}

func (p *Plugin) RemoteUse(deviceID string) error {
	return p.call("remoteUse", map[string]string{"deviceId": deviceID}, nil)
}

var (
	_ music.Source   = (*Plugin)(nil)
	_ music.Recorder = (*Plugin)(nil)
)

// hasHeader reports whether headers has name, in any case.
func hasHeader(headers map[string]string, name string) bool {
	for k := range headers {
		if strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}
