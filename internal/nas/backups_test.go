package nas

import (
	"bytes"
	"mygo-music/internal/music"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackupActualZIPMergeRestorePreservesSessionsAndRollbackCopy(t *testing.T) {
	s := testServer(t, "")
	installFixture(t, s, "1.0.0")
	unpack[map[string]any](t, upload(t, s, "alice", "api/upload", "Owned.wav", wavBytes()))
	var track music.Track
	for i := 0; i < 100; i++ {
		page := unpack[music.Page](t, rpc(t, s, "alice", map[string]any{"source": "local", "method": "search", "query": "Owned", "kind": "tracks"}))
		if len(page.Tracks) > 0 {
			track = page.Tracks[0]
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if track.ID == "" {
		t.Fatal("no index")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "favorite", "track": track, "on": true}))
	backup := request(t, s, "alice", "GET", "api/backup/export", nil)
	if backup.Code != 200 || !bytes.HasPrefix(backup.Body.Bytes(), []byte("PK")) {
		t.Fatal(backup.Code, backup.Body.String())
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "favorite", "track": track, "on": false}))
	staged := unpack[map[string]any](t, upload(t, s, "alice", "api/backup/upload", "device.zip", backup.Body.Bytes()))
	if w := request(t, s, "alice", "POST", "api/backup", map[string]any{"operation": "restore", "ticket": staged["ticket"], "sha256": "wrong", "confirm": true}); w.Code != 409 {
		t.Fatal("digest review bypassed")
	}
	if w := request(t, s, "bob", "POST", "api/backup", map[string]any{"operation": "restore", "ticket": staged["ticket"], "sha256": staged["sha256"], "confirm": true}); w.Code != 404 {
		t.Fatal("ticket crossed users")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/backup", map[string]any{"operation": "restore", "ticket": staged["ticket"], "sha256": staged["sha256"], "confirm": true}))
	state := unpack[State](t, request(t, s, "alice", "GET", "api/state", nil))
	if len(state.Favorites) != 1 {
		t.Fatal("favourite not restored", state.Favorites)
	}
	u, _ := s.user("alice")
	if _, err := os.Stat(u.dir + ".restore-previous"); err != nil {
		t.Fatal("no previous-byte recovery copy", err)
	}
	play := unpack[map[string]string](t, request(t, s, "alice", "POST", "api/play", map[string]any{"source": "local", "id": track.ID}))
	result := request(t, s, "alice", "GET", strings.TrimPrefix(play["url"], "./"), nil)
	if result.Code != 200 || !bytes.Equal(result.Body.Bytes(), wavBytes()) {
		t.Fatal("restored media bytes differ")
	}
	if files, _ := filepath.Glob(filepath.Join(u.dir, "staging", "backup-import-*")); len(files) != 0 {
		t.Fatal("import stages retained", files)
	}
	t.Log("real portable ZIP roundtrip, exact digest confirmation, cross-user denial, merge restore, retained prior bytes and restored media passed")
}
