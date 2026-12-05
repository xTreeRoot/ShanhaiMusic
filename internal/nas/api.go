package nas

import (
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"mygo-music/internal/discoveryprefs"
	"mygo-music/internal/fusion"
	"mygo-music/internal/music"
	"mygo-music/internal/plugin"
)

var capabilities = []string{"home", "browse", "search", "suggest", "playlists", "playlist", "album", "artist", "liked", "recent", "isLiked", "like", "createPlaylist", "renamePlaylist", "deletePlaylist", "addToPlaylist", "removeFromPlaylist", "movePlaylistTrack", "savePlaylist", "followArtist", "saveAlbum", "savedAlbums", "shows", "show", "subscribeShow", "stations", "stationNext", "comments", "likeComment", "postComment", "lyrics", "stream", "video", "signIn", "signOut", "account", "resourceLibrary", "resourceAction", "remotePlay", "remotePause", "remoteResume", "remoteSeek", "remoteVolume", "remoteState", "remoteDevices", "remoteUse"}

func (s *Server) route(w http.ResponseWriter, r *http.Request, u *user, rel string) {
	switch {
	case rel == "api/resource-file" && r.Method == "POST":
		s.prepareResourceFile(w, r, u)
		return
	case strings.HasPrefix(rel, "media/"):
		if r.Method != "GET" && r.Method != "HEAD" {
			problem(w, 405, "method not allowed")
			return
		}
		s.media(w, r, u, strings.TrimPrefix(rel, "media/"))
		return
	case rel == "api/bootstrap" && r.Method == "GET":
		u.nodeMu.Lock()
		defer u.nodeMu.Unlock()
		u.mu.RLock()
		defer u.mu.RUnlock()
		sources := []any{}
		state := u.snapshot()
		add := func(src music.Source) {
			info := src.Info()
			originalName := info.Name
			if name, ok := u.preferences.Names[info.ID]; ok && name.Value != "" {
				info.Name = name.Value
			}
			can := []string{}
			for _, name := range capabilities {
				if src.Can(name) || name == "home" && hasDiscoveryHome(src) {
					can = append(can, name)
				}
			}
			item := map[string]any{"info": info, "can": can, "enabled": !state.Disabled[info.ID], "originalName": originalName, "context": state.SourceContexts[info.ID]}
			if p, ok := src.(*plugin.Plugin); ok {
				item["discovery"] = map[string]any{"legacyHome": len(src.Info().Discovery) == 0 && src.Can("home"), "sections": discoveryDefinitions(src), "selection": presentDiscovery(u.discoverySelection(src)), "defaults": presentDiscovery(discoveryprefs.Empty().Resolve(info.ID, discoveryDeclarations(src)))}
				item["permissions"] = p.Permissions()
				item["origin"] = p.Origin()
				item["processGranted"] = p.Granted()
				item["permissionsSHA256"] = permissionsHash(p.Permissions())
				scopes, err := installedHeaderScopes(p)
				if err == nil {
					item["requestHeaderScopes"] = scopes
				}
			}
			sources = append(sources, item)
		}
		add(u.local)
		for _, id := range u.pluginOrder() {
			add(u.plugins[id])
		}
		reply(w, map[string]any{"id": "shanhai", "version": Version, "sources": sources, "state": s.present(u, state, "local"), "scanning": u.local.Scanning(), "localCount": u.local.TrackCount(), "localDevice": u.localDevice(), "devLogin": s.cfg.DevLogin, "limits": map[string]any{"nativeWebSignIn": s.cfg.BrowserBinary != "", "torrentEnginePackaged": s.cfg.TorrentEnabled, "nativeVLC": s.cfg.VLCLibrary != ""}})
		return
	case rel == "api/subtitles":
		s.subtitles(w, r, u)
		return
	case strings.HasPrefix(rel, "api/backup"):
		s.backupAPI(w, r, u, rel)
		return
	case rel == "api/node":
		s.nodeAPI(w, r, u)
		return
	case rel == "api/network":
		s.networkAPI(w, r, u)
		return
	case rel == "api/state" && r.Method == "GET":
		u.mu.RLock()
		defer u.mu.RUnlock()
		reply(w, s.present(u, u.snapshot(), "local"))
		return
	case rel == "api/state" && r.Method == "POST":
		s.editState(w, r, u)
		return
	case rel == "api/source" && r.Method == "POST":
		s.callSource(w, r, u)
		return
	case rel == "api/play" && r.Method == "POST":
		s.prepare(w, r, u)
		return
	case rel == "api/upload" && r.Method == "POST":
		s.upload(w, r, u)
		return
	case rel == "api/folders" && r.Method == "GET":
		roots := []map[string]string{}
		for i, p := range s.cfg.MediaRoots {
			roots = append(roots, map[string]string{"id": strconv.Itoa(i), "name": filepath.Base(p)})
		}
		reply(w, map[string]any{"roots": roots, "scanning": u.local.Scanning(), "count": u.local.TrackCount()})
		return
	case rel == "api/folders" && r.Method == "POST":
		s.folder(w, r, u)
		return
	case strings.HasPrefix(rel, "api/plugins"):
		s.pluginsAPI(w, r, u, rel)
		return
	case rel == "api/signin-cookie" || rel == "api/signin-page":
		s.webSignInAPI(w, r, u, rel)
		return
	case strings.HasPrefix(rel, "api/signin"):
		s.signInAPI(w, r, u, rel)
		return
	default:
		problem(w, 404, "route or method not found")
	}
}

