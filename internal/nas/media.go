package nas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"mygo-music/internal/music"
	"mygo-music/internal/plugin"
)

type mediaGrant struct {
	address         string
	headers         map[string]string
	source          string
	kind            string
	expires         time.Time
	transcode       string
	dashTemplate    string
	resourceContext string
	downloadName    string
	resourceSize    int64
}

func (s *Server) grant(u *user, g mediaGrant) (string, error) {
	// BT is a local capability, not an origin for platform authorization.
	if p := u.plugins[g.source]; p != nil && p.OwnsTorrentStream(g.address) {
		g.headers = nil
	}
	// Reuse desktop declaration expansion for protected images/video as well as audio.
	if p := u.plugins[g.source]; p != nil && g.kind != "resource-file" && !p.OwnsTorrentStream(g.address) {
		address, _ := url.Parse(g.address)
		kind := plugin.KindAudio
		if g.kind == "image" {
			kind = plugin.KindImage
		}
		original := g.headers
		g.headers = map[string]string{}
		for k, v := range original {
			g.headers[k] = v
		}
		for name, value := range p.HeadersFor(address, kind) {
			found := false
			for key := range g.headers {
				if strings.EqualFold(key, name) {
					found = true
					break
				}
			}
			if !found {
				g.headers[name] = value
			}
		}
	}
	u.grantsMu.Lock()
	defer u.grantsMu.Unlock()
	u.pruneGrants()
	for id, prior := range u.grants {
		if g.kind != "image" && prior.address == g.address && prior.source == g.source && prior.kind == g.kind && prior.transcode == g.transcode && prior.dashTemplate == g.dashTemplate && prior.resourceContext == g.resourceContext && prior.downloadName == g.downloadName && prior.resourceSize == g.resourceSize && maps.Equal(prior.headers, g.headers) {
			prior.expires = time.Now().Add(6 * time.Hour)
			u.grants[id] = prior
			return "./media/" + id, nil
		}
	}
	if len(u.grants) >= 2048 {
		return "", errors.New("media capacity reached")
	}
	id := randomID()
	g.expires = time.Now().Add(6 * time.Hour)
	u.grants[id] = g
	// Relative to the launch document, including a host's opaque grant prefix.
	return "./media/" + id, nil
}
func (s *Server) prepare(w http.ResponseWriter, r *http.Request, u *user) {
	var req struct {
		Source  string `json:"source"`
		ID      string `json:"id"`
		Quality string `json:"quality"`
		Engine  string `json:"engine"`
		Device  string `json:"device"`
		Video   bool   `json:"video"`
	}
	if decode(w, r, &req) != nil {
		problem(w, 400, "invalid playback request")
		return
	}
	u.nodeMu.Lock()
	defer u.nodeMu.Unlock()
	u.mu.RLock()
	defer u.mu.RUnlock()
	src, err := s.validateSource(u, req.Source)
	if err != nil {
		problem(w, 404, "source unavailable")
		return
	}
	g := mediaGrant{source: req.Source, kind: "audio"}
	kind, selectedQuality := "", ""
	width, height := 0, 0
	if req.Source == "local" && req.Device != "" && req.Device != u.localDevice() && req.Device != u.deviceID && req.Device != "nas" {
		if req.Video {
			problem(w, 422, "shared local video is not supported by the audio library")
			return
		}
		g, err = u.sharedFusionMedia(r.Context(), req.Device, req.ID)
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
	} else if req.Video {
		v, ok := src.(music.VideoSource)
		if !ok || !src.Can("video") {
			problem(w, 422, "source has no video capability")
			return
		}
		out, err := v.Video(req.ID, req.Quality)
		if err != nil {
			s.sourceError(w, err)
			return
		}
		g.address, g.headers, g.kind = out.URL, out.Headers, "video"
		kind, selectedQuality, width, height = out.Type, out.Quality, out.Width, out.Height
	} else {
		var out *music.Stream
		var err error
		if contextual, ok := src.(music.ContextStreamer); ok {
			ctx := context.WithValue(r.Context(), preparedEpochKey{}, u.preparedEpoch.Load())
			out, err = contextual.StreamContext(ctx, req.ID, req.Quality)
		} else {
			out, err = src.Stream(req.ID, req.Quality)
		}
		if err != nil {
			s.sourceError(w, err)
			return
		}
		g.address, g.headers = out.URL, out.Headers
		kind, selectedQuality = out.Type, out.Quality
	}
	if err := s.authorize(u, g); err != nil {
		problem(w, 403, err.Error())
		return
	}
	if kind == "" {
		if address, e := url.Parse(g.address); e == nil {
			switch strings.ToLower(filepath.Ext(address.Path)) {
			case ".m3u8":
				kind = "hls"
			case ".mpd":
				kind = "dash"
			}
		}
	}
	if req.Engine != "" && req.Engine != "native" && req.Engine != "vlc" {
		problem(w, 400, "unknown playback engine")
		return
	}
	if req.Engine == "vlc" {
		// The relay acquires the read lock independently; do not wait for VLC while
		// holding it in front of a queued writer.
		u.mu.RUnlock()
		g, err = s.startTranscode(u, g)
		u.mu.RLock()
		if err != nil {
			problem(w, 422, err.Error())
			return
		}
		kind = "hls"
	}
	href, err := s.grant(u, g)
	if err != nil {
		problem(w, 429, err.Error())
		return
	}
	response := map[string]string{"url": href, "type": kind, "kind": g.kind, "quality": selectedQuality}
	if width > 0 {
		response["width"] = strconv.Itoa(width)
	}
	if height > 0 {
		response["height"] = strconv.Itoa(height)
	}
	reply(w, response)
}

