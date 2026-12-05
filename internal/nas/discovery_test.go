package nas

import (
	"bytes"
	"context"
	"encoding/json"
	"mygo-music/internal/music"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDiscoveryVisibilityOrderPersistenceAndNoHiddenArtwork(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	installDiscoveryFixture(t, s, "1.0.0", false)
	id := "discovery-contract-fixture"
	readCalls := func() []string {
		t.Helper()
		account := unpack[music.Account](t, rpc(t, s, "alice", map[string]any{"source": id, "method": "account"}))
		var calls []string
		if err := json.Unmarshal([]byte(account.Name), &calls); err != nil {
			t.Fatal(err)
		}
		return calls
	}
	home := func() music.Browse {
		t.Helper()
		return unpack[music.Browse](t, rpc(t, s, "alice", map[string]any{"source": id, "method": "home"}))
	}
	// Bootstrap and editor metadata must never discover columns by executing home.
	boot := request(t, s, "alice", "GET", "api/bootstrap", nil)
	if boot.Code != 200 {
		t.Fatal(boot.Body.String())
	}
	if calls := readCalls(); len(calls) != 0 {
		t.Fatal("metadata executed source:", calls)
	}
	first := home()
	if len(first.Sections) != 2 || first.Sections[0].Title != "One" || first.Sections[1].Title != "Two" {
		t.Fatalf("defaults: %+v", first)
	}
	if got := readCalls(); !slices.Equal(got, []string{"one", "two"}) {
		t.Fatalf("default calls %v", got)
	}
	u, _ := s.user("alice")
	known := map[string]bool{}
	for key := range u.grants {
		known[key] = true
	}
	before := map[string]bool{"one": true, "two": true, "hidden": false}
	draft := map[string]bool{"one": false, "two": true, "hidden": false}
	save := func(order []string, before, draft map[string]bool) {
		t.Helper()
		unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", discoveryInput([]string{"one", "two", "hidden"}, order, before, draft)))
	}
	save([]string{"two", "one", "hidden"}, before, draft)
	changed := home()
	if len(changed.Sections) != 1 || changed.Sections[0].Title != "Two" {
		t.Fatalf("disabled/reordered page %+v", changed)
	}
	if got := readCalls(); !slices.Equal(got, []string{"one", "two", "two"}) {
		t.Fatalf("disabled route executed: %v", got)
	}
	raw, _ := json.Marshal(changed)
	if bytes.Contains(raw, []byte("one.png")) || bytes.Contains(raw, []byte("hidden.png")) {
		t.Fatalf("disabled cover escaped to browser: %s", raw)
	}
	added := 0
	for key, grant := range u.grants {
		if known[key] {
			continue
		}
		added++
		if strings.Contains(grant.address, "one.png") || strings.Contains(grant.address, "hidden.png") {
			t.Fatalf("disabled artwork grant created: %+v", grant)
		}
	}
	if added != 1 {
		t.Fatalf("expected exactly one enabled artwork grant, got %d", added)
	}
	s.Close()
	s = testServer(t, dir)
	afterRestart := home()
	if len(afterRestart.Sections) != 1 || afterRestart.Sections[0].Title != "Two" {
		t.Fatal("preferences lost after restart")
	}
	installDiscoveryFixture(t, s, "1.0.1", true)
	afterUpgrade := home()
	if len(afterUpgrade.Sections) != 1 || afterUpgrade.Sections[0].Title != "Two" {
		t.Fatal("upgrade silently enabled new section")
	}
	if got := readCalls(); slices.Contains(got, "new") || slices.Contains(got, "hidden") || slices.Contains(got, "home") {
		t.Fatalf("forbidden independent route called: %v", got)
	}
	// Current defaults can explicitly enable the newly declared section.
	beforeNew := map[string]bool{"one": false, "two": true, "hidden": false, "new": false}
	defaults := map[string]bool{"one": true, "two": true, "hidden": false, "new": true}
	input := discoveryInput([]string{"two", "one", "hidden", "new"}, []string{"one", "two", "hidden", "new"}, beforeNew, defaults)
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", input))
	restored := home()
	if len(restored.Sections) != 3 {
		t.Fatalf("restore defaults lost new section: %+v", restored)
	}
	// Another user's independently installed same source starts with its own defaults.
	p := unpack[map[string]any](t, upload(t, s, "bob", "api/plugins/upload", "d.zip", discoveryFixture(t, "1.0.0", false)))
	unpack[map[string]any](t, request(t, s, "bob", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": p["ticket"], "permissionsSHA256": p["permissionsSHA256"]}))
	bob := unpack[music.Browse](t, rpc(t, s, "bob", map[string]any{"source": id, "method": "home"}))
	if len(bob.Sections) != 2 || bob.Sections[0].Title != "One" {
		t.Fatal("preferences crossed users")
	}
	t.Log("metadata performs no source calls; disabled routes and covers excluded; order and selection survive restart/upgrade; new routes remain off until explicitly restored; users isolated")
}

func TestDiscoveryThreeWayDraftDoesNotEraseAnotherEditorsChanges(t *testing.T) {
	s := testServer(t, "")
	installDiscoveryFixture(t, s, "1.0.0", false)
	initial := map[string]bool{"one": true, "two": true, "hidden": false}
	editorA := map[string]bool{"one": false, "two": true, "hidden": false}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", discoveryInput([]string{"one", "two", "hidden"}, []string{"one", "two", "hidden"}, initial, editorA)))
	// B opened before A saved, but only reorders: its untouched enabled=true for
	// one must not overwrite A's real toggle.
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", discoveryInput([]string{"one", "two", "hidden"}, []string{"two", "one", "hidden"}, initial, initial)))
	page := unpack[music.Browse](t, rpc(t, s, "alice", map[string]any{"source": "discovery-contract-fixture", "method": "home"}))
	if len(page.Sections) != 1 || page.Sections[0].Title != "Two" {
		t.Fatal("stale draft erased a newer selection")
	}
	bad := discoveryInput([]string{"one", "two", "hidden"}, []string{"one", "one", "hidden"}, initial, initial)
	if w := request(t, s, "alice", "POST", "api/plugins", bad); w.Code != 400 {
		t.Fatalf("duplicate order accepted %d", w.Code)
	}
	bad = discoveryInput([]string{"forged"}, []string{"forged"}, map[string]bool{"forged": true}, map[string]bool{"forged": true})
	if w := request(t, s, "alice", "POST", "api/plugins", bad); w.Code != 400 {
		t.Fatalf("undeclared route accepted %d", w.Code)
	}
	t.Log("desktop Document.Edit preserves concurrent untouched choices and rejects malformed/undeclared section requests")
}

func TestDiscoveryCanceledLoadMakesNoCallsAndCorruptionDoesNotReset(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	installDiscoveryFixture(t, s, "1.0.0", false)
	u, _ := s.user("alice")
	src := u.plugins["discovery-contract-fixture"]
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := loadDiscovery(ctx, src, u.discoverySelection(src)); err != context.Canceled {
		t.Fatalf("canceled discovery got %v", err)
	}
	account := unpack[music.Account](t, rpc(t, s, "alice", map[string]any{"source": src.Info().ID, "method": "account"}))
	if account.Name != "[]" {
		t.Fatal("canceled load executed a section")
	}
	primary := filepath.Join(u.dir, "discovery-preferences", "preferences.json")
	recovery := filepath.Join(u.dir, "discovery-preferences", "recovery", "preferences.json")
	original, err := os.ReadFile(primary)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err := os.WriteFile(primary, []byte("corrupt-primary"), 0600); err != nil {
		t.Fatal(err)
	}
	s = testServer(t, dir)
	if w := request(t, s, "alice", "GET", "api/bootstrap", nil); w.Code != 200 {
		t.Fatalf("recovery failed: %d", w.Code)
	}
	repaired, _ := os.ReadFile(primary)
	if !bytes.Equal(repaired, original) {
		t.Fatal("valid recovery was not restored exactly")
	}
	s.Close()
	if err := os.WriteFile(primary, []byte("corrupt-primary"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recovery, []byte("corrupt-recovery"), 0600); err != nil {
		t.Fatal(err)
	}
	s = testServer(t, dir)
	if w := request(t, s, "alice", "GET", "api/bootstrap", nil); w.Code != 500 {
		t.Fatalf("corrupted documents silently reset: %d", w.Code)
	}
	raw, _ := os.ReadFile(primary)
	if string(raw) != "corrupt-primary" {
		t.Fatal("corrupt original overwritten")
	}
	t.Log("canceled loads do not call source; one valid snapshot recovers exact bytes; two corrupt snapshots fail closed without reset")
}
