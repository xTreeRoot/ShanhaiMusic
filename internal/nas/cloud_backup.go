package nas

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mygo-music/internal/edge"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func (s *Server) cloudBackupAPI(w http.ResponseWriter, r *http.Request, u *user) {
	u.nodeMu.Lock()
	defer u.nodeMu.Unlock()
	if u.node == nil || !u.node.Sync.Authorized() {
		problem(w, 409, "bind a node before encrypted backup")
		return
	}
	service := u.node.Sync
	if r.Method == "GET" {
		devices, err := service.SettingsDevices(r.Context())
		if err != nil {
			problem(w, 502, err.Error())
			return
		}
		list := []any{}
		for _, device := range devices {
			item := map[string]any{"device": device}
			if doc, e := service.ReadDeviceSettings(r.Context(), device.Key); e == nil {
				item["backup"] = doc.Backup
				item["previousBackup"] = doc.PreviousBackup
			}
			list = append(list, item)
		}
		reply(w, list)
		return
	}
	if r.Method != "POST" {
		problem(w, 405, "method not allowed")
		return
	}
	var req struct{ Operation, Device string }
	if decode(w, r, &req) != nil {
		problem(w, 400, "invalid cloud backup request")
		return
	}
	if req.Operation == "reviewDownload" && len(u.backups) >= 2 {
		problem(w, 409, "confirm or discard a pending backup first")
		return
	}
	ctx := r.Context()
	root, err := os.MkdirTemp(filepath.Join(u.dir, "staging"), "cloud-backup-")
	if err != nil {
		problem(w, 500, "cannot stage cloud backup")
		return
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(root)
		}
	}()
	if req.Operation == "upload" {
		output, err := s.buildBackup(ctx, u, root)
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
		file, err := os.Open(output)
		if err != nil {
			problem(w, 500, "cannot read staged backup")
			return
		}
		defer file.Close()
		devices, err := service.SettingsDevices(ctx)
		if err != nil {
			problem(w, 502, err.Error())
			return
		}
		doc := edge.DeviceSettings{Version: 1, App: map[string]string{}, Plugins: map[string]map[string]string{}, Accounts: map[string]string{}}
		for _, device := range devices {
			if device.Current && device.Updated > 0 {
				doc, err = service.ReadDeviceSettings(ctx, device.Key)
				if err != nil {
					problem(w, 502, err.Error())
					return
				}
				break
			}
		}
		ref, err := service.UploadDeviceBackup(ctx, file, "desktop", len(u.plugins))
		if err != nil {
			problem(w, 502, err.Error())
			return
		}
		oldPrevious := doc.PreviousBackup
		doc.PreviousBackup = doc.Backup
		doc.Backup = &ref
		if err = service.SaveDeviceSettings(ctx, doc); err != nil {
			clean, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			_ = service.DeleteDeviceBackup(clean, ref)
			cancel()
			problem(w, 502, err.Error())
			return
		}
		if oldPrevious != nil {
			clean, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			_ = service.DeleteDeviceBackup(clean, *oldPrevious)
			cancel()
		}
		reply(w, map[string]any{"ok": true, "backup": ref, "encrypted": true})
		return
	}
	if req.Operation == "reviewDownload" {
		devices, err := service.SettingsDevices(ctx)
		if err != nil {
			problem(w, 502, err.Error())
			return
		}
		found := false
		for _, d := range devices {
			if d.Key == req.Device {
				found = true
				break
			}
		}
		if !found {
			problem(w, 404, "device not in bound node")
			return
		}
		doc, err := service.ReadDeviceSettings(ctx, req.Device)
		if err != nil || doc.Backup == nil {
			problem(w, 404, "device has no current backup")
			return
		}
		if err = requireDisk(u.dir, doc.Backup.Bytes*2); err != nil {
			problem(w, 507, err.Error())
			return
		}
		input := filepath.Join(root, "input.zip")
		file, err := os.OpenFile(input, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			problem(w, 500, "cannot stage encrypted backup")
			return
		}
		hash := sha256.New()
		err = service.DownloadDeviceBackup(ctx, req.Device, *doc.Backup, io.MultiWriter(file, hash))
		closeErr := file.Close()
		if err = errors.Join(err, closeErr); err != nil {
			problem(w, 502, err.Error())
			return
		}
		pending, err := s.prepareBackup(ctx, u, root, input, hex.EncodeToString(hash.Sum(nil)))
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
		keep = true
		reply(w, pending)
		return
	}
	problem(w, 400, "unknown cloud backup operation")
}
