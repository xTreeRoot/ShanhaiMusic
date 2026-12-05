package nas

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"mygo-music/internal/music"
	"mygo-music/internal/plugin"
)

type mediaGrant struct {
	address string
	headers map[string]string
	source  string
	kind    string
	expires time.Time
}

func (s *Server) grant(u *user, g mediaGrant) (string, error) {
	// Reuse desktop declaration expansion for protected images/video as well as audio.
	if p := u.plugins[g.source]; p != nil {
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
		Video   bool   `json:"video"`
	}
	if decode(w, r, &req) != nil {
		problem(w, 400, "invalid playback request")
		return
	}
	u.mu.RLock()
	defer u.mu.RUnlock()
	src, err := s.validateSource(u, req.Source)
	if err != nil {
		problem(w, 404, "source unavailable")
		return
	}
	g := mediaGrant{source: req.Source, kind: "audio"}
	kind := ""
	if req.Video {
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
	} else {
		out, err := src.Stream(req.ID, req.Quality)
		if err != nil {
			s.sourceError(w, err)
			return
		}
		g.address, g.headers = out.URL, out.Headers
		kind = out.Type
	}
	if err := s.authorize(u, g); err != nil {
		problem(w, 403, err.Error())
		return
	}
	href, err := s.grant(u, g)
	if err != nil {
		problem(w, 429, err.Error())
		return
	}
	reply(w, map[string]string{"url": href, "type": kind, "kind": g.kind})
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
	if address.Scheme == "file" {
		if address.Host != "" || address.RawQuery != "" || address.Fragment != "" {
			return errors.New("invalid local media address")
		}
		roots := []string{filepath.Join(u.dir, "uploads"), filepath.Join(u.dir, "local", "covers")}
		if g.source == "local" {
			roots = append(roots, s.cfg.MediaRoots...)
		} else {
			roots = append(roots, filepath.Join(u.dir, "plugins", g.source))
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
	if p == nil || !networkAllows(p.Permissions(), address.Hostname()) {
		return errors.New("media host is outside the plugin's declared network permission")
	}
	if ip := net.ParseIP(address.Hostname()); ip != nil && !safeIP(ip) {
		return errors.New("private network media is not enabled in NAS v1")
	}
	return nil
}

func (s *Server) transport(u *user, g mediaGrant) *http.Transport {
	return &http.Transport{Proxy: nil, ResponseHeaderTimeout: 20 * time.Second, DisableCompression: true, TLSHandshakeTimeout: 10 * time.Second, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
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
			conn, err := (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
			if err == nil {
				return conn, nil
			}
			last = err
		}
		return nil, last
	}}
}

func (s *Server) media(w http.ResponseWriter, r *http.Request, u *user, id string) {
	u.grantsMu.Lock()
	grant, ok := u.grants[id]
	u.grantsMu.Unlock()
	if !ok || time.Now().After(grant.expires) {
		problem(w, 404, "media grant expired; resolve playback again")
		return
	}
	u.mu.RLock()
	defer u.mu.RUnlock()
	if u.source(grant.source) == nil {
		problem(w, 403, "source is disabled or removed")
		return
	}
	if s.authorize(u, grant) != nil {
		problem(w, 403, "media permission denied")
		return
	}
	address, _ := url.Parse(grant.address)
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
	roots := []string{filepath.Join(u.dir, "uploads"), filepath.Join(u.dir, "local", "covers")}
	if g.source == "local" {
		roots = append(roots, s.cfg.MediaRoots...)
	} else {
		roots = append(roots, filepath.Join(u.dir, "plugins", g.source))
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