func networkAllows(p plugin.Permissions, host string) bool {
	host = strings.ToLower(host)
	for _, rule := range p.Network {
		rule = strings.ToLower(rule)
		if rule == "*" || rule == host || strings.HasPrefix(rule, "*.") && strings.HasSuffix(host, rule[1:]) {
			return true
		}
	}
	return false
}
func safeIP(ip net.IP) bool {
	return ip != nil && !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsUnspecified() && !ip.IsMulticast() && ip.IsGlobalUnicast()
}
func (s *Server) authorize(u *user, g mediaGrant) error {
	address, err := url.Parse(g.address)
	if err != nil || address.User != nil {
		return errors.New("invalid media address")
	}
	if address.Scheme == preparedAudioScheme {
		if _, ok := s.preparedBytes(u, g); ok {
			return nil
		}
		return errors.New("prepared audio expired; resolve playback again")
	}
	if address.Scheme == "file" {
		if g.transcode != "" {
			if u.transcodeFile(g) {
				return nil
			}
			return errors.New("VLC conversion expired")
		}
		if address.Host != "" || address.RawQuery != "" || address.Fragment != "" {
			return errors.New("invalid local media address")
		}
		roots := []string{filepath.Join(u.dir, "uploads"), filepath.Join(u.dir, "local", "covers"), filepath.Join(u.dir, "local", "restored"), filepath.Join(u.dir, "local", "shared")}
		if root := u.transcodeRoot(g); root != "" {
			roots = append(roots, root)
		}
		if g.source == "local" {
			roots = append(roots, s.cfg.MediaRoots...)
		} else {
			roots = append(roots, filepath.Join(u.dir, "plugins", g.source))
			if p := u.plugins[g.source]; p != nil && p.Permissions().Torrent {
				roots = append(roots, filepath.Join(u.dir, "plugin-data", g.source, "torrent", "downloads"))
			}
		}
		for _, root := range roots {
			if actual, err := withinRoot(root, address.Path); err == nil {
				info, err := os.Stat(actual)
				if err == nil && info.Mode().IsRegular() {
					return nil
				}
			}
		}
		return errors.New("file is outside the user's authorized media roots")
	}
	if (address.Scheme != "http" && address.Scheme != "https") || address.Hostname() == "" {
		return errors.New("unsupported media protocol")
	}
	p := u.plugins[g.source]
	if p != nil && s.cfg.TorrentEnabled && p.OwnsTorrentStream(g.address) {
		return nil
	}
	if p == nil || !networkAllows(p.Permissions(), address.Hostname()) {
		return errors.New("media host is outside the plugin's declared network permission")
	}
	if ip := net.ParseIP(address.Hostname()); ip != nil && !safeIP(ip) {
		return errors.New("private network media is not enabled in NAS v1")
	}
	return nil
}

