package nas

import (
	"context"
	"errors"
	"mygo-music/internal/discoveryprefs"
	"mygo-music/internal/edge"
	"mygo-music/internal/fusion"
	"mygo-music/internal/pluginprefs"
	"net/http"
	"os"
	"path/filepath"
)

func (u *user) loadNode() error {
	u.nodes = edge.NewNodes(filepath.Join(u.dir, "nodes"))
	n, err := u.nodes.Resume()
	if err == nil {
		u.node = n
	}
	return err
}
func (u *user) syncPreferences(ctx context.Context) error {
	if u.node == nil || !u.node.Sync.Authorized() {
		return errors.New("bind an MB Server node first")
	}
	service := u.node.Sync
	if err := service.SyncPluginPreferences(ctx, func() (pluginprefs.Document, error) { return u.pluginPrefs.Load() }, func(remote pluginprefs.Document) (pluginprefs.Document, error) {
		u.mu.Lock()
		defer u.mu.Unlock()
		doc, err := u.pluginPrefs.Merge(remote)
		if err == nil {
			u.preferences = doc
			err = u.change(func(state *State) error {
				for id, v := range doc.Enabled {
					if u.plugins[id] != nil {
						state.Disabled[id] = !v.Value
					}
				}
				return nil
			})
		}
		return doc, err
	}); err != nil {
		return err
	}
	if err := service.SyncDiscoveryPreferences(ctx, func() (discoveryprefs.Document, error) { return u.discoveryPrefs.Load() }, func(remote discoveryprefs.Document) (discoveryprefs.Document, error) {
		u.discoveryMu.Lock()
		defer u.discoveryMu.Unlock()
		doc, err := u.discoveryPrefs.Merge(remote)
		if err == nil {
			u.discoveryDoc = doc
		}
		return doc, err
	}); err != nil {
		return err
	}
	// Import a pre-binding local library once. Later edits use FusionCached CAS,
	// so a deleted remote playlist cannot reappear on every refresh.
	marker := filepath.Join(u.dir, "nodes", "fusion-imported-"+service.FusionDevice())
	if _, err := os.Stat(marker); errors.Is(err, os.ErrNotExist) {
		local := u.snapshot().Fusion
		for i := range local.Playlists {
			for j := range local.Playlists[i].Tracks {
				tr := &local.Playlists[i].Tracks[j]
				if tr.Source == "local" && (tr.Device == "nas" || tr.Device == u.deviceID) {
					tr.Device = service.FusionDevice()
				}
			}
		}
		_, err = service.FusionLibrary(ctx, func(remote *fusion.Library) error {
			for _, list := range local.Playlists {
				if current := remote.Find(list.ID); current == nil {
					remote.Playlists = append(remote.Playlists, list)
				} else {
					current.Append(list.Tracks)
				}
			}
			for _, link := range local.Links {
				remote.SetLink(link)
			}
			return remote.Validate()
		})
		if err != nil {
			return err
		}
		if err = atomicJSON(marker, map[string]bool{"imported": true}); err != nil {
			return err
		}
	}
	doc, _, _, err := service.FusionCached(ctx, nil)
	if err != nil {
		return err
	}
	return u.change(func(state *State) error { state.Fusion = doc; return nil })
}
func (s *Server) nodeAPI(w http.ResponseWriter, r *http.Request, u *user) {
	u.nodeMu.Lock()
	defer u.nodeMu.Unlock()
	if r.Method == "GET" {
		result := map[string]any{"bound": u.node != nil && u.node.Sync.Authorized()}
		if u.node != nil {
			space, expires := u.node.Sync.Binding()
			result["address"] = u.node.Address
			result["space"] = space
			result["expires"] = expires
			result["device"] = u.node.Sync.FusionDevice()
		}
		reply(w, result)
		return
	}
	if r.Method != "POST" {
		problem(w, 405, "method not allowed")
		return
	}
	var req struct{ Operation, Address, Password, ApprovedKey, Source, Ref, Name string }
	if decode(w, r, &req) != nil {
		problem(w, 400, "invalid node operation")
		return
	}
	ctx := r.Context()
	var result any = map[string]bool{"ok": true}
	var err error
	switch req.Operation {
	case "join":
		var next *edge.Node
		next, err = u.nodes.Join(ctx, u.node, req.Address, req.Password, req.ApprovedKey)
		if err == nil {
			u.node = next
		}
	case "unbind":
		if u.node != nil {
			err = u.node.Sync.Unbind()
		}
	case "sync":
		err = u.syncPreferences(ctx)
	case "devices":
		if u.node == nil {
			err = errors.New("node not bound")
		} else {
			result, err = u.node.Sync.SettingsDevices(ctx)
		}
	case "renameDevice":
		if u.node == nil {
			err = errors.New("node not bound")
		} else {
			err = u.node.Sync.RenameDevice(ctx, req.Name)
		}
	case "publishAccount", "restoreAccount":
		if u.node == nil {
			err = errors.New("node not bound")
			break
		}
		u.mu.RLock()
		defer u.mu.RUnlock()
		p := u.plugins[req.Source]
		if p == nil {
			err = errors.New("plugin not installed")
			break
		}
		migrator := p.VerifiedSessionMigrator(ctx, u.node.Catalog())
		if migrator == nil {
			err = errors.New("plugin lacks signed-catalog verified session migration")
			break
		}
		service := u.node.Sync
		ticket := service.Ticket(req.Source)
		if req.Operation == "publishAccount" {
			account, e := p.Account()
			if e != nil {
				err = e
			} else if account == nil {
				err = errors.New("sign in to this plugin first")
			} else {
				err = service.PublishCurrent(ctx, req.Source, account.ID, ticket, migrator)
				if err == nil {
					err = service.Flush(ctx)
				}
			}
		} else {
			if err = u.rotateCatalog(req.Source); err != nil {
				break
			}
			account, choices, e := service.Restore(ctx, req.Source, ticket, migrator, req.Ref)
			err = e
			result = map[string]any{"account": account, "choices": choices}
		}
	default:
		err = errors.New("unknown node operation")
	}
	if changed, ok := errors.AsType[*edge.KeyChanged](err); ok {
		w.WriteHeader(409)
		reply(w, map[string]string{"error": "node signing key changed; explicit fingerprint confirmation required", "key": changed.Key})
		return
	}
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	reply(w, result)
}

// Keep credentials exclusively in edge's private local state. Nothing above
// serializes Grant/Recovery into the browser or application state.