type stateEdit struct {
	Operation    string             `json:"operation"`
	Settings     map[string]string  `json:"settings,omitempty"`
	Queue        []music.Track      `json:"queue,omitempty"`
	Order        []int              `json:"order,omitempty"`
	Continuation *queueContinuation `json:"continuation,omitempty"`
	Write        *sessionWrite      `json:"write,omitempty"`
	Index        int                `json:"index,omitempty"`
	Position     float64            `json:"position,omitempty"`
	Track        music.Track        `json:"track,omitempty"`
	On           bool               `json:"on,omitempty"`
	Fusion       fusion.Request     `json:"fusion,omitempty"`
}

func (s *Server) editState(w http.ResponseWriter, r *http.Request, u *user) {
	u.nodeMu.Lock()
	defer u.nodeMu.Unlock()
	u.mu.RLock()
	defer u.mu.RUnlock()
	var req stateEdit
	if err := decode(w, r, &req); err != nil {
		problem(w, 400, "invalid state request")
		return
	}
	req.Track = s.restoreTrack(u, req.Track)
	for i := range req.Queue {
		req.Queue[i] = s.restoreTrack(u, req.Queue[i])
	}
	if req.Operation == "session" && req.Continuation != nil {
		page := req.Continuation
		if !page.valid() {
			problem(w, 400, "invalid queue continuation")
			return
		}
		src, err := s.validateSource(u, page.Source)
		if err != nil || !src.Can(page.Method) || !u.catalogMatches(page.Source, page.Context) {
			catalogConflict(w)
			return
		}
	}
	var resolvedLinks []fusion.Link
	if req.Operation == "fusion" {
		links, entries, err := u.resolveFusionLists(r.Context(), req.Fusion)
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
		resolvedLinks = links
		if req.Fusion.Operation == "merge" {
			req.Fusion.Tracks = entries
		}
		if req.Fusion.Operation == "share" {
			doc, err := u.shareFusionMedia(r.Context(), req.Fusion.Tracks)
			if err == nil {
				err = u.change(func(st *State) error { st.Fusion = doc; return nil })
			}
			if err != nil {
				problem(w, 400, err.Error())
				return
			}
			reply(w, s.present(u, u.snapshot(), "local"))
			return
		}
		if req.Fusion.Operation == "create" || req.Fusion.Operation == "append" || req.Fusion.Operation == "merge" {
			tracks, err := u.resolveFusionTracks(req.Fusion.Tracks)
			if err != nil {
				problem(w, 400, err.Error())
				return
			}
			req.Fusion.Tracks = tracks
		}
		if u.node != nil && u.node.Sync.Authorized() {
			id, _, err := fusion.Edit(req.Fusion, resolvedLinks, req.Fusion.Tracks)
			if err == nil {
				req.Fusion.Playlist = id
				var doc fusion.Library
				doc, _, _, err = u.node.Sync.FusionCached(r.Context(), &fusion.Mutation{Request: req.Fusion, Links: resolvedLinks, Tracks: req.Fusion.Tracks})
				if err == nil {
					err = u.change(func(state *State) error { state.Fusion = doc; return nil })
				}
			}
			if err != nil {
				problem(w, 400, err.Error())
				return
			}
			reply(w, s.present(u, u.snapshot(), "local"))
			return
		}
	}
	err := u.change(func(state *State) error {
		switch req.Operation {
		case "settings":
			if len(req.Settings) > 64 {
				return errors.New("too many settings")
			}
			for k, v := range req.Settings {
				if len(k) > 128 || len(v) > 4096 {
					return errors.New("setting too long")
				}
				state.Settings[k] = v
			}
		case "session":
			if len(req.Queue) > 2000 || req.Index < -1 || req.Index >= len(req.Queue) || math.IsNaN(req.Position) || math.IsInf(req.Position, 0) || req.Position < 0 {
				return errors.New("invalid session")
			}
			if req.Order != nil && !validQueueOrder(req.Order, len(req.Queue)) {
				return errors.New("invalid play order")
			}
			stale, err := acceptSessionWrite(state, req.Write, false)
			if err != nil {
				return err
			}
			if stale {
				return nil
			}
			if req.Continuation != nil && !catalogMatches(state, req.Continuation.Source, req.Continuation.Context) {
				return errCatalogChanged
			}
			for key, value := range req.Settings {
				if key == "shuffle" && (value == "true" || value == "false") || key == "repeat" && (value == "off" || value == "all" || value == "one") {
					state.Settings[key] = value
				} else {
					return errors.New("invalid session setting")
				}
			}
			state.Queue = req.Queue
			state.Order = req.Order
			state.Continuation = req.Continuation
			state.Index = req.Index
			state.Position = req.Position
		case "sessionProgress":
			if len(req.Queue) != 0 || len(req.Order) != 0 || len(req.Settings) != 0 || req.Continuation != nil {
				return errors.New("progress cannot replace playback session")
			}
			stale, err := acceptSessionWrite(state, req.Write, true)
			if err != nil {
				return err
			}
			if stale {
				return nil
			}
			if req.Index < 0 || req.Index >= len(state.Queue) || req.Index != state.Index || !sameSessionTrack(state.Queue[req.Index], req.Track) || math.IsNaN(req.Position) || math.IsInf(req.Position, 0) || req.Position < 0 {
				return errSessionChanged
			}
			state.Position = req.Position
		case "favorite":
			if req.Track.ID == "" || req.Track.Source == "" {
				return errors.New("missing track identity")
			}
			state.Favorites = slices.DeleteFunc(state.Favorites, func(t music.Track) bool { return t.ID == req.Track.ID && t.Source == req.Track.Source })
			if req.On {
				if len(state.Favorites) >= 2000 {
					return errors.New("favorite limit reached")
				}
				state.Favorites = append(state.Favorites, req.Track)
			}
		case "clearHistory":
			state.History = []music.Track{}
		case "fusion":
			_, edit, err := fusion.Edit(req.Fusion, resolvedLinks, req.Fusion.Tracks)
			if err != nil {
				return err
			}
			return edit(&state.Fusion)
		default:
			return errors.New("unknown state operation")
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errSessionChanged) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(409)
			reply(w, map[string]string{"code": "playback_session_changed", "error": err.Error()})
			return
		}
		if errors.Is(err, errCatalogChanged) {
			catalogConflict(w)
			return
		}
		problem(w, 400, err.Error())
		return
	}
	reply(w, s.present(u, u.snapshot(), "local"))
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request, u *user) {
	r.Body = http.MaxBytesReader(w, r.Body, 128<<20)
	reader, err := r.MultipartReader()
	if err != nil {
		problem(w, 400, "multipart file required")
		return
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" {
		problem(w, 400, "one media file required")
		return
	}
	name := filepath.Base(strings.ReplaceAll(part.FileName(), "\\", "/"))
	ext := strings.ToLower(filepath.Ext(name))
	if !slices.Contains([]string{".mp3", ".flac", ".ogg", ".wav", ".m4a", ".aac"}, ext) {
		problem(w, 400, "supported audio formats: mp3 flac ogg wav m4a aac")
		return
	}
	stage, err := os.CreateTemp(filepath.Join(u.dir, "staging"), ".upload-")
	if err != nil {
		problem(w, 500, "cannot create upload")
		return
	}
	defer os.Remove(stage.Name())
	_ = stage.Chmod(0600)
	_, err = io.Copy(stage, part)
	closeErr := stage.Close()
	if err != nil || closeErr != nil {
		problem(w, 413, "upload failed or exceeds 128 MiB")
		return
	}
	if _, err = reader.NextPart(); err != io.EOF {
		problem(w, 400, "exactly one file per request")
		return
	}
	if len(name) > 180 {
		name = name[len(name)-180:]
	}
	destination := filepath.Join(u.dir, "uploads", randomID()[:12]+"-"+name)
	if err = os.Rename(stage.Name(), destination); err != nil {
		problem(w, 500, "cannot publish upload")
		return
	}
	u.local.Rescan()
	reply(w, map[string]bool{"ok": true, "scanning": true})
}