func (s *Server) transport(u *user, g mediaGrant) *http.Transport {
	if p := u.plugins[g.source]; p != nil && s.cfg.TorrentEnabled && p.OwnsTorrentStream(g.address) {
		parsed, _ := url.Parse(g.address)
		return &http.Transport{Proxy: nil, ResponseHeaderTimeout: 30 * time.Second, DialContext: func(ctx context.Context, networkName, address string) (net.Conn, error) {
			if address != parsed.Host || !p.OwnsTorrentStream(g.address) {
				return nil, errors.New("BT stream capability expired")
			}
			return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, networkName, address)
		}}
	}
	return &http.Transport{Proxy: u.proxy, ResponseHeaderTimeout: 20 * time.Second, DisableCompression: true, TLSHandshakeTimeout: 10 * time.Second, DialContext: func(ctx context.Context, networkName, address string) (net.Conn, error) {
		if u.networkEndpoint(address) {
			return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, networkName, address)
		}
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, errors.New("media host lookup failed")
		}
		if len(ips) == 0 {
			return nil, errors.New("media host has no addresses")
		}
		for _, ip := range ips {
			if !safeIP(ip.IP) {
				return nil, errors.New("private network media is not enabled in NAS v1")
			}
		}
		var last error
		for _, ip := range ips {
			conn, err := (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, networkName, net.JoinHostPort(ip.IP.String(), port))
			if err == nil {
				return conn, nil
			}
			last = err
		}
		return nil, last
	}}
}

