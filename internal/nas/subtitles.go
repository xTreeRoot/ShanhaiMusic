package nas

import (
	"mygo-music/internal/lyrics"
	"net/http"
	"strconv"
)

func (s *Server) subtitles(w http.ResponseWriter, r *http.Request, u *user) {
	if r.Method != "GET" {
		problem(w, 405, "method not allowed")
		return
	}
	duration, err := strconv.ParseInt(r.URL.Query().Get("duration"), 10, 64)
	if r.URL.Query().Get("duration") != "" && (err != nil || duration < 0 || duration > 7*24*3600000) {
		problem(w, 400, "invalid subtitle duration")
		return
	}
	u.mu.RLock()
	defer u.mu.RUnlock()
	source, err := s.validateSource(u, r.URL.Query().Get("source"))
	if err != nil {
		problem(w, 404, "source unavailable")
		return
	}
	raw, err := source.Lyrics(r.URL.Query().Get("id"))
	if err != nil {
		s.sourceError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(lyrics.WebVTT(raw, duration)))
}
