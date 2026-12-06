package nas

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mygo-music/internal/music"
	"mygo-music/internal/plugin"
)

const maxMediaBackups = 4

// Alternatives are untrusted plugin output. Keep a small, ordered, immutable
// set of HTTP URLs, never local files, BT capabilities or another user's handle.
func mediaBackups(primary string, values []string) []string {
	seen := map[string]bool{primary: true}
	var out []string
	for i, raw := range values {
		if i >= 32 || len(out) == maxMediaBackups {
			break
		}
		if len(raw) > 16<<10 || seen[raw] {
			continue
		}
		address, err := url.Parse(raw)
		if err != nil || (address.Scheme != "http" && address.Scheme != "https") || address.Hostname() == "" || address.User != nil || address.Fragment != "" {
			continue
		}
		seen[raw] = true
		out = append(out, raw)
	}
	return out
}

// Try alternatives only before publishing any response headers/body. A broken
// stream after that point must be retried by the player, not spliced into bytes
// from another representation. Every attempt retains user/source permissions,
// DNS checks, the explicit proxy and exact browser Range/conditional headers.
func (s *Server) openRemoteMedia(ctx context.Context, incoming *http.Request, u *user, original mediaGrant) (*http.Response, mediaGrant, func(), error) {
	addresses := append([]string{original.address}, mediaBackups(original.address, original.backupURLs)...)
	origin, _ := url.Parse(original.address)
	for _, raw := range addresses {
		if ctx.Err() != nil {
			break
		}
		g := original
		g.address = raw
		if s.authorize(u, g) != nil {
			continue
		}
		target, _ := url.Parse(raw)
		if !strings.EqualFold(target.Host, origin.Host) || target.Scheme != origin.Scheme {
			// A declared backup is not a redirect's license to receive the
			// primary's Cookie, Authorization or arbitrary private headers.
			g.headers = nil
			if p := u.plugins[g.source]; p != nil {
				g.headers = p.HeadersFor(target, plugin.KindAudio)
			}
		}
		attempt, cancel := context.WithCancel(ctx)
		// Stop this timer after headers arrive: long media bodies keep the
		// existing streaming lifetime. Bound DNS/TLS/redirect/header stalls.
		var timer *time.Timer
		if len(addresses) > 1 {
			timer = time.AfterFunc(12*time.Second, cancel)
		}
		transport := s.transport(u, g)
		cleanup := func() {
			if timer != nil {
				timer.Stop()
			}
			cancel()
			transport.CloseIdleConnections()
		}
		req, err := http.NewRequestWithContext(attempt, incoming.Method, raw, nil)
		if err != nil {
			cleanup()
			continue
		}
		req.Header.Set("User-Agent", music.Agent)
		for name, value := range g.headers {
			switch strings.ToLower(name) {
			case "host", "content-length", "connection", "transfer-encoding", "upgrade", "proxy-authorization", "proxy-authenticate", "trailer", "te":
				continue
			}
			req.Header.Set(name, value)
		}
		for _, name := range []string{"Range", "If-Range", "If-Modified-Since", "If-None-Match"} {
			if v := incoming.Header.Get(name); v != "" {
				req.Header.Set(name, v)
			}
		}
		client := music.HeadersStay(&http.Client{Transport: transport}, target.Hostname(), g.headers)
		prior := client.CheckRedirect
		client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
			redirect := g
			redirect.address = next.URL.String()
			if err := s.authorize(u, redirect); err != nil {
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
		if timer != nil {
			timer.Stop()
		}
		if err != nil {
			cleanup()
			continue
		}
		typ := strings.ToLower(strings.TrimSpace(strings.Split(res.Header.Get("Content-Type"), ";")[0]))
		allowed := res.StatusCode == 200 || res.StatusCode == 206 || res.StatusCode == 304 || res.StatusCode == 416
		if !allowed || typ == "text/html" || typ == "application/json" {
			res.Body.Close()
			cleanup()
			continue
		}
		// Manifest-relative paths and credentials follow the actual winning
		// response (including redirects), never the failed primary's base.
		g.address = res.Request.URL.String()
		winningHeaders := map[string]string{}
		for name := range g.headers {
			if value := res.Request.Header.Get(name); value != "" {
				winningHeaders[name] = value
			}
		}
		g.headers = winningHeaders
		return res, g, func() { res.Body.Close(); cleanup() }, nil
	}
	// Do not include signed addresses, tokens, cookies or transport error text.
	return nil, mediaGrant{}, nil, errors.New("upstream media request failed")
}