func (s *Server) media(w http.ResponseWriter, r *http.Request, u *user, id string) {
	capability, suffix, _ := strings.Cut(id, "/")
	u.grantsMu.Lock()
	grant, ok := u.grants[capability]
	u.grantsMu.Unlock()
	if !ok || time.Now().After(grant.expires) {
		problem(w, 404, "media grant expired; resolve playback again")
		return
	}
	if grant.dashTemplate != "" {
		if suffix != "segment" {
			problem(w, 404, "invalid template resource")
			return
		}
		expanded, err := expandDASH(grant, r.URL.Query())
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
		grant = expanded
	} else if suffix != "" && grant.kind != "resource-file" {
		problem(w, 404, "unknown media suffix")
		return
	}
	u.mu.RLock()
	defer u.mu.RUnlock()
	if u.source(grant.source) == nil {
		problem(w, 403, "source is disabled or removed")
		return
	}
	if grant.kind == "resource-file" {
		s.serveResourceFile(w, r, u, grant, suffix)
		return
	}
	if s.authorize(u, grant) != nil {
		problem(w, 403, "media permission denied")
		return
	}
	address, _ := url.Parse(grant.address)
	if address.Scheme == preparedAudioScheme {
		data, ok := s.preparedBytes(u, grant)
		if !ok {
			problem(w, 404, "prepared audio expired; resolve playback again")
			return
		}
		w.Header().Set("Content-Type", "audio/mp4")
		w.Header().Set("Cache-Control", "private, no-store")
		http.ServeContent(w, r, "authorized.m4a", time.Time{}, bytes.NewReader(data))
		return
	}
	if address.Scheme == "file" {
		f, err := s.openMedia(u, grant)
		if err != nil {
			problem(w, 404, "media file not found")
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			problem(w, 404, "media file not found")
			return
		}
		typ := mime.TypeByExtension(filepath.Ext(address.Path))
		if typ == "" {
			typ = "application/octet-stream"
		}
		if strings.EqualFold(filepath.Ext(address.Path), ".mpd") {
			if info.Size() > 4<<20 {
				problem(w, 413, "DASH manifest exceeds limit")
				return
			}
			body, err := io.ReadAll(io.LimitReader(f, 4<<20))
			if err != nil {
				problem(w, 502, "cannot read DASH manifest")
				return
			}
			manifest, err := s.dashManifest(u, grant, address, body)
			if err != nil {
				problem(w, 403, "DASH contains an unauthorized or unsupported resource")
				return
			}
			w.Header().Set("Content-Type", "application/dash+xml")
			if r.Method != "HEAD" {
				_, _ = io.WriteString(w, manifest)
			}
			return
		}
		if strings.EqualFold(filepath.Ext(address.Path), ".m3u8") {
			if info.Size() > 4<<20 {
				problem(w, 413, "HLS manifest exceeds limit")
				return
			}
			body, err := io.ReadAll(io.LimitReader(f, 4<<20))
			if err != nil {
				problem(w, 502, "cannot read HLS manifest")
				return
			}
			manifest, err := s.playlist(u, grant, address, string(body))
			if err != nil {
				problem(w, 403, "HLS manifest contains an unauthorized resource")
				return
			}
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			if r.Method != "HEAD" {
				_, _ = io.WriteString(w, manifest)
			}
			return
		}
		w.Header().Set("Content-Type", typ)
		http.ServeContent(w, r, info.Name(), info.ModTime(), f)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Hour)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, r.Method, grant.address, nil)
	if err != nil {
		problem(w, 502, "invalid upstream media")
		return
	}
	req.Header.Set("User-Agent", music.Agent)
	for name, value := range grant.headers {
		switch strings.ToLower(name) {
		case "host", "content-length", "connection", "transfer-encoding", "upgrade", "proxy-authorization", "proxy-authenticate", "trailer", "te":
			continue
		}
		req.Header.Set(name, value)
	}
	for _, name := range []string{"Range", "If-Range", "If-Modified-Since", "If-None-Match"} {
		if v := r.Header.Get(name); v != "" {
			req.Header.Set(name, v)
		}
	}
	transport := s.transport(u, grant)
	defer transport.CloseIdleConnections()
	client := music.HeadersStay(&http.Client{Transport: transport}, address.Hostname(), grant.headers)
	prior := client.CheckRedirect
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		g := grant
		g.address = next.URL.String()
		if err := s.authorize(u, g); err != nil {
			return err
		}
		if len(via) >= 8 {
			return errors.New("too many media redirects")
		}
		if prior != nil {
			return prior(next, via)
		}
		return nil
	}
	res, err := client.Do(req)
	if err != nil {
		problem(w, 502, "upstream media request failed")
		return
	}
	defer res.Body.Close()
	typ := strings.ToLower(strings.Split(res.Header.Get("Content-Type"), ";")[0])
	if typ == "text/html" || typ == "application/json" {
		problem(w, 502, "upstream did not return media")
		return
	}
	if res.StatusCode != 200 && res.StatusCode != 206 && res.StatusCode != 304 && res.StatusCode != 416 {
		problem(w, 502, "upstream media unavailable")
		return
	}
	for _, name := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
		if v := res.Header.Get(name); v != "" {
			w.Header().Set(name, v)
		}
	}
	if typ == "application/dash+xml" || strings.EqualFold(filepath.Ext(res.Request.URL.Path), ".mpd") {
		if r.Method == "HEAD" {
			w.WriteHeader(res.StatusCode)
			return
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
		if err != nil || len(body) > 4<<20 {
			problem(w, 502, "invalid DASH manifest")
			return
		}
		manifest, err := s.dashManifest(u, grant, res.Request.URL, body)
		if err != nil {
			problem(w, 502, "DASH permission or template validation failed")
			return
		}
		for _, header := range []string{"Content-Length", "Content-Range", "ETag"} {
			w.Header().Del(header)
		}
		w.Header().Set("Content-Type", "application/dash+xml")
		w.WriteHeader(res.StatusCode)
		_, _ = io.WriteString(w, manifest)
		return
	}
	if typ == "application/vnd.apple.mpegurl" || typ == "application/x-mpegurl" || strings.EqualFold(filepath.Ext(address.Path), ".m3u8") {
		if r.Method == "HEAD" {
			w.WriteHeader(res.StatusCode)
			return
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20+1))
		if err != nil || len(body) > 2<<20 {
			problem(w, 502, "invalid HLS playlist")
			return
		}
		rewritten, err := s.playlist(u, grant, res.Request.URL, string(body))
		if err != nil {
			problem(w, 502, "HLS permission denied")
			return
		}
		w.Header().Del("Content-Length")
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.WriteHeader(res.StatusCode)
		_, _ = io.WriteString(w, rewritten)
		return
	}
	w.WriteHeader(res.StatusCode)
	if r.Method != "HEAD" {
		_, _ = io.Copy(w, res.Body)
	}
}

