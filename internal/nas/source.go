package nas

import (
	"errors"
	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
	"net/http"
	"time"
)

type sourceCall struct {
	Source   string                       `json:"source"`
	Method   string                       `json:"method"`
	Context  string                       `json:"context,omitempty"`
	ID       string                       `json:"id,omitempty"`
	Query    string                       `json:"query,omitempty"`
	Kind     music.SearchKind             `json:"kind,omitempty"`
	Offset   int                          `json:"offset,omitempty"`
	Page     string                       `json:"page,omitempty"`
	Name     string                       `json:"name,omitempty"`
	Target   string                       `json:"target,omitempty"`
	Text     string                       `json:"text,omitempty"`
	On       bool                         `json:"on,omitempty"`
	IDs      []string                     `json:"ids,omitempty"`
	From     int                          `json:"from,omitempty"`
	To       int                          `json:"to,omitempty"`
	Key      string                       `json:"key,omitempty"`
	Value    string                       `json:"value,omitempty"`
	Position int64                        `json:"position,omitempty"`
	Percent  int                          `json:"percent,omitempty"`
	Track    music.Track                  `json:"track,omitempty"`
	Resource music.ResourceLibraryRequest `json:"resource,omitempty"`
	Action   string                       `json:"action,omitempty"`
}

func (s *Server) callSource(w http.ResponseWriter, r *http.Request, u *user) {
	var req sourceCall
	if decode(w, r, &req) != nil || req.Offset < 0 || req.Offset > 10000000 || len(req.IDs) > 2000 {
		problem(w, 400, "invalid source request")
		return
	}
	if req.Context != "" {
		switch req.Method {
		case "search", "liked", "playlists", "sidebarPlaylistMove", "playlist", "album", "saveAlbum", "savePlaylist", "renamePlaylist", "deletePlaylist", "artist", "show", "browse", "stationNext", "isLiked", "like", "likeEpisode":
			if req.Method == "stationNext" && (req.ID == "" || len(req.ID) > 4096) {
				problem(w, 400, "invalid station identity")
				return
			}
			if req.Method == "browse" && len(req.Page) > 4096 {
				problem(w, 400, "catalog page token too long")
				return
			}
		default:
			problem(w, 400, "source context is only valid for catalog and like operations")
			return
		}
	}
	u.mu.RLock()
	defer u.mu.RUnlock()
	src, err := s.validateSource(u, req.Source)
	if err != nil {
		if req.Context != "" {
			catalogConflict(w)
			return
		}
		problem(w, 404, err.Error())
		return
	}
	if req.Context != "" && !u.catalogMatches(req.Source, req.Context) {
		catalogConflict(w)
		return
	}
	if req.Method == "signOut" || req.Method == "setSetting" {
		if err := u.rotateCatalog(req.Source); err != nil {
			s.sourceError(w, err)
			return
		}
	}
	var out any
	// Stream URLs and credentials deliberately have no generic RPC route.
	switch req.Method {
	case "home":
		out, err = loadDiscovery(r.Context(), src, u.discoverySelection(src))
	case "browse":
		out, err = src.Browse(req.Page)
	case "search":
		out, err = src.Search(req.Query, req.Kind, req.Offset)
	case "suggest":
		out, err = src.Suggest(req.Query)
	case "playlists":
		out, err = u.sidebarPlaylists(src)
	case "sidebarPlaylistMove":
		err = u.moveSidebar(src, req.Context, req.ID, req.Target)
	case "playlist":
		if pager, ok := src.(music.PlaylistPager); ok {
			out, err = pager.PlaylistPage(req.ID, req.Offset)
		} else if req.Offset == 0 {
			out, err = src.Playlist(req.ID)
		} else {
			err = music.ErrUnsupported
		}
	case "album":
		out, err = src.Album(req.ID)
	case "artist":
		if pager, ok := src.(music.ArtistPager); ok {
			out, err = pager.ArtistPage(req.ID, req.Offset)
		} else if req.Offset == 0 {
			out, err = src.Artist(req.ID)
		} else {
			err = music.ErrUnsupported
		}
	case "liked":
		out, err = src.Liked(req.Offset)
	case "recent":
		out, err = src.Recent()
	case "isLiked":
		out, err = src.IsLiked(req.IDs)
	case "like":
		err = src.Like(req.ID, req.On)
	case "likeEpisode":
		err = src.LikeEpisode(req.ID, req.On)
	case "createPlaylist":
		out, err = src.CreatePlaylist(req.Name)
	case "renamePlaylist":
		err = src.RenamePlaylist(req.ID, req.Name)
	case "deletePlaylist":
		err = src.DeletePlaylist(req.ID)
	case "addToPlaylist":
		err = src.AddToPlaylist(req.ID, req.IDs)
	case "removeFromPlaylist":
		err = src.RemoveFromPlaylist(req.ID, req.IDs)
	case "movePlaylistTrack":
		if req.From < 0 || req.To < 0 {
			err = errors.New("invalid playlist index")
		} else {
			err = src.MovePlaylistTrack(req.ID, req.From, req.To)
		}
	case "savePlaylist":
		err = src.SavePlaylist(req.ID, req.On)
	case "followArtist":
		err = src.FollowArtist(req.ID, req.On)
	case "saveAlbum":
		err = src.SaveAlbum(req.ID, req.On)
	case "savedAlbums":
		out, err = src.SavedAlbums(req.Offset)
	case "shows":
		out, err = src.Shows()
	case "show":
		out, err = src.Show(req.ID, req.Offset)
	case "subscribeShow":
		err = src.SubscribeShow(req.ID, req.On)
	case "stations":
		out, err = src.Stations()
	case "stationNext":
		out, err = src.StationNext(req.ID)
	case "comments":
		out, err = src.Comments(req.ID, req.Offset)
	case "likeComment":
		err = src.LikeComment(req.ID, req.Key, req.On)
	case "postComment":
		out, err = src.PostComment(req.ID, req.Text)
	case "lyrics":
		var raw *music.Lyrics
		raw, err = src.Lyrics(req.ID)
		if err == nil && raw != nil {
			normalized := &music.Lyrics{LRC: raw.LRC, Translation: raw.Translation}
			for _, line := range lyrics.FromSource(raw) {
				normalized.Lines = append(normalized.Lines, music.LyricLine{Start: int64(line.At / time.Millisecond), End: int64(line.End / time.Millisecond), Text: line.Text, Translation: line.Translation})
			}
			out = normalized
		}
	case "account":
		out, err = src.Account()
	case "signOut":
		err = src.SignOut()
		if err == nil {
			s.forgetPrepared(u, req.Source)
		}
	case "setting":
		out = src.Setting(req.Key)
	case "setSetting":
		err = src.SetSetting(req.Key, req.Value)
	case "played":
		req.Track.Source = req.Source
		req.Track = s.restoreTrack(u, req.Track)
		if recorder, ok := src.(music.Recorder); ok {
			recorder.Played(req.Track)
		}
		err = u.record(req.Track)
	case "resourceLibrary":
		if resource, ok := src.(music.ResourceLibrarySource); ok {
			out, err = resource.ResourceLibrary(req.Resource)
		} else {
			err = music.ErrUnsupported
		}
	case "resourceAction":
		if resource, ok := src.(music.ResourceSource); ok {
			out, err = resource.ResourceAction(req.ID, req.Action)
		} else {
			err = music.ErrUnsupported
		}
	case "remotePlay":
		err = src.RemotePlay(req.IDs, req.From, req.Position)
	case "remotePause":
		err = src.RemotePause()
	case "remoteResume":
		err = src.RemoteResume()
	case "remoteSeek":
		err = src.RemoteSeek(req.Position)
	case "remoteVolume":
		if req.Percent < 0 || req.Percent > 100 {
			err = errors.New("invalid volume")
		} else {
			err = src.RemoteVolume(req.Percent)
		}
	case "remoteState":
		out, err = src.RemoteState()
	case "remoteDevices":
		out, err = src.RemoteDevices()
	case "remoteUse":
		err = src.RemoteUse(req.ID)
	default:
		err = music.ErrUnsupported
	}
	if req.Context != "" && !u.catalogMatches(req.Source, req.Context) {
		catalogConflict(w)
		return
	}
	if err != nil {
		s.sourceError(w, err)
		return
	}
	if out == nil {
		out = map[string]bool{"ok": true}
	}
	reply(w, s.present(u, out, req.Source))
}
