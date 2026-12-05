package nas

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"mygo-music/internal/music"
)

func installCatalogFixture(t *testing.T, s *Server, subject, version string) {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	script := `export function home(){return {sections:[]}};export function account(){return {id:host.storage.get('who')||'owner-a',name:String(host.storage.get('reads')||0)}};
 export async function search({query,offset=0}){host.storage.set('reads',(host.storage.get('reads')||0)+1);if(query==='late'){host.storage.set('started',true);await new Promise(r=>setTimeout(r,250))};return {tracks:[{id:'item-'+offset,name:'Owned '+offset}],more:offset<1400,nextOffset:offset<1400?1400:0}};
 export function stations(){return[{id:'station',name:'Owned station'}]};export async function stationNext({id}){host.storage.set('stationCalls',(host.storage.get('stationCalls')||0)+1);if(id==='late-station'){host.storage.set('stationStarted',true);await new Promise(r=>setTimeout(r,250))};return[{id:'radio-a',name:'Owned radio A'},{id:'radio-b',name:'Owned radio B'}]};
 export async function browse({page}){const pages=host.storage.get('pages')||[];pages.push(page);host.storage.set('pages',pages);if(page==='late-token'){host.storage.set('browseStarted',true);await new Promise(r=>setTimeout(r,250))};return {title:'Owned page',sections:[{tracks:[{id:'page-item',name:'Owned item'}],morePage:page==='next-token'?'last-token':''}]}};
 export function liked({offset=0}){return search({offset})};export function playlist({id,offset=0}){return search({offset})};export function artist({id,offset=0}){return search({offset})};export function show({id,offset=0}){return {episodes:[{id:'episode-'+offset,name:'Owned episode'}],more:false}};
 export async function signIn(){await new Promise(r=>setTimeout(r,100));host.storage.set('who','owner-b');return account()};export function signOut(){host.storage.set('who','signed-out')};`
	for name, data := range map[string]string{"plugin.json": fmt.Sprintf(`{"id":"catalog-owned","name":"Owned catalog","version":%q,"permissions":{"network":[]},"settings":[{"key":"greeting","label":"Greeting"}]}`, version), "index.js": script} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	pending := unpack[map[string]any](t, upload(t, s, subject, "api/plugins/upload", "owned.zip", b.Bytes()))
	unpack[map[string]any](t, request(t, s, subject, "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
}
func catalogState(t *testing.T, s *Server, subject string) State {
	t.Helper()
	return unpack[State](t, request(t, s, subject, "GET", "api/state", nil))
}
func catalogSession(t *testing.T, s *Server, subject string) queueContinuation {
	t.Helper()
	state := catalogState(t, s, subject)
	p := queueContinuation{Source: "catalog-owned", Context: state.SourceContexts["catalog-owned"], Method: "search", Query: "original", Kind: music.SearchTracks, Offset: 990}
	unpack[State](t, request(t, s, subject, "POST", "api/state", map[string]any{"operation": "session", "queue": []music.Track{{Source: p.Source, ID: "a", Name: "A"}, {Source: p.Source, ID: "b", Name: "B"}, {Source: p.Source, ID: "c", Name: "C"}}, "order": []int{2, 0, 1}, "index": 0, "position": 6.5, "continuation": p}))
	return p
}
func guardedCatalog(t *testing.T, s *Server, subject string, p queueContinuation) *httptest.ResponseRecorder {
	t.Helper()
	return rpc(t, s, subject, map[string]any{"source": p.Source, "method": p.Method, "query": p.Query, "kind": p.Kind, "offset": p.Offset, "context": p.Context})
}
func assertCatalogConflict(t *testing.T, result *httptest.ResponseRecorder) {
	t.Helper()
	if result.Code != 409 || !strings.HasPrefix(result.Header().Get("Content-Type"), "application/json") {
		t.Fatal(result.Code, result.Header(), result.Body.String())
	}
	var body map[string]string
	if json.Unmarshal(result.Body.Bytes(), &body) != nil || body["code"] != "catalog_context_changed" {
		t.Fatal(result.Body.String())
	}
}

func TestCatalogContinuationActualJSRestartValidationAndIsolation(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	installCatalogFixture(t, s, "alice", "1.0.0")
	p := catalogSession(t, s, "alice")
	result := unpack[music.SearchResult](t, guardedCatalog(t, s, "alice", p))
	if len(result.Tracks) != 1 || result.Tracks[0].ID != "item-990" {
		t.Fatal(result)
	}
	u, _ := s.user("alice")
	before, _ := os.ReadFile(filepath.Join(u.dir, "state.json"))
	s.Close()
	s = testServer(t, dir)
	state := catalogState(t, s, "alice")
	if state.Continuation == nil || !reflect.DeepEqual(*state.Continuation, p) || state.Position != 6.5 || !reflect.DeepEqual(state.Order, []int{2, 0, 1}) {
		t.Fatal(state)
	}
	after, _ := os.ReadFile(filepath.Join(u.dir, "state.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("server restart regenerated valid source contexts")
	}
	bad := []queueContinuation{p, p, p, p, p, p, p, p}
	bad[0].Offset = -1
	bad[1].Offset = 10000001
	bad[2].Method = "setSetting"
	bad[3].Context = "bad"
	bad[4].ID = strings.Repeat("i", 4097)
	bad[5].Query = strings.Repeat("q", 8193)
	bad[6].Method = "playlist"
	bad[7].Kind = "invented"
	for _, page := range bad {
		res := request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "session", "queue": state.Queue, "index": state.Index, "continuation": page})
		if res.Code != 400 {
			t.Fatal("invalid descriptor accepted", page.Method, res.Code)
		}
		after, _ = os.ReadFile(filepath.Join(u.dir, "state.json"))
		if !bytes.Equal(before, after) {
			t.Fatal("invalid descriptor modified session bytes")
		}
	}
	installCatalogFixture(t, s, "bob", "1.0.0")
	if catalogState(t, s, "bob").SourceContexts[p.Source] == p.Context {
		t.Fatal("source contexts crossed subjects")
	}
	assertCatalogConflict(t, guardedCatalog(t, s, "bob", p))
	res := request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "session", "queue": state.Queue, "index": state.Index, "continuation": map[string]any{"source": p.Source, "context": p.Context, "method": "search", "offset": 990, "cookie": "owned-not-real"}})
	if res.Code != 400 {
		t.Fatal("unknown private descriptor field accepted")
	}
	unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "session", "queue": state.Queue, "index": state.Index, "position": 6.5}))
	if catalogState(t, s, "alice").Continuation != nil {
		t.Fatal("legacy session retained old cursor")
	}
	t.Log("actual ZIP/JS cursor990; server restart preserves exact state bytes; malformed/private descriptors400; cross-user revision409; legacy request clears cursor")
}

