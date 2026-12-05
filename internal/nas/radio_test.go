package nas

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"mygo-music/internal/music"
)

func TestRadioFutureFeedActualJSRestartIsolationAndExit(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	installCatalogFixture(t, s, "alice", "1.0.0")
	state := catalogState(t, s, "alice")
	radio := queueContinuation{Source: "catalog-owned", Context: state.SourceContexts["catalog-owned"], Method: "stationNext", ID: "station", Label: "Owned station"}
	batch := unpack[[]music.Track](t, rpc(t, s, "alice", map[string]any{"source": radio.Source, "method": "stationNext", "id": radio.ID, "context": radio.Context}))
	if len(batch) != 2 || batch[0].Source != radio.Source {
		t.Fatal(batch)
	}
	input := map[string]any{"operation": "session", "queue": batch, "order": []int{0, 1}, "index": 0, "position": 7.5, "settings": map[string]string{"shuffle": "true", "repeat": "off"}, "continuation": radio}
	unpack[State](t, request(t, s, "alice", "POST", "api/state", input))
	u, _ := s.user("alice")
	before, _ := os.ReadFile(filepath.Join(u.dir, "state.json"))
	s.Close()
	s = testServer(t, dir)
	got := catalogState(t, s, "alice")
	if !reflect.DeepEqual(got.Continuation, &radio) || got.Position != 7.5 || got.Settings["shuffle"] != "true" || len(got.Queue) != 2 {
		t.Fatal("radio session lost", got)
	}
	after, _ := os.ReadFile(filepath.Join(u.dir, "state.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("restart rewrote radio context")
	}
	invalid := []queueContinuation{radio, radio, radio, radio, radio, radio}
	invalid[0].ID = ""
	invalid[1].ID = strings.Repeat("x", 4097)
	invalid[2].Label = strings.Repeat("文", 81)
	invalid[3].Offset = 1
	invalid[4].Page = "wrong-variant"
	invalid[5].Visited = []string{"root"}
	for _, bad := range invalid {
		input["continuation"] = bad
		if res := request(t, s, "alice", "POST", "api/state", input); res.Code != 400 {
			t.Fatal("invalid radio metadata accepted", res.Code)
		}
		after, _ = os.ReadFile(filepath.Join(u.dir, "state.json"))
		if !bytes.Equal(before, after) {
			t.Fatal("invalid radio changed state")
		}
	}
	installCatalogFixture(t, s, "bob", "1.0.0")
	assertCatalogConflict(t, rpc(t, s, "bob", map[string]any{"source": radio.Source, "method": "stationNext", "id": radio.ID, "context": radio.Context}))
	old := radio
	unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": radio.Source, "method": "signOut"}))
	assertCatalogConflict(t, rpc(t, s, "alice", map[string]any{"source": old.Source, "method": "stationNext", "id": old.ID, "context": old.Context}))
	got = catalogState(t, s, "alice")
	if got.Continuation != nil || len(got.Queue) != 2 || got.Position != 7.5 {
		t.Fatal("retiring radio lost loaded queue")
	}
	input["continuation"] = nil
	input["queue"] = batch[:1]
	input["order"] = []int{0}
	unpack[State](t, request(t, s, "alice", "POST", "api/state", input))
	got = catalogState(t, s, "alice")
	if got.Continuation != nil || len(got.Queue) != 1 {
		t.Fatal("exited radio persisted future feed")
	}
	t.Log("actual JS StationNext and source-bound radio metadata persist exact bytes across server restart; malformed fields400 unchanged state; cross-user/retired409; exit keeps current loaded entry/position")
}
func TestRadioLateStationAfterAccountChangeRejected(t *testing.T) {
	s := testServer(t, "")
	installCatalogFixture(t, s, "alice", "1.0.0")
	u, _ := s.user("alice")
	context := catalogState(t, s, "alice").SourceContexts["catalog-owned"]
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- rpc(t, s, "alice", map[string]any{"source": "catalog-owned", "method": "stationNext", "id": "late-station", "context": context})
	}()
	started := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		raw, _ := os.ReadFile(filepath.Join(u.dir, "plugin-data", "catalog-owned", "storage.json"))
		var value map[string]any
		_ = json.Unmarshal(raw, &value)
		if value["stationStarted"] == true {
			started = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !started {
		t.Fatal("actual station JS not entered")
	}
	unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": "catalog-owned", "method": "signOut"}))
	select {
	case result := <-done:
		assertCatalogConflict(t, result)
		if bytes.Contains(result.Body.Bytes(), []byte("radio-a")) {
			t.Fatal("old radio entry escaped")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("station did not finish")
	}
	t.Log("actual delayed StationNext after sign-out returns409 without retired-account entries")
}
func TestRadioBackupRestoresLoadedTracksNotFutureFeed(t *testing.T) {
	s := testServer(t, "")
	installCatalogFixture(t, s, "alice", "1.0.0")
	state := catalogState(t, s, "alice")
	radio := queueContinuation{Source: "catalog-owned", Context: state.SourceContexts["catalog-owned"], Method: "stationNext", ID: "station", Label: "Owned station"}
	unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "session", "queue": orderFixture(), "order": []int{0, 1, 2, 3}, "index": 1, "position": 3.25, "continuation": radio}))
	backup := request(t, s, "alice", "GET", "api/backup/export", nil)
	if backup.Code != 200 {
		t.Fatal(backup.Code, backup.Body.String())
	}
	stage := unpack[map[string]any](t, upload(t, s, "bob", "api/backup/upload", "radio.zip", backup.Body.Bytes()))
	unpack[map[string]any](t, request(t, s, "bob", "POST", "api/backup", map[string]any{"operation": "restore", "ticket": stage["ticket"], "sha256": stage["sha256"], "confirm": true}))
	restored := catalogState(t, s, "bob")
	if restored.Continuation != nil || len(restored.Queue) != 4 || restored.Index != 1 || restored.Position != 3.25 {
		t.Fatal("backup improperly migrated radio source context", restored)
	}
	t.Log("portable backup retains loaded radio tracks/index/position only; another subject cannot inherit the source/account feed context")
}
