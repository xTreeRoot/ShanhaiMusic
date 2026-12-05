package nas

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"mygo-music/internal/plugin"
)

func permissionsHash(p plugin.Permissions) string {
	b, _ := json.Marshal(p)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func (s *Server) pluginsAPI(w http.ResponseWriter, r *http.Request, u *user, route string) {
	if route == "api/plugins/community" && r.Method == "GET" {
		out, err := plugin.Community(r.URL.Query().Get("query"), 1)
		if err != nil {
			problem(w, 502, "community catalog unavailable")
			return
		}
		reply(w, out)
		return
	}
	if r.Method != "POST" {
		problem(w, 405, "method not allowed")
		return
	}
	u.installMu.Lock()
	defer u.installMu.Unlock()
	if route == "api/plugins/upload" {
		if len(u.pending) >= 4 {
			problem(w, 409, "confirm or discard pending plugins first")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		reader, err := r.MultipartReader()
		if err != nil {
			problem(w, 400, "multipart plugin ZIP required")
			return
		}
		part, err := reader.NextPart()
		if err != nil || !strings.HasSuffix(strings.ToLower(part.FileName()), ".zip") {
			problem(w, 400, "plugin ZIP required")
			return
		}
		f, err := os.CreateTemp(filepath.Join(u.dir, "staging"), "plugin-*.zip")
		if err != nil {
			problem(w, 500, "cannot create plugin staging file")
			return
		}
		defer os.Remove(f.Name())
		_, err = io.Copy(f, part)
		cerr := f.Close()
		if err != nil || cerr != nil {
			problem(w, 413, "plugin upload failed or exceeds 64 MiB")
			return
		}
		if _, err = reader.NextPart(); err != io.EOF {
			problem(w, 400, "one plugin ZIP required")
			return
		}
		pending, err := plugin.Open(f.Name(), filepath.Join(u.dir, "plugins"))
		if err != nil {
			s.sourceError(w, err)
			return
		}
		s.pending(w, u, pending)
		return
	}
	var req struct {
		Operation         string `json:"operation"`
		Repo              string `json:"repo,omitempty"`
		Ticket            string `json:"ticket,omitempty"`
		PermissionsSHA256 string `json:"permissionsSHA256,omitempty"`
		ID                string `json:"id,omitempty"`
		Enabled           bool   `json:"enabled,omitempty"`
	}
	if decode(w, r, &req) != nil {
		problem(w, 400, "invalid plugin request")
		return
	}
	switch req.Operation {
	case "fetch":
		if len(u.pending) >= 4 {
			problem(w, 409, "confirm pending plugins first")
			return
		}
		repo, err := plugin.ParseRepo(req.Repo)
		if err != nil {
			s.sourceError(w, err)
			return
		}
		pending, err := plugin.FetchContext(r.Context(), repo, filepath.Join(u.dir, "plugins"))
		if err != nil {
			s.sourceError(w, err)
			return
		}
		s.pending(w, u, pending)
	case "discard":
		if p := u.pending[req.Ticket]; p != nil {
			p.Discard()
			delete(u.pending, req.Ticket)
		}
		reply(w, map[string]bool{"ok": true})
	case "install":
		p := u.pending[req.Ticket]
		if p == nil {
			problem(w, 404, "pending plugin not found")
			return
		}
		if p.Manifest.ID == "local" || len(p.Manifest.Permissions.Process) > 0 || p.Manifest.Permissions.Torrent {
			problem(w, 422, "NAS v1 does not grant process or torrent permissions; native engines are not packaged")
			return
		}
		if req.PermissionsSHA256 != permissionsHash(p.Manifest.Permissions) {
			problem(w, 409, "review and confirm exact plugin permissions")
			return
		}
		u.mu.Lock()
		defer u.mu.Unlock()
		old := u.plugins[p.Manifest.ID]
		if old != nil {
			old.Close()
		}
		if err := p.Install(filepath.Join(u.dir, "plugins")); err != nil {
			delete(u.pending, req.Ticket)
			s.sourceError(w, err)
			return
		}
		delete(u.pending, req.Ticket)
		loaded, err := plugin.Load(filepath.Join(u.dir, "plugins", p.Manifest.ID), filepath.Join(u.dir, "plugin-data"))
		if err != nil {
			s.sourceError(w, err)
			return
		}
		u.plugins[p.Manifest.ID] = loaded
		reply(w, map[string]any{"ok": true, "info": loaded.Info()})
	case "enabled":
		u.mu.RLock()
		p := u.plugins[req.ID]
		u.mu.RUnlock()
		if p == nil {
			problem(w, 404, "plugin not found")
			return
		}
		if err := u.change(func(state *State) error { state.Disabled[req.ID] = !req.Enabled; return nil }); err != nil {
			s.sourceError(w, err)
			return
		}
		if !req.Enabled {
			p.Close()
		}
		reply(w, map[string]bool{"ok": true})
	case "remove":
		u.mu.Lock()
		defer u.mu.Unlock()
		p := u.plugins[req.ID]
		if p == nil {
			problem(w, 404, "plugin not found")
			return
		}
		expected := filepath.Join(u.dir, "plugins", req.ID)
		if p.Dir() != expected {
			problem(w, 500, "unexpected plugin directory")
			return
		}
		if err := p.Remove(func(name string) error {
			if name != expected {
				return errors.New("unexpected plugin deletion")
			}
			return os.RemoveAll(name)
		}); err != nil {
			s.sourceError(w, err)
			return
		}
		delete(u.plugins, req.ID)
		reply(w, map[string]bool{"ok": true, "dataRetained": true})
	default:
		problem(w, 400, "unknown plugin operation")
	}
}
func (s *Server) pending(w http.ResponseWriter, u *user, p *plugin.Pending) {
	if p.Manifest.ID == "local" {
		p.Discard()
		problem(w, 400, "plugin cannot replace local source")
		return
	}
	ticket := randomID()
	u.pending[ticket] = p
	reply(w, map[string]any{"ticket": ticket, "manifest": p.Manifest, "permissionsSHA256": permissionsHash(p.Manifest.Permissions), "supported": len(p.Manifest.Permissions.Process) == 0 && !p.Manifest.Permissions.Torrent, "warning": "Network permissions run on the NAS, not in the browser. Review every host before installation. Process and torrent are unavailable in v1."})
}