func TestCatalogContinuationLifecycleAndBackupInvalidation(t *testing.T) {
	s := testServer(t, "")
	installCatalogFixture(t, s, "alice", "1.0.0")
	p := catalogSession(t, s, "alice")
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "name", "id": p.Source, "name": "Local alias"}))
	if catalogState(t, s, "alice").SourceContexts[p.Source] != p.Context {
		t.Fatal("cosmetic name change retired collection")
	}
	actions := []func(){
		func() {
			unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": p.Source, "method": "setSetting", "key": "greeting", "value": "new"}))
		},
		func() {
			unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": p.Source, "method": "signOut"}))
		},
		func() {
			unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": p.Source, "enabled": false}))
			unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": p.Source, "enabled": true}))
		},
		func() { installCatalogFixture(t, s, "alice", "1.0.1") },
		func() {
			unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "remove", "id": p.Source}))
			installCatalogFixture(t, s, "alice", "1.0.1")
		},
	}
	for _, action := range actions {
		old := p
		action()
		state := catalogState(t, s, "alice")
		if state.Continuation != nil || state.SourceContexts[p.Source] == old.Context {
			t.Fatal("lifecycle retained old continuation")
		}
		account := unpack[music.Account](t, rpc(t, s, "alice", map[string]any{"source": p.Source, "method": "account"}))
		assertCatalogConflict(t, guardedCatalog(t, s, "alice", old))
		after := unpack[music.Account](t, rpc(t, s, "alice", map[string]any{"source": p.Source, "method": "account"}))
		if account.Name != after.Name {
			t.Fatal("stale cursor executed JS")
		}
		p = catalogSession(t, s, "alice")
	}
	old := p
	pending := unpack[map[string]string](t, request(t, s, "alice", "POST", "api/signin", map[string]any{"source": p.Source}))
	during := catalogState(t, s, "alice").SourceContexts[p.Source]
	if during == old.Context {
		t.Fatal("sign-in start did not retire prior account cursor")
	}
	duringPage := old
	duringPage.Context = during
	assertCatalogConflict(t, guardedCatalog(t, s, "alice", duringPage))
	deadline := time.Now().Add(5 * time.Second)
	done := false
	for time.Now().Before(deadline) {
		status := unpack[signIn](t, request(t, s, "alice", "GET", "api/signin?source="+p.Source+"&id="+pending["id"], nil))
		if status.Status == "complete" {
			done = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !done || catalogState(t, s, "alice").SourceContexts[p.Source] == during {
		t.Fatal("completed sign-in revision not persisted")
	}
	p = catalogSession(t, s, "alice")
	backup := request(t, s, "alice", "GET", "api/backup/export", nil)
	if backup.Code != 200 {
		t.Fatal(backup.Code, backup.Body.String())
	}
	staged := unpack[map[string]any](t, upload(t, s, "alice", "api/backup/upload", "own.zip", backup.Body.Bytes()))
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/backup", map[string]any{"operation": "restore", "ticket": staged["ticket"], "sha256": staged["sha256"], "confirm": true}))
	state := catalogState(t, s, "alice")
	if state.Continuation != nil || state.SourceContexts[p.Source] == p.Context || len(state.Queue) != 3 || state.Position != 6.5 {
		t.Fatal("restore retained old cursor or lost queue", state)
	}
	assertCatalogConflict(t, guardedCatalog(t, s, "alice", p))
	t.Log("settings/sign-out/disable-enable/upgrade/remove-reinstall/sign-in start+complete/realZIP restore retire exact source context; name does not; loaded queue preserved; stale RPC does not execute JS")
}

func TestCatalogLateJSResponseAfterAccountChangeIsRejected(t *testing.T) {
	s := testServer(t, "")
	installCatalogFixture(t, s, "alice", "1.0.0")
	p := catalogSession(t, s, "alice")
	p.Query = "late"
	u, _ := s.user("alice")
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- guardedCatalog(t, s, "alice", p) }()
	started := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		raw, _ := os.ReadFile(filepath.Join(u.dir, "plugin-data", p.Source, "storage.json"))
		var store map[string]any
		_ = json.Unmarshal(raw, &store)
		if store["started"] == true {
			started = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !started {
		t.Fatal("real JS did not enter delayed page")
	}
	unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": p.Source, "method": "signOut"}))
	select {
	case result := <-done:
		assertCatalogConflict(t, result)
		if bytes.Contains(result.Body.Bytes(), []byte("item-990")) {
			t.Fatal("old page escaped")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("page did not finish")
	}
	t.Log("real JS started page before sign-out; actual delayed reply after account mutation is409, no old tracks exposed")
}
