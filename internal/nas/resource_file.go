package nas

import (
	"errors"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"mygo-music/internal/music"
)

// A browser selects a resource identity, never a host path or a remote URL.
// ResourceAction and ResourcePreviewPath remain the desktop plugin authority.
func (s *Server) prepareResourceFile(w http.ResponseWriter, r *http.Request, u *user) {
	var req struct {
		Source string `json:"source"`
		ID     string `json:"id"`
		Index  *int   `json:"index"`
	}
	if decode(w, r, &req) != nil || req.ID == "" || len(req.ID) > 4096 || req.Index == nil || *req.Index < 0 {
		problem(w, 400, "invalid resource file identity")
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
	resource, ok := src.(music.ResourceSource)
	p := u.plugins[req.Source]
	if !ok || !src.Can("resourceAction") || p == nil || !p.Permissions().Torrent {
		problem(w, 422, "source has no local resource file capability")
		return
	}
	context := u.snapshot().SourceContexts[req.Source]
	state, err := resource.ResourceAction(req.ID, "inspect")
	if err != nil || state == nil {
		problem(w, 400, "cannot inspect resource file")
		return
	}
	if !u.catalogMatches(req.Source, context) {
		catalogConflict(w)
		return
	}
	for _, file := range state.Files {
		if file.Index != *req.Index {
			continue
		}
		if file.Path == "" || file.Size > 0 && file.Downloaded < file.Size && state.State != "complete" {
			problem(w, 409, "resource file is not fully downloaded")
			return
		}
		resolved, err := p.ResourcePreviewPath(file.Path)
		if err != nil {
			problem(w, 403, "resource file permission denied")
			return
		}
		name := strings.TrimSpace(filepath.Base(strings.ReplaceAll(file.Name, "\\", "/")))
		name = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, name)
		if name == "" || name == "." || name == "/" {
			name = "download"
		}
		g := mediaGrant{source: req.Source, kind: "resource-file", address: (&url.URL{Scheme: "file", Path: resolved}).String(), resourceContext: context, downloadName: name}
		f, err := u.openResourceFile(g)
		if err != nil {
			problem(w, 403, "resource file permission denied")
			return
		}
		info, err := f.Stat()
		_ = f.Close()
		if err != nil || info.Size() < file.Size {
			problem(w, 409, "resource file is incomplete")
			return
		}
		g.resourceSize = info.Size()
		href, err := s.grant(u, g)
		if err != nil {
			problem(w, 429, "resource file capacity reached")
			return
		}
		preview, limit, _ := resourceFileFormat(resolved)
		if info.Size() > limit {
			preview = ""
		}
		reply(w, map[string]any{"url": href, "name": name, "size": info.Size(), "preview": preview, "previewLimit": limit})
		return
	}
	problem(w, 404, "resource file index not found")
}

func resourceFileFormat(path string) (preview string, limit int64, contentType string) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".md", ".csv", ".log", ".json", ".yaml", ".yml", ".srt", ".vtt":
		return "text", 1 << 20, "text/plain; charset=utf-8"
	case ".epub":
		return "epub", 32 << 20, "application/epub+zip"
	case ".pdf":
		return "pdf", 32 << 20, "application/pdf"
	case ".heic", ".heif":
		if nativeImageAvailable {
			return "heif", imageInputLimit, "image/heif"
		}
		return "", 0, "image/heif"
	case ".png":
		return "image", 16 << 20, "image/png"
	case ".jpg", ".jpeg":
		return "image", 16 << 20, "image/jpeg"
	case ".gif":
		return "image", 16 << 20, "image/gif"
	case ".webp":
		return "image", 16 << 20, "image/webp"
	default:
		return "", 0, "application/octet-stream"
	}
}

// OpenRoot retains a directory capability: a symlink swap cannot escape the
// current user's plugin download root between resolution and open.
func (u *user) openResourceFile(g mediaGrant) (*os.File, error) {
	address, err := url.Parse(g.address)
	if err != nil || address.Scheme != "file" || address.Host != "" {
		return nil, errors.New("invalid resource file")
	}
	root := filepath.Join(u.dir, "plugin-data", g.source, "torrent", "downloads")
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(root, address.Path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, errors.New("resource file outside download root")
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	f, err := dir.Open(rel)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("resource file is not regular")
	}
	return f, nil
}

func (s *Server) serveResourceFile(w http.ResponseWriter, r *http.Request, u *user, g mediaGrant, suffix string) {
	if !u.catalogMatches(g.source, g.resourceContext) {
		problem(w, 403, "resource source or account changed")
		return
	}
	p := u.plugins[g.source]
	if p == nil || !p.Permissions().Torrent {
		problem(w, 403, "resource file permission denied")
		return
	}
	f, err := u.openResourceFile(g)
	if err != nil {
		problem(w, 404, "resource file unavailable")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() != g.resourceSize {
		problem(w, 409, "resource file changed; select it again")
		return
	}
	address, _ := url.Parse(g.address)
	if suffix != "" && suffix != "download" {
		if suffix == "image" && (strings.EqualFold(filepath.Ext(address.Path), ".heic") || strings.EqualFold(filepath.Ext(address.Path), ".heif")) {
			s.serveImagePreview(w, r, f, info)
			return
		}
		if strings.ToLower(filepath.Ext(address.Path)) != ".epub" {
			problem(w, 404, "file has no reader subresource")
			return
		}
		s.serveEPUB(w, r, f, suffix)
		return
	}
	_, _, typ := resourceFileFormat(address.Path)
	if suffix == "download" {
		// A dedicated attachment leaf lets an embedding host accept only
		// existing file capabilities, never arbitrary app API or stream URLs.
		typ = "application/octet-stream"
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": g.downloadName}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox; base-uri 'none'; form-action 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, g.downloadName, info.ModTime(), f)
}
