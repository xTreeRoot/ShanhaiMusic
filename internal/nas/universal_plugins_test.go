package nas

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"mygo-music/internal/plugin"
)

type universalOfflineTransport func(*http.Request) (*http.Response, error)

func (f universalOfflineTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// This opt-in integration consumes the actual independently built public ZIPs.
// It never reads installed accounts or accesses an external platform. A network
// request is an error, not a fabricated successful platform response.
func TestMaintainedUniversalPluginPackages(t *testing.T) {
	index := os.Getenv("SHANHAI_UNIVERSAL_PACKAGE_INDEX")
	if index == "" {
		t.Skip("set SHANHAI_UNIVERSAL_PACKAGE_INDEX to the reviewed package inventory")
	}
	b, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	var packages []struct {
		ID, Version, Path, SHA256 string
		Bytes                     int64
		Files                     map[string]string
	}
	if err := json.Unmarshal(b, &packages); err != nil || len(packages) != 8 {
		t.Fatalf("expected eight reviewed packages: %v", err)
	}
	for _, pkg := range packages {
		t.Run(pkg.ID, func(t *testing.T) {
			data, err := os.ReadFile(pkg.Path)
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(data)
			if int64(len(data)) != pkg.Bytes || hex.EncodeToString(sum[:]) != pkg.SHA256 {
				t.Fatal("ZIP changed after review")
			}
			archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			var manifest plugin.Manifest
			seen := map[string]bool{}
			for _, file := range archive.File {
				if seen[file.Name] || !filepath.IsLocal(file.Name) || file.Mode()&os.ModeSymlink != 0 {
					t.Fatal("unsafe/duplicate payload", file.Name)
				}
				seen[file.Name] = true
				reader, err := file.Open()
				if err != nil {
					t.Fatal(err)
				}
				payload, err := io.ReadAll(reader)
				reader.Close()
				if err != nil {
					t.Fatal(err)
				}
				if file.Name == "UNIVERSAL.json" {
					continue
				}
				hash := sha256.Sum256(payload)
				if hex.EncodeToString(hash[:]) != pkg.Files[file.Name] {
					t.Fatal("undeclared/changed payload", file.Name)
				}
				if file.Name == "plugin.json" {
					if err := json.Unmarshal(payload, &manifest); err != nil {
						t.Fatal(err)
					}
				}
			}
			if len(seen) != len(pkg.Files)+1 || manifest.ID != pkg.ID || manifest.Version != pkg.Version {
				t.Fatal("manifest inventory mismatch")
			}
			dir := t.TempDir()
			s, err := New(Config{DataDir: dir, BasePath: "/apps/shanhai/", Token: testToken, TorrentEnabled: true})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(s.Close)
			pending := unpack[map[string]any](t, upload(t, s, "alice", "api/plugins/upload", "reviewed.zip", data))
			unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
			u, err := s.user("alice")
			if err != nil {
				t.Fatal(err)
			}
			p := u.plugins[pkg.ID]
			if p == nil {
				t.Fatal("real installer did not register plugin")
			}
			networkCalls := 0
			blockNetwork := universalOfflineTransport(func(*http.Request) (*http.Response, error) {
				networkCalls++
				return nil, errors.New("offline contract test prohibits network")
			})
			p.SetHTTPTransport(blockNetwork)
			if !p.Can("account") {
				t.Fatal("missing generic account contract")
			}
			account, err := p.Account() // Compiles AND evaluates the real bundled module.
			if err != nil || (pkg.ID != "bittorrent" && account != nil) {
				t.Fatalf("fresh isolated account: %v, %v", account, err)
			}
			if pkg.ID == "bittorrent" {
				unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": pkg.ID, "method": "resourceLibrary", "resource": map[string]string{"action": "createFolder", "name": "Isolated contract folder"}}))
			} else if err := p.SignOut(); err != nil {
				t.Fatal("real JS signOut/storage execution", err)
			}
			unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": pkg.ID, "method": "setSetting", "key": "universal-contract-test", "value": "isolated-value"}))
			unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "name", "id": pkg.ID, "name": "Isolated name"}))
			storage := filepath.Join(u.dir, "plugin-data", pkg.ID, "storage.json")
			before, err := os.ReadFile(storage)
			// Soda correctly leaves a never-signed-in empty profile absent.
			absent := pkg.ID == "soda" && errors.Is(err, os.ErrNotExist)
			if err != nil && !absent {
				t.Fatal("real JS did not persist host.storage", err)
			}
			if out := rpc(t, s, "bob", map[string]any{"source": pkg.ID, "method": "account"}); out.Code != 404 {
				t.Fatal("source leaked to another user")
			}
			if out := request(t, s, "", "GET", "api/bootstrap", nil); out.Code != 401 {
				t.Fatal("anonymous access accepted")
			}
			s.Close()
			restored := testServer(t, dir)
			ru, err := restored.user("alice")
			if err != nil {
				t.Fatal(err)
			}
			rp := ru.plugins[pkg.ID]
			if rp == nil || rp.Setting("universal-contract-test") != "isolated-value" {
				t.Fatal("restart lost installed package/setting")
			}
			rp.SetHTTPTransport(blockNetwork)
			if _, err := rp.Account(); err != nil {
				t.Fatal("restarted actual JS runtime", err)
			}
			if pkg.ID == "bittorrent" {
				out := rpc(t, restored, "alice", map[string]any{"source": pkg.ID, "method": "resourceLibrary", "resource": map[string]string{"action": "snapshot"}})
				if out.Code != 200 || !bytes.Contains(out.Body.Bytes(), []byte("Isolated contract folder")) {
					t.Fatal("restart lost actual JS resource folder", out.Body.String())
				}
			}
			after, err := os.ReadFile(storage)
			storageRestored := absent && errors.Is(err, os.ErrNotExist) || !absent && err == nil && bytes.Equal(before, after)
			if !storageRestored || networkCalls != 0 {
				t.Fatalf("storage changed or unexpected platform request: error=%v requests=%d", err, networkCalls)
			}
			t.Logf("ZIP=%s version=%s actual-JS-account/restart=PASS settings-persisted storage-absent=%v anonymous401 bob404 external-requests=0; platform login/playback NOT tested", pkg.SHA256, pkg.Version, absent)
		})
	}
}