var hlsURI = regexp.MustCompile(`URI="([^"]+)"`)

func (s *Server) playlist(u *user, parent mediaGrant, base *url.URL, body string) (string, error) {
	var rewriteErr error
	rewrite := func(raw string) string {
		relative, err := url.Parse(raw)
		if err != nil {
			rewriteErr = err
			return ""
		}
		g := parent
		child := base.ResolveReference(relative)
		g.address = child.String()
		original, _ := url.Parse(parent.address)
		// A playlist may delegate segments to a different declared CDN. The
		// original stream's credentials must not follow it to an unrelated host.
		to, from := strings.ToLower(child.Hostname()), strings.ToLower(original.Hostname())
		if to != from && !strings.HasSuffix(to, "."+from) {
			g.headers = nil
		}
		if err = s.authorize(u, g); err != nil {
			rewriteErr = err
			return ""
		}
		href, err := s.grant(u, g)
		if err != nil {
			rewriteErr = err
			return ""
		}
		return strings.TrimPrefix(href, "./media/")
	}
	// VLC 3 livehttp may retain configured target duration when a codec
	// only emitted a longer first GOP. Native HLS rejects that invalid playlist.
	if parent.transcode != "" {
		var longest float64
		for _, line := range strings.Split(body, "\n") {
			if value, ok := strings.CutPrefix(strings.TrimSpace(line), "#EXTINF:"); ok {
				seconds, _ := strconv.ParseFloat(strings.Split(value, ",")[0], 64)
				longest = math.Max(longest, seconds)
			}
		}
		if longest > 0 {
			lines := strings.Split(body, "\n")
			for i, line := range lines {
				if strings.HasPrefix(line, "#EXT-X-TARGETDURATION:") {
					lines[i] = "#EXT-X-TARGETDURATION:" + strconv.Itoa(int(math.Ceil(longest)))
				}
			}
			body = strings.Join(lines, "\n")
		}
	}
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			lines[i] = hlsURI.ReplaceAllStringFunc(line, func(v string) string { return `URI="` + rewrite(hlsURI.FindStringSubmatch(v)[1]) + `"` })
		} else {
			lines[i] = rewrite(line)
		}
	}
	return strings.Join(lines, "\n"), rewriteErr
}

