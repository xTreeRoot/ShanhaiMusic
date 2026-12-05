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

func TestBrowseTokenActualJSRestartAndValidation(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	installCatalogFixture(t, s, "alice", "1.0.0")
	state := catalogState(t, s, "alice")
	page := queueContinuation{Source: "catalog-owned", Context: state.SourceContexts["catalog-owned"], Method: "browse", Page: "next-token", Visited: []string{"root"}}
	input := map[string]any{"operation": "session", "queue": orderFixture(), "index": 2, "position": 4.25, "continuation": page}
	unpack[State](t, request(t, s, "alice", "POST", "api/state", input))
	result := unpack[music.Browse](t, rpc(t, s, "alice", map[string]any{"source": page.Source, "method": "browse", "page": page.Page, "context": page.Context}))
	if len(result.Sections) != 1 || result.Sections[0].MorePage != "last-token" || result.Sections[0].Tracks[0].ID != "page-item" {
		t.Fatal(result)
	}
	u, _ := s.user("alice")
	pristine, _ := os.ReadFile(filepath.Join(u.dir, "state.json"))
	s.Close()
	s = testServer(t, dir)
	restored := catalogState(t, s, "alice")
	if !reflect.DeepEqual(restored.Continuation, &page) || restored.Index != 2 || restored.Position != 4.25 {
		t.Fatal(restored)
	}
	after, _ := os.ReadFile(filepath.Join(u.dir, "state.json"))
	if !bytes.Equal(pristine, after) {
		t.Fatal("restart rewrote opaque token or source context")
	}
	bad := []queueContinuation{page, page, page, page, page, page, page}
	bad[0].Page = "root"
	bad[1].Visited = []string{"root", "root"}
	bad[2].Visited = nil
	bad[3].Page = strings.Repeat("x", 4097)
	bad[4].Offset = 1
	bad[5].ID = "wrong-variant"
	bad[6].Visited = []string{strings.Repeat("x", 4097)}
	for _, p := range bad {
		input["continuation"] = p
		res := request(t, s, "alice", "POST", "api/state", input)
		if res.Code != 400 {
			t.Fatal("invalid Browse cursor accepted", res.Code, p.Method)
		}
		raw, _ := os.ReadFile(filepath.Join(u.dir, "state.json"))
		if !bytes.Equal(raw, pristine) {
			t.Fatal("rejected cursor changed state")
		}
	}
	page.Visited = make([]string, 34)
	for i := range page.Visited {
		page.Visited[i] = strings.Repeat("x", 4094) + string(rune('a'+i))
	}
	input["continuation"] = page
	if res := request(t, s, "alice", "POST", "api/state", input); res.Code != 400 {
		t.Fatal("visited byte budget not enforced", res.Code)
	}
	unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": page.Source, "method": "signOut"}))
	assertCatalogConflict(t, rpc(t, s, "alice", map[string]any{"source": page.Source, "method": "browse", "page": "next-token", "context": page.Context}))
	if catalogState(t, s, "alice").Continuation != nil {
		t.Fatal("sign-out retained Browse token")
	}
	t.Log("actual ZIP/JS Browse next-token->last-token; exact token/visited/source context survive server restart; malformed/mixed/cyclic/oversize descriptors400 unchanged bytes; sign-out old token409")
}
func TestBrowseLatePageAfterAccountChange(t *testing.T) {
	s := testServer(t, "")
	installCatalogFixture(t, s, "alice", "1.0.0")
	state := catalogState(t, s, "alice")
	context := state.SourceContexts["catalog-owned"]
	u, _ := s.user("alice")
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- rpc(t, s, "alice", map[string]any{"source": "catalog-owned", "method": "browse", "page": "late-token", "context": context})
	}()
	started := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		raw, _ := os.ReadFile(filepath.Join(u.dir, "plugin-data", "catalog-owned", "storage.json"))
		var storage map[string]any
		_ = json.Unmarshal(raw, &storage)
		if storage["browseStarted"] == true {
			started = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !started {
		t.Fatal("actual JS did not start Browse")
	}
	unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": "catalog-owned", "method": "signOut"}))
	select {
	case res := <-done:
		assertCatalogConflict(t, res)
		if bytes.Contains(res.Body.Bytes(), []byte("page-item")) {
			t.Fatal("retired Browse page exposed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("actual JS did not finish")
	}
	t.Log("actual delayed Browse completes after sign-out:409 JSON/no old item returned")
}
