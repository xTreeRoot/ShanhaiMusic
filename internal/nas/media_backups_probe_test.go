package nas

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// This fixture enters through real plugin JS, preparation, permission checks,
// the user's explicit proxy and the same media handler used by the browser.
func backupFixture(t *testing.T, handle http.HandlerFunc, backups string) (*Server, string) {
	t.Helper()
	proxy := httptest.NewServer(handle)
	t.Cleanup(proxy.Close)
	s := testServer(t, "")
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/network", map[string]any{"enabled": true, "http": proxy.URL, "https": proxy.URL}))
	b := new(bytes.Buffer)
	z := zip.NewWriter(b)
	for name, body := range map[string]string{
		"plugin.json": `{"id":"backups-fixture","name":"Owned backups fixture","main":"index.js","permissions":{"network":["primary.example.test","backup.example.test"]},"requestHeaders":[{"hosts":["backup.example.test"],"kinds":["audio"],"headers":{"X-Backup-Only":"declared"}}]}`,
		"index.js":    `export function stream(){return {url:'http://primary.example.test/owned.wav',type:'wav',headers:{Cookie:'primary-only',Authorization:'primary-only','X-Primary-Only':'private'},backupUrls:` + backups + `}}; export function video(){return {...stream(),type:'mp4',width:320,height:180}}`,
	} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(f, body)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	pending := unpack[map[string]any](t, upload(t, s, "alice", "api/plugins/upload", "backups.zip", b.Bytes()))
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
	return s, "backups-fixture"
}

func TestMediaBackupProbe(t *testing.T) {
	owned := wavBytes()
	var mu sync.Mutex
	hits := []string{}
	s, source := backupFixture(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, r.URL.Host)
		mu.Unlock()
		if r.URL.Host == "primary.example.test" {
			if r.Header.Get("Cookie") != "primary-only" {
				t.Error("primary headers lost")
			}
			w.WriteHeader(503)
			return
		}
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Primary-Only") != "" || r.Header.Get("X-Backup-Only") != "declared" {
			t.Error("backup credentials were not scoped to its declared origin")
		}
		http.ServeContent(w, r, "owned.wav", time.Time{}, bytes.NewReader(owned))
	}, `['http://backup.example.test/owned.wav']`)
	for _, video := range []bool{false, true} {
		prepared := request(t, s, "alice", "POST", "api/play", map[string]any{"source": source, "id": "owned", "video": video})
		out := unpack[map[string]string](t, prepared)
		if strings.Contains(prepared.Body.String(), "example.test") || strings.Contains(prepared.Body.String(), "primary-only") || strings.Contains(prepared.Body.String(), "backupUrls") {
			t.Fatal("private candidates exposed")
		}
		full := request(t, s, "alice", "GET", strings.TrimPrefix(out["url"], "./"), nil)
		t.Logf("BACKUP_VIDEO=%t HTTP=%d BYTES=%d", video, full.Code, full.Body.Len())
		// Probe intentionally records both original and changed behavior so the
		// rollback transaction can run this exact command against both copies.
		if full.Code == 200 && !bytes.Equal(full.Body.Bytes(), owned) {
			t.Fatal("fallback changed media bytes")
		}
		if full.Code != 200 && full.Code != 502 {
			t.Fatal("unexpected media result", full.Code)
		}
		if stolen := request(t, s, "bob", "GET", strings.TrimPrefix(out["url"], "./"), nil); stolen.Code != 404 {
			t.Fatal("cross-user capability leak")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	t.Logf("UPSTREAM_REQUESTS=%d", len(hits))
}
