package nas

import (
	"bytes"
	"errors"
	"mygo-music/internal/music"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupSwapFaultsRestoreExactOriginalBytes(t *testing.T) {
	for _, stage := range []string{"firstRename", "candidateRename", "candidateReload"} {
		t.Run(stage, func(t *testing.T) {
			root := t.TempDir()
			current := filepath.Join(root, "data")
			candidate := filepath.Join(root, "candidate")
			previous := filepath.Join(root, "previous")
			for path, body := range map[string]string{current: "pristine-session", candidate: "candidate"} {
				os.Mkdir(path, 0700)
				os.WriteFile(filepath.Join(path, "storage"), []byte(body), 0600)
			}
			count := 0
			closed := false
			calls := 0
			rename := func(a, b string) error {
				calls++
				if stage == "firstRename" && calls == 1 || stage == "candidateRename" && calls == 2 {
					return errors.New("authored filesystem failure")
				}
				return os.Rename(a, b)
			}
			reload := func() error {
				count++
				if stage == "candidateReload" && count == 1 {
					return errors.New("authored reload failure")
				}
				return nil
			}
			if err := swapBackupDirectory(current, candidate, previous, reload, func() { closed = true }, rename); err == nil {
				t.Fatal("failure not reported")
			}
			data, e := os.ReadFile(filepath.Join(current, "storage"))
			if e != nil || string(data) != "pristine-session" {
				t.Fatal("original bytes not restored", e)
			}
			if stage == "candidateReload" && !closed {
				t.Fatal("candidate handles not closed before rollback")
			}
		})
	}
}
func TestForeignDeviceBackupRebasesLocalQueueFavoritesAndActualPlayback(t *testing.T) {
	s := testServer(t, "")
	unpack[map[string]any](t, upload(t, s, "alice", "api/upload", "Owned.wav", wavBytes()))
	var tr music.Track
	for i := 0; i < 100; i++ {
		p := unpack[music.Page](t, rpc(t, s, "alice", map[string]any{"source": "local", "method": "search", "query": "Owned", "kind": "tracks"}))
		if len(p.Tracks) > 0 {
			tr = p.Tracks[0]
			break
		}
		time.Sleep(time.Millisecond * 10)
	}
	if tr.ID == "" {
		t.Fatal("not indexed")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "favorite", "track": tr, "on": true}))
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "session", "queue": []music.Track{tr}, "index": 0, "position": .5}))
	backup := request(t, s, "alice", "GET", "api/backup/export", nil)
	if backup.Code != 200 {
		t.Fatal(backup.Body.String())
	}
	pending := unpack[map[string]any](t, upload(t, s, "bob", "api/backup/upload", "device.zip", backup.Body.Bytes()))
	unpack[map[string]any](t, request(t, s, "bob", "POST", "api/backup", map[string]any{"operation": "restore", "ticket": pending["ticket"], "sha256": pending["sha256"], "confirm": true}))
	state := unpack[State](t, request(t, s, "bob", "GET", "api/state", nil))
	if len(state.Favorites) != 1 || len(state.Queue) != 1 || state.Favorites[0].ID == tr.ID || state.Queue[0].ID != state.Favorites[0].ID {
		t.Fatal("foreign local identities not rebased", state.Favorites, state.Queue)
	}
	play := unpack[map[string]string](t, request(t, s, "bob", "POST", "api/play", map[string]any{"source": "local", "id": state.Queue[0].ID}))
	media := request(t, s, "bob", "GET", play["url"][2:], nil)
	if media.Code != 200 || !bytes.Equal(media.Body.Bytes(), wavBytes()) {
		t.Fatal("foreign restored media cannot play", media.Code)
	}
	alice, _ := s.user("alice")
	bob, _ := s.user("bob")
	stream, e := bob.local.Stream(state.Queue[0].ID, "")
	if e != nil || bytes.Contains([]byte(stream.URL), []byte(alice.dir)) {
		t.Fatal("restored reference still points at previous user's directory")
	}
	t.Log("actual cross-device ZIP restore rebased portable local IDs in queue/favorites and played same original WAV bytes without source-user path access")
}
