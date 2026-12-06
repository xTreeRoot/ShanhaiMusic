// Package nas adapts the desktop source contracts to a browser, not a new source.
package nas

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mygo-music/internal/i18n"
	"mygo-music/internal/plugin"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const Version = "0.1.16"

// SourceCompatibility follows the reused desktop protocol, not the NAS package version.
const SourceCompatibility = "0.1.30"

//go:embed web/*
var assets embed.FS

type Config struct {
	DataDir        string
	BasePath       string
	Token          string
	DevLogin       bool
	MediaRoots     []string
	VLCLibrary     string
	BrowserBinary  string
	TorrentEnabled bool
}

type Server struct {
	jobContext     context.Context
	jobCancel      context.CancelFunc
	transcodeSlots chan struct{}
	cfg            Config
	mu             sync.Mutex
	users          map[string]*user
	sessions       map[string]time.Time
	closed         bool
	preparedMu     sync.Mutex
	prepared       map[string]preparedAudio
	cencSlots      chan struct{}
	imageSlots     chan struct{}
}

func New(cfg Config) (*Server, error) {
	if len(cfg.Token) < 32 {
		return nil, errors.New("host token must contain at least 32 bytes")
	}
	if !strings.HasPrefix(cfg.BasePath, "/") || !strings.HasSuffix(cfg.BasePath, "/") || path.Clean(cfg.BasePath)+"/" != cfg.BasePath || cfg.BasePath == "/" || strings.ContainsAny(cfg.BasePath, "?#\\") {
		return nil, errors.New("invalid base path")
	}
	var err error
	cfg.DataDir, err = filepath.Abs(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Join(cfg.DataDir, "users"), 0700); err != nil {
		return nil, err
	}
	for i, root := range cfg.MediaRoots {
		root, err = filepath.EvalSymlinks(root)
		if err != nil {
			return nil, err
		}
		root, err = filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			return nil, errors.New("media root is not a directory")
		}
		cfg.MediaRoots[i] = root
	}
	i18n.SetLanguage(i18n.Chinese)
	plugin.SetAppVersion(SourceCompatibility)
	jobContext, jobCancel := context.WithCancel(context.Background())
	return &Server{jobContext: jobContext, jobCancel: jobCancel, transcodeSlots: make(chan struct{}, 2), cencSlots: make(chan struct{}, 2), imageSlots: make(chan struct{}, 1), prepared: map[string]preparedAudio{}, cfg: cfg, users: map[string]*user{}, sessions: map[string]time.Time{}}, nil
}

func (s *Server) Close() {
	s.jobCancel()
	s.preparedMu.Lock()
	s.prepared = map[string]preparedAudio{}
	s.preparedMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	for _, u := range s.users {
		u.promptMu.Lock()
		for _, attempt := range u.prompts {
			if attempt.Web != nil {
				attempt.Web.cancel()
			}
			if attempt.cancelSource != nil {
				attempt.cancelSource()
			}
			attempt.Status = "canceled"
		}
		u.promptMu.Unlock()
		u.installMu.Lock()
		for ticket, pending := range u.pending {
			pending.Discard()
			delete(u.pending, ticket)
		}
		u.installMu.Unlock()
		u.transcodeStart.Lock()
		u.transcodeMu.Lock()
		for _, job := range u.transcodes {
			job.close()
		}
		u.transcodeMu.Unlock()
		u.transcodeStart.Unlock()
		u.mu.Lock()
		u.local.StopScanning()
		for _, p := range u.plugins {
			p.Close()
		}
		u.mu.Unlock()
	}
}

