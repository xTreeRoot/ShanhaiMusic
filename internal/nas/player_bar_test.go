package nas

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func installPlayerBarFixture(t *testing.T, s *Server, subject string) {
	t.Helper()
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	script := `export function isLiked({ids}){const likes=host.storage.get('likes')||{};return Object.fromEntries(ids.map(id=>[id,!!likes[id]]))};
export function like({id,on}){if(id==='refused')throw Error('owned refusal');const likes=host.storage.get('likes')||{};likes[id]=on;host.storage.set('likes',likes)};
export function likeEpisode(args){return like(args)};`
	script += `
export function home(){return {sections:[{title:'',tracks:[{id:'bar-song',name:'自有音频',duration:24000}]}]}};
export function stream(){return {url:'file://'+host.dir+'/owned.wav',type:'wav'}};`
	raw := wavBytes()
	wave := append(append([]byte(nil), raw[:44]...), bytes.Repeat(raw[44:], 24)...)
	binary.LittleEndian.PutUint32(wave[4:], uint32(len(wave)-8))
	binary.LittleEndian.PutUint32(wave[40:], uint32(len(wave)-44))
	for name, data := range map[string]string{"plugin.json": `{"id":"bar-owned","name":"Owned bar","version":"1.0.0","permissions":{"network":[]}}`, "index.js": script, "owned.wav": string(wave)} {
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
	pending := unpack[map[string]any](t, upload(t, s, subject, "api/plugins/upload", "owned.zip", buffer.Bytes()))
	unpack[map[string]any](t, request(t, s, subject, "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
}

func TestPlayerBarLikeExistingContextGuardAndPersistence(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	installPlayerBarFixture(t, s, "alice")
	state := catalogState(t, s, "alice")
	context := state.SourceContexts["bar-owned"]
	for _, method := range []string{"like", "likeEpisode"} {
		unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": "bar-owned", "context": context, "method": method, "id": method, "on": true}))
	}
	likes := unpack[map[string]bool](t, rpc(t, s, "alice", map[string]any{"source": "bar-owned", "context": context, "method": "isLiked", "ids": []string{"like", "likeEpisode"}}))
	if !likes["like"] || !likes["likeEpisode"] {
		t.Fatal(likes)
	}
	u, _ := s.user("alice")
	storage := filepath.Join(u.dir, "plugin-data", "bar-owned", "storage.json")
	before, err := os.ReadFile(storage)
	if err != nil {
		t.Fatal(err)
	}
	if out := rpc(t, s, "alice", map[string]any{"source": "bar-owned", "context": context, "method": "like", "id": "refused", "on": true}); out.Code != 400 {
		t.Fatal("source refusal lost", out.Code)
	}
	unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": "bar-owned", "method": "setSetting", "key": "changed-account", "value": "new"}))
	for _, method := range []string{"isLiked", "like", "likeEpisode"} {
		assertCatalogConflict(t, rpc(t, s, "alice", map[string]any{"source": "bar-owned", "context": context, "method": method, "id": "like", "ids": []string{"like"}, "on": false}))
	}
	after, _ := os.ReadFile(storage)
	if !bytes.Equal(before, after) {
		t.Fatal("refusal or stale context mutated private source likes")
	}
	if out := rpc(t, s, "bob", map[string]any{"source": "bar-owned", "method": "isLiked", "ids": []string{"like"}}); out.Code != 404 {
		t.Fatal("source crossed users", out.Code)
	}
	if request(t, s, "", "POST", "api/source", map[string]string{"source": "bar-owned", "method": "isLiked"}).Code != 401 {
		t.Fatal("anonymous source request allowed")
	}
	s.Close()
	s = testServer(t, dir)
	context = catalogState(t, s, "alice").SourceContexts["bar-owned"]
	likes = unpack[map[string]bool](t, rpc(t, s, "alice", map[string]any{"source": "bar-owned", "context": context, "method": "isLiked", "ids": []string{"like", "likeEpisode"}}))
	after, _ = os.ReadFile(storage)
	if !likes["like"] || !likes["likeEpisode"] || sha256.Sum256(before) != sha256.Sum256(after) {
		t.Fatal("restart lost source-owned likes")
	}
	t.Log("real ZIP/JS isLiked/like/likeEpisode context guard, stale409/refusal400 unchanged storage, user404/anon401, restart exact storage")
}

func TestPlayerBarContextTransactionProbe(t *testing.T) {
	s := testServer(t, "")
	installPlayerBarFixture(t, s, "alice")
	context := catalogState(t, s, "alice").SourceContexts["bar-owned"]
	out := rpc(t, s, "alice", map[string]any{"source": "bar-owned", "context": context, "method": "isLiked", "ids": []string{"like"}})
	fmt.Printf("SOURCE_LIKE_CONTEXT_HTTP=%d\n", out.Code)
	if out.Code != 400 && out.Code != 200 {
		t.Fatal(out.Code, out.Body.String())
	}
}
