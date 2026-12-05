package nas

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mygo-music/internal/devicebackup"
	"mygo-music/internal/discoveryprefs"
	"mygo-music/internal/local"
	"mygo-music/internal/plugin"
	"mygo-music/internal/pluginprefs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type backupStage struct {
	root, unpacked, sha string
	manifest            devicebackup.Manifest
	expires             time.Time
}

func clonePrivateTree(from, to string, skip func(string) bool) error {
	files, err := devicebackup.Tree(from, "copy")
	if err != nil {
		return err
	}
	for _, f := range files {
		rel, err := filepath.Rel(from, f.Source)
		if err != nil {
			return err
		}
		if skip != nil && skip(filepath.ToSlash(rel)) {
			continue
		}
		target := filepath.Join(to, rel)
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		info, err := os.Stat(f.Source)
		if err != nil {
			return err
		}
		src, err := os.Open(f.Source)
		if err != nil {
			return err
		}
		dst, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
		if err != nil {
			src.Close()
			return err
		}
		_, err = io.Copy(dst, src)
		src.Close()
		closeErr := dst.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
func (s *Server) buildBackup(ctx context.Context, u *user, root string) (string, error) {
	if u.hasPendingSignIn() {
		return "", errors.New("finish or cancel the active sign-in before backup")
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.local.StopScanning()
	defer u.local.Rescan()
	if size, e := privateTreeBytes(u.dir); e != nil {
		return "", e
	} else if e = requireDisk(u.dir, size*2); e != nil {
		return "", e
	}
	lib, files, err := u.local.DeviceBackup(ctx)
	if err != nil {
		return "", err
	}
	var mediaBytes int64
	for _, f := range files {
		info, e := os.Stat(f.Source)
		if e != nil {
			return "", e
		}
		mediaBytes += info.Size()
	}
	if err = requireDisk(u.dir, mediaBytes*2); err != nil {
		return "", err
	}
	snapshot := u.snapshot()
	queue := &devicebackup.Queue{Index: -1, Position: int64(snapshot.Position * 1000), Shuffled: snapshot.Settings["shuffle"] == "true" || snapshot.Settings["shuffle"] == "" && snapshot.Settings["mode"] == "shuffle", Repeat: snapshot.Settings["repeat"], Tracks: []devicebackup.Track{}}
	if queue.Repeat == "" {
		queue.Repeat = "off"
		if snapshot.Settings["mode"] == "loop" {
			queue.Repeat = "one"
		}
	}
	// Like desktop, portable backups expose the visible playback order, with
	// Index pointing into it rather than the canonical queue array.
	for at, index := range queueOrder(snapshot) {
		t := snapshot.Queue[index]
		if index == snapshot.Index {
			queue.Index = at
		}
		queue.Tracks = append(queue.Tracks, devicebackup.Track{Source: t.Source, ID: t.ID, Title: t.Name, Artist: t.ArtistNames(), Duration: t.Duration})
	}
	lib.Queue = queue
	manifest := devicebackup.Manifest{Version: 1, Platform: "desktop", Plugins: []devicebackup.Plugin{}, Library: lib}
	manifest.PluginPreferences, _ = json.Marshal(u.preferences)
	u.discoveryMu.RLock()
	manifest.DiscoveryPreferences, _ = json.Marshal(u.discoveryDoc)
	u.discoveryMu.RUnlock()
	for _, id := range u.pluginOrder() {
		p := u.plugins[id]
		record := devicebackup.Plugin{ID: id, Name: u.preferences.Names[id].Value, Enabled: !snapshot.Disabled[id], Settings: map[string]string{}}
		for _, f := range p.Info().Settings {
			record.Settings[f.Key] = p.Setting(f.Key)
		}
		if o := p.Origin(); o != nil {
			record.Repository = o.Repo
			record.Revision = o.Version
		}
		pack := filepath.Join(root, id+".zip")
		if err := p.ArchiveForBackup(ctx, pack); err != nil {
			return "", err
		}
		files = append(files, devicebackup.File{Name: "plugins/" + id + "/package.zip", Source: pack})
		data, err := devicebackup.Tree(filepath.Join(u.dir, "plugin-data", id), "plugins/"+id+"/data")
		if err != nil {
			return "", err
		}
		files = append(files, data...)
		manifest.Plugins = append(manifest.Plugins, record)
	}
	// Host-native state is supplementary; portable media/plugins above remain
	// readable by desktop/mobile. Never export node grants or host authorization.
	for _, name := range []string{"local", "uploads", "plugin-preferences", "discovery-preferences"} {
		native, err := devicebackup.Tree(filepath.Join(u.dir, name), "native/web/"+name)
		if err != nil {
			return "", err
		}
		files = append(files, native...)
	}
	stateFile := filepath.Join(root, "web-state.json")
	if err := atomicJSON(stateFile, snapshot); err != nil {
		return "", err
	}
	files = append(files, devicebackup.File{Name: "native/web/state.json", Source: stateFile})
	origin := filepath.Join(root, "origin.json")
	if err := atomicJSON(origin, map[string]string{"root": u.dir}); err != nil {
		return "", err
	}
	files = append(files, devicebackup.File{Name: "native/web/origin.json", Source: origin})
	output := filepath.Join(root, "device.zip")
	return output, devicebackup.Write(ctx, output, manifest, files)
}
func (s *Server) backupAPI(w http.ResponseWriter, r *http.Request, u *user, route string) {
	u.lifecycle.Lock()
	defer u.lifecycle.Unlock()
	u.installMu.Lock()
	defer u.installMu.Unlock()
	if route == "api/backup/cloud" {
		s.cloudBackupAPI(w, r, u)
		return
	}
	if route == "api/backup/export" && r.Method == "GET" {
		root, err := os.MkdirTemp(filepath.Join(u.dir, "staging"), "backup-export-")
		if err != nil {
			problem(w, 500, "cannot stage backup")
			return
		}
		defer os.RemoveAll(root)
		u.nodeMu.Lock()
		output, err := s.buildBackup(r.Context(), u, root)
		u.nodeMu.Unlock()
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
		f, err := os.Open(output)
		if err != nil {
			problem(w, 500, "cannot read backup")
			return
		}
		defer f.Close()
		stat, _ := f.Stat()
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="shanhai-device.zip"`)
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "shanhai-device.zip", stat.ModTime(), f)
		return
	}
	if route == "api/backup/upload" && r.Method == "POST" {
		for id, b := range u.backups {
			if time.Now().After(b.expires) {
				os.RemoveAll(b.root)
				delete(u.backups, id)
			}
		}
		if len(u.backups) >= 2 {
			problem(w, 409, "confirm or discard pending backup first")
			return
		}
		free, e := availableDisk(u.dir)
		if e != nil || free < 512<<20 {
			problem(w, 507, "insufficient free disk space for backup staging")
			return
		}
		limit := min(devicebackup.MaxArchiveBytes, free-(512<<20))
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		parts, err := r.MultipartReader()
		if err != nil {
			problem(w, 400, "multipart ZIP required")
			return
		}
		part, err := parts.NextPart()
		if err != nil || part.FormName() != "file" {
			problem(w, 400, "one backup file required")
			return
		}
		root, err := os.MkdirTemp(filepath.Join(u.dir, "staging"), "backup-import-")
		if err != nil {
			problem(w, 500, "cannot stage backup")
			return
		}
		keep := false
		defer func() {
			if !keep {
				os.RemoveAll(root)
			}
		}()
		f, err := os.OpenFile(filepath.Join(root, "input.zip"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			problem(w, 500, "cannot stage backup")
			return
		}
		hash := sha256.New()
		_, err = io.Copy(io.MultiWriter(f, hash), part)
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			problem(w, 413, "backup upload failed or exceeds archive/disk budget")
			return
		}
		pending, err := s.prepareBackup(r.Context(), u, root, filepath.Join(root, "input.zip"), hex.EncodeToString(hash.Sum(nil)))
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
		keep = true
		reply(w, pending)
		return
	}
	if route == "api/backup" && r.Method == "POST" {
		var req struct {
			Operation, Ticket, SHA256 string
			Confirm                   bool
		}
		if decode(w, r, &req) != nil {
			problem(w, 400, "invalid backup operation")
			return
		}
		b := u.backups[req.Ticket]
		if b == nil {
			problem(w, 404, "pending backup not found")
			return
		}
		if req.Operation == "discard" {
			os.RemoveAll(b.root)
			delete(u.backups, req.Ticket)
			reply(w, map[string]bool{"ok": true})
			return
		}
		if req.Operation != "restore" || !req.Confirm || req.SHA256 != b.sha || time.Now().After(b.expires) {
			problem(w, 409, "review exact backup digest and code permissions before restore")
			return
		}
		if err := s.restoreBackup(r.Context(), u, b); err != nil {
			problem(w, 400, err.Error())
			return
		}
		delete(u.backups, req.Ticket)
		reply(w, map[string]bool{"ok": true, "previousCopyRetained": true})
		return
	}
	problem(w, 405, "backup route or method not supported")
}
func (s *Server) restoreBackup(ctx context.Context, u *user, b *backupStage) error {
	u.transcodeStart.Lock()
	u.transcodeMu.Lock()
	jobs := u.transcodes
	u.transcodes = map[string]*transcodeJob{}
	u.transcodeMu.Unlock()
	for _, j := range jobs {
		j.close()
	}
	u.transcodeStart.Unlock()
	u.nodeMu.Lock()
	defer u.nodeMu.Unlock()
	if u.hasPendingSignIn() {
		return errors.New("finish or cancel the active sign-in before restore")
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.local.StopScanning()
	defer func() { u.local.Rescan() }()
	size, err := privateTreeBytes(u.dir)
	if err != nil {
		return err
	}
	if err = requireDisk(u.dir, size*2); err != nil {
		return err
	}
	root, err := os.MkdirTemp(filepath.Dir(u.dir), ".restore-")
	if err != nil {
		return err
	}
	// Preserve a failed candidate only if the pristine previous directory still
	// exists and rollback could not restore it; never delete the only data copy.
	defer func() {
		if _, e := os.Stat(u.dir); e == nil {
			os.RemoveAll(root)
		}
	}()
	candidate := filepath.Join(root, "candidate")
	if err = os.Mkdir(candidate, 0700); err != nil {
		return err
	}
	if err = clonePrivateTree(u.dir, candidate, func(p string) bool { return p == "staging" || strings.HasPrefix(p, "staging/") }); err != nil {
		return err
	}
	// Merge-only restore: existing account files remain authoritative. A backup
	// cannot silently replace currently installed code or re-grant process access.
	for _, record := range b.manifest.Plugins {
		packageDir := filepath.Join(candidate, "plugins")
		installed := filepath.Join(packageDir, record.ID)
		if _, e := os.Stat(installed); errors.Is(e, os.ErrNotExist) {
			pending, e := plugin.Open(filepath.Join(b.unpacked, "plugins", record.ID, "package.zip"), packageDir)
			if e != nil {
				return e
			}
			if pending.Manifest.Permissions.Torrent && !s.cfg.TorrentEnabled {
				pending.Discard()
				return errors.New("backup needs a configured BT runtime")
			}
			e = pending.Install(packageDir)
			pending.Discard()
			if e != nil {
				return e
			}
		}
		data := filepath.Join(candidate, "plugin-data", record.ID)
		currentGrant, grantErr := os.ReadFile(filepath.Join(data, "granted.json"))
		if grantErr != nil && !errors.Is(grantErr, os.ErrNotExist) {
			return grantErr
		}
		if err = plugin.RestoreBackupData(filepath.Join(b.unpacked, "plugins", record.ID, "data"), data); err != nil {
			return err
		}
		// No process grant is imported from any backup.
		if grantErr == nil {
			if err = os.WriteFile(filepath.Join(data, "granted.json"), currentGrant, 0600); err != nil {
				return err
			}
		} else if err = os.Remove(filepath.Join(data, "granted.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	localCopy := local.New(filepath.Join(candidate, "local"))
	if err = localCopy.RestoreDeviceBackup(ctx, b.manifest.Library, b.unpacked, false); err != nil {
		localCopy.StopScanning()
		return err
	}
	localCopy.StopScanning()
	if err = localCopy.PrepareDirectoryMove(filepath.Join(u.dir, "local")); err != nil {
		return err
	}
	pp := pluginprefs.NewStore(filepath.Join(candidate, "plugin-preferences"), pluginprefs.Legacy{})
	if len(b.manifest.PluginPreferences) > 0 {
		var doc pluginprefs.Document
		json.Unmarshal(b.manifest.PluginPreferences, &doc)
		if _, err = pp.Merge(doc); err != nil {
			return err
		}
	}
	dp := discoveryprefs.NewStore(filepath.Join(candidate, "discovery-preferences"))
	if len(b.manifest.DiscoveryPreferences) > 0 {
		var doc discoveryprefs.Document
		json.Unmarshal(b.manifest.DiscoveryPreferences, &doc)
		if _, err = dp.Merge(doc); err != nil {
			return err
		}
	}
	state := u.snapshot()
	if q := b.manifest.Library.Queue; q != nil && len(state.Queue) == 0 {
		for _, tr := range q.Tracks {
			portable := tr
			for _, record := range b.manifest.Library.Tracks {
				if record.Source == tr.Source && record.ID == tr.ID {
					portable = record
					break
				}
			}
			state.Queue = append(state.Queue, localCopy.RestoredBackupTrack(portable))
		}
		state.Index = q.Index
		if len(state.Queue) == 0 {
			state.Index = -1
		} else if state.Index < 0 || state.Index >= len(state.Queue) {
			state.Index = 0
		}
		state.Position = float64(q.Position) / 1000
		state.Order = queueOrder(State{Queue: state.Queue})
		state.Settings["shuffle"] = strconv.FormatBool(q.Shuffled)
		state.Settings["repeat"] = "off"
		if q.Repeat == "all" || q.Repeat == "one" {
			state.Settings["repeat"] = q.Repeat
		}
	}
	// A native Web state contains extra favourites/fusion; merge references, never
	// replace the current user's node binding, host token or existing sessions.
	if raw, e := readBackupState(filepath.Join(b.unpacked, "native/web/state.json")); e == nil {
		var saved State
		if json.Unmarshal(raw, &saved) != nil || saved.Version != 1 || saved.Fusion.Validate() != nil || len(saved.Favorites) > 2000 || len(saved.History) > 200 || len(saved.Queue) > 2000 || len(saved.Settings) > 64 {
			return errors.New("invalid Web backup state")
		}
		for _, list := range saved.Fusion.Playlists {
			for i := range list.Tracks {
				tr := &list.Tracks[i]
				if tr.Source != "local" {
					continue
				}
				for _, portable := range b.manifest.Library.Tracks {
					if portable.Source == "local" && portable.ID == tr.ID && portable.Asset != "" {
						localTrack := localCopy.RestoredBackupTrack(portable)
						tr.ID = localTrack.ID
						tr.Device = u.localDevice()
						tr.Media = nil
						break
					}
				}
			}
			if state.Fusion.Find(list.ID) == nil {
				state.Fusion.Playlists = append(state.Fusion.Playlists, list)
			}
		}
		for k, v := range saved.Settings {
			if _, present := state.Settings[k]; !present {
				state.Settings[k] = v
			}
		}
		for _, t := range saved.History {
			if t.Source == "local" {
				if _, e := localCopy.Stream(t.ID, ""); e != nil {
					for _, record := range b.manifest.Library.Tracks {
						if record.ID == t.ID {
							t = localCopy.RestoredBackupTrack(record)
							break
						}
					}
				}
			}
			found := false
			for _, old := range state.History {
				if old.Source == t.Source && old.ID == t.ID {
					found = true
					break
				}
			}
			if !found && len(state.History) < 200 {
				state.History = append(state.History, t)
			}
		}
		for _, t := range saved.Favorites {
			if t.Source == "local" {
				if _, e := localCopy.Stream(t.ID, ""); e != nil {
					for _, record := range b.manifest.Library.Tracks {
						if record.ID == t.ID {
							t = localCopy.RestoredBackupTrack(record)
							break
						}
					}
				}
			}
			found := false
			for _, old := range state.Favorites {
				if old.Source == t.Source && old.ID == t.ID {
					found = true
					break
				}
			}
			if !found {
				state.Favorites = append(state.Favorites, t)
			}
		}
	}
	if _, e := readBackupState(filepath.Join(b.unpacked, "native/web/state.json")); e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	// Continuations belong to this account/code revision, not to portable backups.
	for source := range state.SourceContexts {
		invalidateCatalog(&state, source)
	}
	for _, p := range b.manifest.Plugins {
		invalidateCatalog(&state, p.ID)
	}
	state.Continuation = nil
	state.SessionWrite = &sessionLease{Revision: randomID()}
	if err = atomicJSON(filepath.Join(candidate, "state.json"), state); err != nil {
		return err
	}
	// Validate all candidate VMs without executing plugin JavaScript.
	checked := plugin.Discover(filepath.Join(candidate, "plugins"), filepath.Join(candidate, "plugin-data"))
	for _, p := range checked {
		p.Close()
	}
	previous := u.dir + ".restore-previous"
	if _, err = os.Lstat(previous); !errors.Is(err, os.ErrNotExist) {
		return errors.New("previous restore recovery copy exists; keep or export it before another restore")
	}
	for _, p := range u.plugins {
		p.Close()
	}
	if err = swapBackupDirectory(u.dir, candidate, previous, func() error { return s.reloadBackupUser(u) }, func() {
		for _, p := range u.plugins {
			p.Close()
		}
		u.local.StopScanning()
	}, nil); err != nil {
		return err
	}
	os.RemoveAll(filepath.Join(previous, "staging"))
	u.backups = map[string]*backupStage{}
	return nil
}

func (s *Server) prepareBackup(ctx context.Context, u *user, root, input, digestValue string) (map[string]any, error) {
	archive, err := zip.OpenReader(input)
	if err != nil {
		return nil, err
	}
	var total uint64
	for _, f := range archive.File {
		if f.UncompressedSize64 > uint64(devicebackup.MaxArchiveBytes)-total {
			archive.Close()
			return nil, errors.New("backup expansion exceeds archive limit")
		}
		total += f.UncompressedSize64
	}
	archive.Close()
	if err = requireDisk(u.dir, int64(total)); err != nil {
		return nil, err
	}
	stage := filepath.Join(root, "unpacked")
	manifest, err := devicebackup.Extract(ctx, input, stage)
	if err != nil {
		return nil, err
	}
	// Validate preference documents and every code package before issuing a ticket.
	var pp pluginprefs.Document
	var dp discoveryprefs.Document
	if len(manifest.PluginPreferences) > 0 && (json.Unmarshal(manifest.PluginPreferences, &pp) != nil || pp.Validate() != nil) || len(manifest.DiscoveryPreferences) > 0 && (json.Unmarshal(manifest.DiscoveryPreferences, &dp) != nil || dp.Validate() != nil) {
		return nil, errors.New("invalid backup preferences")
	}
	reviews := []any{}
	for _, record := range manifest.Plugins {
		pending, err := plugin.Open(filepath.Join(stage, "plugins", record.ID, "package.zip"), filepath.Join(root, "review-plugins"))
		if err != nil {
			return nil, errors.New("invalid backup plugin package")
		}
		valid := pending.Manifest.ID == record.ID
		reviews = append(reviews, map[string]any{"id": record.ID, "name": pending.Manifest.Name, "permissions": pending.Manifest.Permissions, "permissionsSHA256": permissionsHash(pending.Manifest.Permissions)})
		pending.Discard()
		if !valid {
			return nil, errors.New("backup plugin ID mismatch")
		}
	}
	id := randomID()
	digest := digestValue
	u.backups[id] = &backupStage{root: root, unpacked: stage, sha: digest, manifest: manifest, expires: time.Now().Add(15 * time.Minute)}
	return map[string]any{"ticket": id, "sha256": digest, "platform": manifest.Platform, "plugins": reviews, "tracks": len(manifest.Library.Tracks), "containsPrivateSessions": true}, nil
}
func privateTreeBytes(root string) (int64, error) {
	files, err := devicebackup.Tree(root, "budget")
	if err != nil {
		return 0, err
	}
	var total int64
	for _, f := range files {
		rel, _ := filepath.Rel(root, f.Source)
		if strings.HasPrefix(filepath.ToSlash(rel), "staging/") {
			continue
		}
		info, err := os.Stat(f.Source)
		if err != nil {
			return 0, err
		}
		total += info.Size()
		if total > devicebackup.MaxArchiveBytes {
			return 0, errors.New("device data exceeds archive limit")
		}
	}
	return total, nil
}

func (u *user) hasPendingSignIn() bool {
	u.promptMu.Lock()
	defer u.promptMu.Unlock()
	for _, p := range u.prompts {
		if p.Status == "pending" {
			return true
		}
	}
	return false
}

func readBackupState(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return nil, errors.New("invalid native Web backup state size or file")
	}
	return os.ReadFile(path)
}
func (s *Server) reloadBackupUser(u *user) error {
	s.forgetPrepared(u, "")
	raw, err := readBackupState(filepath.Join(u.dir, "state.json"))
	if err != nil {
		return err
	}
	var state State
	if json.Unmarshal(raw, &state) != nil || state.Version != 1 || state.Fusion.Validate() != nil {
		return errors.New("restored state is invalid")
	}
	if err = u.loadPreferences(); err != nil {
		return err
	}
	if err = u.loadDiscoveryPreferences(); err != nil {
		return err
	}
	u.stateMu.Lock()
	u.state = state
	u.stateMu.Unlock()
	u.local = local.New(filepath.Join(u.dir, "local"))
	u.plugins = map[string]*plugin.Plugin{}
	u.grantsMu.Lock()
	u.grants = map[string]mediaGrant{}
	u.grantsMu.Unlock()
	for _, p := range plugin.Discover(filepath.Join(u.dir, "plugins"), filepath.Join(u.dir, "plugin-data")) {
		p.SetHTTPTransport(u.networkTransport())
		s.bindPlugin(u, p)
		u.plugins[p.Info().ID] = p
	}
	return nil
}
