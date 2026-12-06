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
	"slices"
	"strconv"
	"strings"

	"mygo-music/internal/plugin"
)

// fetchCommunityPage reuses the desktop-maintained GitHub Stars list; tests replace it.
var fetchCommunityPage = plugin.CommunityContext

// Only expose declared header names/scopes, never literal header values or storage.
type headerScope struct {
	Hosts       []string `json:"hosts"`
	Kinds       []string `json:"kinds"`
	HeaderNames []string `json:"headerNames"`
}

func declaredHeaderScopes(rules []plugin.RequestHeaders) []headerScope {
	out := make([]headerScope, 0, len(rules))
	for _, rule := range rules {
		names := make([]string, 0, len(rule.Headers))
		for name := range rule.Headers {
			names = append(names, name)
		}
		slices.Sort(names)
		out = append(out, headerScope{Hosts: rule.Hosts, Kinds: rule.Kinds, HeaderNames: names})
	}
	return out
}

func installedHeaderScopes(p *plugin.Plugin) ([]headerScope, error) {
	b, err := os.ReadFile(filepath.Join(p.Dir(), "plugin.json"))
	if err != nil {
		return nil, err
	}
	var manifest plugin.Manifest
	if err := json.Unmarshal(b, &manifest); err != nil {
		return nil, err
	}
	return declaredHeaderScopes(manifest.RequestHeaders), nil
}

