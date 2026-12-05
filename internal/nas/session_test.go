package nas

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"mygo-music/internal/music"
)

func TestSessionCheckpointSequenceAndNewPageFence(t *testing.T) {
	s := testServer(t, "")
	q := orderFixture()
	write := sessionWrite{ID: "owned-page-a", Sequence: 1}
	input := map[string]any{"operation": "session", "queue": q, "order": []int{0, 1, 2, 3}, "index": 1, "position": 7, "write": write}
	state := unpack[State](t, request(t, s, "alice", "POST", "api/state", input))
	lease := state.SessionWrite
	if lease == nil || lease.ID != write.ID || lease.Sequence != 1 || !validCatalogContext(lease.Revision) {
		t.Fatal(state)
	}
	write.Sequence = 3
	progress := map[string]any{"operation": "sessionProgress", "write": write, "index": 1, "position": 13, "track": q[1]}
	state = unpack[State](t, request(t, s, "alice", "POST", "api/state", progress))
	if state.Position != 13 || len(state.Queue) != 4 {
		t.Fatal(state)
	}
	u, _ := s.user("alice")
	baseline, _ := os.ReadFile(filepath.Join(u.dir, "state.json"))
	write.Sequence = 2
	input["write"] = write
	input["position"] = 7
	unpack[State](t, request(t, s, "alice", "POST", "api/state", input))
	raw, _ := os.ReadFile(filepath.Join(u.dir, "state.json"))
	if !bytes.Equal(raw, baseline) {
		t.Fatal("late lower-sequence save overwrote checkpoint")
	}
	write.Sequence = 4
	progress["write"] = write
	progress["track"] = q[2]
	if result := request(t, s, "alice", "POST", "api/state", progress); result.Code != 409 {
		t.Fatal("progress updated wrong selected identity", result.Code)
	}
	raw, _ = os.ReadFile(filepath.Join(u.dir, "state.json"))
	if !bytes.Equal(raw, baseline) {
		t.Fatal("rejected identity changed sequence or state")
	}
	writeB := sessionWrite{ID: "owned-page-b", Base: lease.Revision, Sequence: 1}
	input["write"] = writeB
	input["position"] = 20
	state = unpack[State](t, request(t, s, "alice", "POST", "api/state", input))
	if state.SessionWrite.Revision == lease.Revision {
		t.Fatal("new page did not fence old writer")
	}
	baseline, _ = os.ReadFile(filepath.Join(u.dir, "state.json"))
	input["write"] = write
	input["position"] = 1
	if result := request(t, s, "alice", "POST", "api/state", input); result.Code != 409 {
		t.Fatal("old page reclaimed newer writer", result.Code)
	}
	raw, _ = os.ReadFile(filepath.Join(u.dir, "state.json"))
	if !bytes.Equal(raw, baseline) {
		t.Fatal("old page changed new session")
	}
	progress["write"] = sessionWrite{ID: writeB.ID, Sequence: 2, Base: lease.Revision}
	progress["track"] = q[1]
	progress["queue"] = q
	if result := request(t, s, "alice", "POST", "api/state", progress); result.Code != 400 {
		t.Fatal("compact progress replaced queue", result.Code)
	}
	for _, invalid := range []sessionWrite{{ID: "bad", Sequence: 1}, {ID: "owned-valid", Sequence: 0}, {ID: "owned-valid", Sequence: 1 << 53}, {ID: "owned-valid", Base: "bad", Sequence: 1}} {
		input["write"] = invalid
		if result := request(t, s, "alice", "POST", "api/state", input); result.Code != 400 {
			t.Fatal("invalid writer accepted", invalid, result.Code)
		}
	}
	t.Log("actual state HTTP full1/progress3/latefull2 keeps13s exactbytes; wrong identity409 no sequence mutation; new page claim fences old page; malformed/queue-changing progress rejected")
}
func TestSessionLargeQueueCompactProgressRestartAndSubjectIsolation(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	q := make([]music.Track, 2000)
	order := make([]int, 2000)
	for i := range q {
		q[i] = music.Track{Source: "owned", ID: string(rune(1000 + i)), Name: string(bytes.Repeat([]byte{'N'}, 200))}
		order[i] = i
	}
	write := sessionWrite{ID: "owned-large-page", Sequence: 1}
	initial := unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "session", "queue": q, "order": order, "index": 400, "position": 7, "write": write}))
	write.Sequence = 2
	progress := map[string]any{"operation": "sessionProgress", "index": 400, "position": 17.75, "track": music.Track{Source: q[400].Source, ID: q[400].ID}, "write": write}
	body, _ := json.Marshal(progress)
	if len(body) > 1024 {
		t.Fatal("compact checkpoint oversized", len(body))
	}
	unpack[State](t, request(t, s, "alice", "POST", "api/state", progress))
	s.Close()
	s = testServer(t, dir)
	restored := catalogState(t, s, "alice")
	if len(restored.Queue) != 2000 || restored.Index != 400 || restored.Position != 17.75 || restored.SessionWrite.ID != write.ID || restored.SessionWrite.Revision != initial.SessionWrite.Revision || restored.SessionWrite.Sequence != 2 {
		t.Fatal("checkpoint lost across server restart")
	}
	if result := request(t, s, "bob", "POST", "api/state", progress); result.Code != 409 {
		t.Fatal("checkpoint crossed subjects", result.Code)
	}
	t.Logf("actual2000entry queue compactHTTP%dB and17.75s survive server restart; subject boundary409", len(body))
}
func TestSessionConcurrentSequenceAlwaysKeepsNewest(t *testing.T) {
	s := testServer(t, "")
	q := orderFixture()
	unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "session", "queue": q, "index": 0, "position": 0, "write": sessionWrite{ID: "owned-concurrent", Sequence: 1}}))
	var group sync.WaitGroup
	for i := 2; i < 32; i++ {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			response := request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "sessionProgress", "index": 0, "position": i, "track": q[0], "write": sessionWrite{ID: "owned-concurrent", Sequence: uint64(i)}})
			if response.Code != 200 {
				t.Errorf("parallel checkpoint %d HTTP%d", i, response.Code)
			}
		}(i)
	}
	group.Wait()
	state := catalogState(t, s, "alice")
	if state.Position != 31 || state.SessionWrite.Sequence != 31 {
		t.Fatal("late checkpoint reset newer progress", state.Position, state.SessionWrite)
	}
	t.Log("30actual concurrent authenticated HTTP progress requests keep greatestsequence31/position31, independent of arrival order")
}