// present replaces artwork addresses with user-scoped opaque grants, never tokens.
func (s *Server) present(u *user, value any, source string) any {
	b, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var out any
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	// Resource metadata needs readiness, not host filesystem paths or raw file URLs.
	switch value.(type) {
	case *music.ResourceState:
		hideResourceLocations(out)
	case *music.ResourceLibrary:
		if library, ok := out.(map[string]any); ok {
			if entries, ok := library["downloads"].([]any); ok {
				for _, entry := range entries {
					if item, ok := entry.(map[string]any); ok {
						hideResourceLocations(item["state"])
					}
				}
			}
		}
	}
	var walk func(any, string)
	walk = func(v any, src string) {
		switch x := v.(type) {
		case []any:
			for _, child := range x {
				walk(child, src)
			}
		case map[string]any:
			if actual, ok := x["source"].(string); ok && actual != "" {
				src = actual
			}
			for k, child := range x {
				if k == "imageUrl" || k == "avatarUrl" || k == "artwork" {
					if raw, ok := child.(string); ok && raw != "" {
						g := mediaGrant{address: raw, source: src, kind: "image"}
						if err := s.authorize(u, g); err == nil {
							href, err := s.grant(u, g)
							if err == nil {
								x[k] = href
							} else {
								x[k] = ""
							}
						} else {
							x[k] = ""
						}
					}
				} else {
					walk(child, src)
				}
			}
		}
	}
	walk(out, source)
	return out
}
func (s *Server) restoreTrack(u *user, t music.Track) music.Track {
	restore := func(raw string) string {
		if id, ok := strings.CutPrefix(raw, "./media/"); ok {
			u.grantsMu.Lock()
			g, exists := u.grants[id]
			u.grantsMu.Unlock()
			if exists && g.kind == "image" {
				return g.address
			}
			return ""
		}
		return raw
	}
	t.Album.ImageURL = restore(t.Album.ImageURL)
	for i := range t.Artists {
		t.Artists[i].ImageURL = restore(t.Artists[i].ImageURL)
	}
	return t
}

// openMedia keeps a directory capability across open: a symlink swap cannot
// escape a user's granted root between authorization and reading bytes.
func (s *Server) openMedia(u *user, g mediaGrant) (*os.File, error) {
	parsed, err := url.Parse(g.address)
	if err != nil || parsed.Scheme != "file" {
		return nil, errors.New("invalid local media")
	}
	roots := []string{filepath.Join(u.dir, "uploads"), filepath.Join(u.dir, "local", "covers"), filepath.Join(u.dir, "local", "restored"), filepath.Join(u.dir, "local", "shared")}
	if root := u.transcodeRoot(g); root != "" {
		roots = append(roots, root)
	}
	if g.source == "local" {
		roots = append(roots, s.cfg.MediaRoots...)
	} else {
		roots = append(roots, filepath.Join(u.dir, "plugins", g.source))
		if p := u.plugins[g.source]; p != nil && p.Permissions().Torrent {
			roots = append(roots, filepath.Join(u.dir, "plugin-data", g.source, "torrent", "downloads"))
		}
	}
	for _, root := range roots {
		relative, err := filepath.Rel(root, parsed.Path)
		if err != nil || !filepath.IsLocal(relative) {
			continue
		}
		capability, err := os.OpenRoot(root)
		if err != nil {
			continue
		}
		file, err := capability.Open(relative)
		_ = capability.Close()
		if err != nil {
			continue
		}
		info, err := file.Stat()
		if err == nil && info.Mode().IsRegular() {
			return file, nil
		}
		_ = file.Close()
	}
	return nil, errors.New("media file outside authorized roots")
}

// The source retains its private paths; only the presentation copy is redacted.
func hideResourceLocations(value any) {
	state, ok := value.(map[string]any)
	if !ok {
		return
	}
	delete(state, "savePath")
	files, _ := state["files"].([]any)
	for _, value := range files {
		if file, ok := value.(map[string]any); ok {
			path, _ := file["path"].(string)
			address, _ := file["url"].(string)
			file["available"] = path != "" || address != ""
			delete(file, "path")
			delete(file, "url")
		}
	}
}