func randomID() string {
	var b [32]byte
	_, err := rand.Read(b[:])
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func sameSecret(a, b string) bool {
	aa := sha256.Sum256([]byte(a))
	bb := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(aa[:], bb[:]) == 1
}
func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return errors.New("application/json required")
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("only one JSON value allowed")
	}
	return nil
}
func (s *Server) principal(r *http.Request) string {
	if sameSecret(r.Header.Get("X-NAS-App-Token"), s.cfg.Token) {
		who := r.Header.Get("X-NAS-User")
		if len(who) > 0 && len(who) <= 256 && !strings.ContainsAny(who, "\r\n\x00") {
			return who
		}
	}
	if s.cfg.DevLogin {
		if c, err := r.Cookie("shanhai_dev_session"); err == nil {
			s.mu.Lock()
			until := s.sessions[c.Value]
			s.mu.Unlock()
			if time.Now().Before(until) {
				return "dev-owner"
			}
		}
	}
	return ""
}
func sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	if raw := r.Header.Get("Origin"); raw != "" {
		u, err := url.Parse(raw)
		return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host == r.Host && u.User == nil
	}
	return true
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; media-src 'self' blob:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'self'; form-action 'self'")
	if ip, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		if p := net.ParseIP(ip); p == nil || !p.IsLoopback() {
			problem(w, 403, "loopback gateway required")
			return
		}
	}
	if !strings.HasPrefix(r.URL.Path, s.cfg.BasePath) {
		http.NotFound(w, r)
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, s.cfg.BasePath)
	if rel == "healthz" {
		if r.Method != "GET" && r.Method != "HEAD" {
			problem(w, 405, "method not allowed")
			return
		}
		reply(w, map[string]string{"id": "shanhai", "version": Version, "status": "ok"})
		return
	}
	if rel == "api/dev-session" && s.cfg.DevLogin {
		s.devSession(w, r)
		return
	}
	who := s.principal(r)
	if who == "" {
		if s.cfg.DevLogin && (rel == "" || rel == "login.mjs" || rel == "style.css") && (r.Method == "GET" || r.Method == "HEAD") {
			if rel == "" {
				rel = "login.html"
			}
			s.static(w, r, rel)
			return
		}
		problem(w, 401, "NAS application authorization required")
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		if !sameOrigin(r) || r.Header.Get("X-Shanhai-Request") != "1" {
			problem(w, 403, "same-origin application request required")
			return
		}
	}
	if strings.HasPrefix(rel, "api/") || strings.HasPrefix(rel, "media/") {
		u, err := s.user(who)
		if err != nil {
			problem(w, 500, "user data unavailable; no data was reset")
			return
		}
		if !strings.HasPrefix(rel, "api/backup") {
			u.lifecycle.RLock()
			defer u.lifecycle.RUnlock()
		}
		s.route(w, r, u, rel)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		problem(w, 405, "method not allowed")
		return
	}
	if rel == "" {
		rel = "index.html"
	}
	s.static(w, r, rel)
}

func (s *Server) static(w http.ResponseWriter, r *http.Request, name string) {
	// Embedded vendor modules are nested; ValidPath still rejects traversal and
	// ReadFile limits access to the compiled web tree rather than the filesystem.
	if !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	b, err := assets.ReadFile("web/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch filepath.Ext(name) {
	case ".html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case ".mjs", ".js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".svg":
		w.Header().Set("Content-Type", "image/svg+xml")
	}
	w.Header().Set("Content-Length", fmt.Sprint(len(b)))
	if r.Method != "HEAD" {
		_, _ = w.Write(b)
	}
}

func (s *Server) devSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		problem(w, 405, "method not allowed")
		return
	}
	if !sameOrigin(r) || r.Header.Get("X-Shanhai-Request") != "1" {
		problem(w, 403, "same-origin application request required")
		return
	}
	var input struct {
		Token string `json:"token"`
	}
	if decode(w, r, &input) != nil || !sameSecret(input.Token, s.cfg.Token) {
		time.Sleep(150 * time.Millisecond)
		problem(w, 401, "invalid development token")
		return
	}
	token := randomID()
	s.mu.Lock()
	for key, until := range s.sessions {
		if time.Now().After(until) {
			delete(s.sessions, key)
		}
	}
	if len(s.sessions) >= 32 {
		s.mu.Unlock()
		problem(w, 429, "too many test sessions")
		return
	}
	s.sessions[token] = time.Now().Add(12 * time.Hour)
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "shanhai_dev_session", Value: token, Path: s.cfg.BasePath, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: 43200})
	reply(w, map[string]bool{"ok": true})
}
