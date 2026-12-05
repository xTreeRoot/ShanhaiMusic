package nas

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"mygo-music/internal/devicebackup"
	"mygo-music/internal/music"
)

func orderFixture() []music.Track {
	return []music.Track{{Source: "owned", ID: "a", Name: "A"}, {Source: "owned", ID: "a", Name: "A again"}, {Source: "owned", ID: "b", Name: "B"}, {Source: "owned", ID: "c", Name: "C"}}
}

func TestPlayOrderSessionAtomicValidationRestartAndLegacy(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	input := map[string]any{"operation": "session", "queue": orderFixture(), "order": []int{1, 3, 0, 2}, "index": 3, "position": 8.25, "settings": map[string]string{"shuffle": "true", "repeat": "all"}}
	want := unpack[State](t, request(t, s, "alice", "POST", "api/state", input))
	u, _ := s.user("alice")
	pristine, err := os.ReadFile(filepath.Join(u.dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []any{[]int{0, 0, 2, 3}, []int{0, 1, 2}, []int{0, 1, 2, 4}, []int{0, 1, 2, -1}, []any{0, 1, 2, 2.5}, []string{"0", "1", "2", "3"}} {
		input["order"] = bad
		if result := request(t, s, "alice", "POST", "api/state", input); result.Code != 400 {
			t.Fatalf("invalid order accepted: %v, %d", bad, result.Code)
		}
		current, _ := os.ReadFile(filepath.Join(u.dir, "state.json"))
		if !bytes.Equal(current, pristine) {
			t.Fatal("rejected order changed saved queue or modes")
		}
	}
	input["order"] = []int{1, 3, 0, 2}
	for _, settings := range []map[string]string{{"shuffle": "maybe"}, {"repeat": "random"}, {"volume": "10"}} {
		input["settings"] = settings
		if result := request(t, s, "alice", "POST", "api/state", input); result.Code != 400 {
			t.Fatal("invalid session mode accepted", result.Code)
		}
	}
	current, _ := os.ReadFile(filepath.Join(u.dir, "state.json"))
	if !bytes.Equal(current, pristine) {
		t.Fatal("rejected mode changed session bytes")
	}
	s.Close()
	restarted := testServer(t, dir)
	got := unpack[State](t, request(t, restarted, "alice", "GET", "api/state", nil))
	if !slices.Equal(got.Order, want.Order) || got.Index != 3 || got.Position != 8.25 || got.Settings["shuffle"] != "true" || got.Settings["repeat"] != "all" {
		t.Fatalf("session changed after actual server restart: %+v", got)
	}
	bob := unpack[State](t, request(t, restarted, "bob", "GET", "api/state", nil))
	if len(bob.Queue) != 0 || len(bob.Order) != 0 || bob.Settings["shuffle"] != "" {
		t.Fatal("queue mode crossed users")
	}
	legacy := unpack[State](t, request(t, restarted, "alice", "POST", "api/state", map[string]any{"operation": "session", "queue": orderFixture()[:2], "index": 1, "position": 2.5}))
	if len(legacy.Order) != 0 || !slices.Equal(queueOrder(legacy), []int{0, 1}) {
		t.Fatal("legacy client inherited an out-of-range old permutation")
	}
	t.Log("real session HTTP validation preserves bytes on rejection; duplicate entries/order/modes survive server restart; users isolated; legacy session clears stale order")
}

func TestPlayOrderPortableBackupUsesVisibleOrderAndRestoresModes(t *testing.T) {
	s := testServer(t, "")
	input := map[string]any{"operation": "session", "queue": orderFixture(), "order": []int{1, 3, 0, 2}, "index": 3, "position": 8.25, "settings": map[string]string{"shuffle": "true", "repeat": "all"}}
	unpack[State](t, request(t, s, "alice", "POST", "api/state", input))
	backup := request(t, s, "alice", "GET", "api/backup/export", nil)
	if backup.Code != 200 {
		t.Fatal(backup.Code, backup.Body.String())
	}
	reader, err := zip.NewReader(bytes.NewReader(backup.Body.Bytes()), int64(backup.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	f, err := reader.Open("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	var manifest devicebackup.Manifest
	if err = json.Unmarshal(b, &manifest); err != nil {
		t.Fatal(err)
	}
	q := manifest.Library.Queue
	if q == nil || len(q.Tracks) != 4 || q.Index != 1 || !q.Shuffled || q.Repeat != "all" || q.Position != 8250 || q.Tracks[0].Title != "A again" || q.Tracks[1].Title != "C" || q.Tracks[2].Title != "A" {
		t.Fatalf("portable order/index/modes differ: %+v", q)
	}
	staged := unpack[map[string]any](t, upload(t, s, "bob", "api/backup/upload", "owned-device.zip", backup.Body.Bytes()))
	unpack[map[string]any](t, request(t, s, "bob", "POST", "api/backup", map[string]any{"operation": "restore", "ticket": staged["ticket"], "sha256": staged["sha256"], "confirm": true}))
	state := unpack[State](t, request(t, s, "bob", "GET", "api/state", nil))
	if len(state.Queue) != 4 || !slices.Equal(state.Order, []int{0, 1, 2, 3}) || state.Index != 1 || state.Queue[state.Index].Name != "C" || state.Position != 8.25 || state.Settings["shuffle"] != "true" || state.Settings["repeat"] != "all" {
		t.Fatalf("restored visible queue differs: %+v", state)
	}
	t.Log("real ZIP export preserves visible order and duplicate entries; independent test-user restore keeps exact current track/position/shuffle/repeat")
}

func TestEmptyQueueBackupRestoreCanSetPlaybackModes(t *testing.T) {
	s := testServer(t, "")
	backup := request(t, s, "alice", "GET", "api/backup/export", nil)
	if backup.Code != 200 {
		t.Fatal(backup.Code, backup.Body.String())
	}
	staged := unpack[map[string]any](t, upload(t, s, "bob", "api/backup/upload", "empty-device.zip", backup.Body.Bytes()))
	unpack[map[string]any](t, request(t, s, "bob", "POST", "api/backup", map[string]any{"operation": "restore", "ticket": staged["ticket"], "sha256": staged["sha256"], "confirm": true}))
	state := unpack[State](t, request(t, s, "bob", "GET", "api/state", nil))
	if state.Index != -1 || len(state.Queue) != 0 {
		t.Fatalf("invalid empty restored session: %+v", state)
	}
	unpack[State](t, request(t, s, "bob", "POST", "api/state", map[string]any{"operation": "session", "queue": []music.Track{}, "order": []int{}, "index": state.Index, "position": 0, "settings": map[string]string{"shuffle": "true", "repeat": "one"}}))
}
