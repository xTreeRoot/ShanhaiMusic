package nas

import (
	"context"
	"errors"
	"mygo-music/internal/network"
	"mygo-music/internal/plugin"
	"net/http"
	"strings"
	"sync"
	"time"
)

type webChallenge struct {
	ID        string   `json:"id"`
	URL       string   `json:"url"`
	CookiesOf string   `json:"cookiesOf"`
	Until     []string `json:"until"`
	Browser   bool     `json:"browser"`
	answer    chan string
	done      chan struct{}
	once      sync.Once
	browser   *loginBrowser
}

func (c *webChallenge) cancel() {
	c.once.Do(func() { close(c.done) })
	if c.browser != nil {
		c.browser.Close()
	}
}
func (s *Server) bindWebSignIn(u *user, p *plugin.Plugin) {
	p.OnWebSignIn(func(o plugin.WebSignIn) (string, error) { return s.awaitWebSignIn(u, p.Info().ID, o) }, plugin.WebSignInOptions{HTML: s.cfg.BrowserBinary != ""})
}
func validWebCookie(value string, required []string) bool {
	if value == "" || len(value) > 64<<10 || strings.ContainsAny(value, "\r\n\x00") {
		return false
	}
	r := &http.Request{Header: http.Header{"Cookie": []string{value}}}
	have := map[string]bool{}
	for _, c := range r.Cookies() {
		if c.Value != "" {
			have[c.Name] = true
		}
	}
	for _, name := range required {
		if !have[name] {
			return false
		}
	}
	return len(have) > 0
}
func (s *Server) awaitWebSignIn(u *user, source string, o plugin.WebSignIn) (string, error) {
	c := &webChallenge{ID: randomID(), URL: o.URL, CookiesOf: o.CookiesOf, Until: append([]string(nil), o.Until...), answer: make(chan string, 1), done: make(chan struct{})}
	if s.cfg.BrowserBinary != "" {
		var policy *network.ExplicitProxy
		if cfg := u.network.Load(); cfg != nil && cfg.Enabled {
			policy = cfg.policy
		}
		b, err := startLoginBrowser(s.cfg.BrowserBinary, u.dir, o, policy)
		if err != nil {
			return "", err
		}
		c.browser = b
		c.Browser = true
	}
	u.promptMu.Lock()
	active := u.prompts[source]
	if active == nil || active.Status != "pending" {
		u.promptMu.Unlock()
		c.cancel()
		return "", errors.New("web sign-in attempt no longer active")
	}
	if active.Web != nil {
		active.Web.cancel()
	}
	active.Web = c
	u.promptMu.Unlock()
	defer c.cancel()
	timer := time.NewTimer(5 * time.Minute)
	defer timer.Stop()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case cookie := <-c.answer:
			return cookie, nil
		case <-c.done:
			return "", errors.New("web sign-in canceled")
		case <-timer.C:
			return "", errors.New("web sign-in expired")
		case <-tick.C:
			if c.browser != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				cookie, err := c.browser.Cookies(ctx, o.CookiesOf)
				cancel()
				if err == nil && validWebCookie(cookie, o.Until) {
					return cookie, nil
				}
			}
		}
	}
}
func (s *Server) webSignInAPI(w http.ResponseWriter, r *http.Request, u *user, route string) {
	source, id, challenge := r.URL.Query().Get("source"), r.URL.Query().Get("id"), r.URL.Query().Get("challenge")
	var input struct {
		Source, ID, Challenge, Cookie, Action, Text, Key string
		X, Y                                             float64
	}
	if r.Method == "POST" {
		if decode(w, r, &input) != nil {
			problem(w, 400, "invalid web sign-in request")
			return
		}
		source, id, challenge = input.Source, input.ID, input.Challenge
	}
	u.promptMu.Lock()
	active := u.prompts[source]
	var c *webChallenge
	if active != nil && active.ID == id && active.Status == "pending" && active.Web != nil && active.Web.ID == challenge {
		c = active.Web
	}
	u.promptMu.Unlock()
	if c == nil {
		problem(w, 409, "web sign-in challenge expired or replaced")
		return
	}
	if route == "api/signin-cookie" && r.Method == "POST" {
		if !validWebCookie(input.Cookie, c.Until) {
			problem(w, 400, "Cookie is malformed or missing required names")
			return
		}
		select {
		case c.answer <- input.Cookie:
			reply(w, map[string]bool{"ok": true})
		case <-c.done:
			problem(w, 409, "web sign-in already canceled")
		default:
			problem(w, 409, "Cookie already submitted")
		}
		return
	}
	if route != "api/signin-page" || c.browser == nil {
		problem(w, 422, "isolated browser runtime is not configured; Cookie import remains available")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if r.Method == "GET" {
		data, err := c.browser.Screenshot(ctx)
		if err != nil {
			problem(w, 502, "cannot capture login page")
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
		return
	}
	if r.Method == "POST" {
		if err := c.browser.Input(ctx, input.Action, input.Text, input.Key, input.X, input.Y); err != nil {
			problem(w, 400, "invalid or unavailable login-page input")
			return
		}
		reply(w, map[string]bool{"ok": true})
		return
	}
	problem(w, 405, "method not allowed")
}