func permissionsHash(p plugin.Permissions) string {
	b, _ := json.Marshal(p)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func (s *Server) pluginsAPI(w http.ResponseWriter, r *http.Request, u *user, route string) {
	if route == "api/plugins/community" && r.Method == "GET" {
		page := 1
		if raw := r.URL.Query().Get("page"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 1 || parsed > 1000 {
				problem(w, 400, "page must be between 1 and 1000")
				return
			}
			page = parsed
		}
		query := strings.TrimSpace(r.URL.Query().Get("query"))
		if len(query) > 240 {
			problem(w, 400, "search query is too long")
			return
		}
		out, err := fetchCommunityPage(plugin.WithHTTPTransport(r.Context(), u.networkTransport()), query, page)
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
		Operation         string              `json:"operation"`
		Repo              string              `json:"repo,omitempty"`
		Name              string              `json:"name,omitempty"`
		Target            string              `json:"target,omitempty"`
		Context           string              `json:"context,omitempty"`
		Ticket            string              `json:"ticket,omitempty"`
		PermissionsSHA256 string              `json:"permissionsSHA256,omitempty"`
		ID                string              `json:"id,omitempty"`
		Enabled           bool                `json:"enabled,omitempty"`
		Before            *discoverySelection `json:"before,omitempty"`
		Draft             *discoverySelection `json:"draft,omitempty"`
	}
	if decode(w, r, &req) != nil {
		problem(w, 400, "invalid plugin request")
		return
	}
	switch req.Operation {
	case "discovery":
		if req.Before == nil || req.Draft == nil {
			problem(w, 400, "before and draft selections required")
			return
		}
		u.mu.RLock()
		defer u.mu.RUnlock()
		p := u.plugins[req.ID]
		if p == nil {
			problem(w, 404, "plugin not found")
			return
		}
		if req.Context != "" && !u.catalogMatches(req.ID, req.Context) {
			catalogConflict(w)
			return
		}
		if err := u.editDiscovery(p, *req.Before, *req.Draft); err != nil {
			s.sourceError(w, err)
			return
		}
		reply(w, map[string]any{"ok": true, "selection": presentDiscovery(u.discoverySelection(p))})

	case "name", "move":
		u.mu.Lock()
		defer u.mu.Unlock()
		if err := u.editPluginPreference(req.Operation, req.ID, req.Name, req.Target); err != nil {
			s.sourceError(w, err)
			return
		}
		reply(w, map[string]bool{"ok": true})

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
		pending, err := plugin.FetchContext(plugin.WithHTTPTransport(r.Context(), u.networkTransport()), repo, filepath.Join(u.dir, "plugins"))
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
		if p.Manifest.ID == "local" || p.Manifest.Permissions.Torrent && !s.cfg.TorrentEnabled {
			problem(w, 422, "This build has no packaged BT engine; torrent permission cannot be enabled")
			return
		}
		if req.PermissionsSHA256 != permissionsHash(p.Manifest.Permissions) {
			problem(w, 409, "review and confirm exact plugin permissions")
			return
		}
		u.mu.Lock()
		defer u.mu.Unlock()
		old := u.plugins[p.Manifest.ID]
		if err := u.rotateCatalog(p.Manifest.ID); err != nil {
			s.sourceError(w, err)
			return
		}
		var previous plugin.Permissions
		previousProcessGranted := false
		if old != nil {
			previous = old.Permissions()
			previousProcessGranted = old.Granted()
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
		// A prior process grant only covers the exact reviewed executable allow-list.
		// Do not carry it to added/removed programs when replacing the package.
		if len(loaded.Permissions().Process) > 0 && (!previousProcessGranted || !slices.Equal(previous.Process, loaded.Permissions().Process)) {
			if err := loaded.Grant(false); err != nil {
				loaded.Close()
				s.sourceError(w, err)
				return
			}
		}
		loaded.SetHTTPTransport(u.networkTransport())
		s.bindPlugin(u, loaded)
		s.forgetPrepared(u, p.Manifest.ID)
		u.plugins[p.Manifest.ID] = loaded
		reply(w, map[string]any{"ok": true, "info": loaded.Info(), "processGranted": loaded.Granted()})
	case "processPermission":
		u.mu.Lock()
		defer u.mu.Unlock()
		p := u.plugins[req.ID]
		if p == nil {
			problem(w, 404, "plugin not found")
			return
		}
		if len(p.Permissions().Process) == 0 {
			problem(w, 422, "plugin does not declare process permission")
			return
		}
		if req.Enabled && u.source(req.ID) == nil {
			problem(w, 409, "enable the plugin before changing its program permission")
			return
		}
		if req.PermissionsSHA256 != permissionsHash(p.Permissions()) {
			problem(w, 409, "plugin permissions changed; review the current manifest")
			return
		}
		if err := p.Grant(req.Enabled); err != nil {
			s.sourceError(w, err)
			return
		}
		reply(w, map[string]any{"ok": true, "granted": p.Granted()})
	case "enabled":
		u.mu.RLock()
		p := u.plugins[req.ID]
		u.mu.RUnlock()
		if p == nil {
			problem(w, 404, "plugin not found")
			return
		}
		if err := u.change(func(state *State) error {
			state.Disabled[req.ID] = !req.Enabled
			invalidateCatalog(state, req.ID)
			return nil
		}); err != nil {
			s.sourceError(w, err)
			return
		}
		if !req.Enabled {
			p.Close()
			s.forgetPrepared(u, req.ID)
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
		if err := u.rotateCatalog(req.ID); err != nil {
			s.sourceError(w, err)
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
		s.forgetPrepared(u, req.ID)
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
	manifest := p.Manifest
	manifest.RequestHeaders = nil // Scopes below suffice for review; never send header values to the browser.
	reply(w, map[string]any{"ticket": ticket, "manifest": manifest, "permissionsSHA256": permissionsHash(p.Manifest.Permissions), "supported": !p.Manifest.Permissions.Torrent || s.cfg.TorrentEnabled, "torrentEngineAvailable": s.cfg.TorrentEnabled, "processPermissionRequiresOptIn": len(p.Manifest.Permissions.Process) > 0, "requestHeaderScopes": declaredHeaderScopes(p.Manifest.RequestHeaders), "warning": "Plugin JavaScript and network requests run on the device hosting Shanhai. Process programs stay disabled until separately allowed in the installed-plugin settings. Torrent plugins require the explicitly configured packaged engine."})
}