func withinRoot(root, name string) (string, error) {
	actual, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "", err
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(base, actual)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("path outside authorized root")
	}
	return actual, nil
}
func (s *Server) folder(w http.ResponseWriter, r *http.Request, u *user) {
	var req struct {
		Root   int    `json:"root"`
		Path   string `json:"path"`
		Remove bool   `json:"remove"`
		Rescan bool   `json:"rescan"`
	}
	if decode(w, r, &req) != nil {
		problem(w, 400, "invalid folder request")
		return
	}
	if req.Rescan {
		u.local.Rescan()
		reply(w, map[string]bool{"ok": true})
		return
	}
	if req.Root < 0 || req.Root >= len(s.cfg.MediaRoots) || filepath.IsAbs(req.Path) {
		problem(w, 403, "folder root not authorized")
		return
	}
	root := s.cfg.MediaRoots[req.Root]
	resolved, err := withinRoot(root, filepath.Join(root, req.Path))
	if err != nil {
		problem(w, 403, "folder outside authorized root")
		return
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		problem(w, 400, "folder is not a directory")
		return
	}
	if req.Remove {
		u.local.RemoveFolder(resolved)
	} else {
		u.local.AddFolders(resolved)
	}
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) sourceError(w http.ResponseWriter, err error) {
	code := 400
	switch {
	case errors.Is(err, music.ErrSignIn):
		code = 409
	case errors.Is(err, music.ErrUnsupported):
		code = 422
	case errors.Is(err, os.ErrNotExist):
		code = 404
	}
	problem(w, code, err.Error())
}

func (s *Server) validateSource(u *user, id string) (music.Source, error) {
	src := u.source(id)
	if src == nil {
		return nil, fmt.Errorf("source unavailable: %s", id)
	}
	return src, nil
}

// Prune expired grants without ever logging upstream media URLs or headers.
func (u *user) pruneGrants() {
	for id, grant := range u.grants {
		if time.Now().After(grant.expires) {
			delete(u.grants, id)
		}
	}
}
