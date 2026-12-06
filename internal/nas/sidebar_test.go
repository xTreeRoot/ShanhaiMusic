package nas

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"mygo-music/internal/music"
)

func TestSidebarOrderPersistsAndSeparatesSourceAccountUserAndSection(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	install := func(subject, id string) {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for name, body := range map[string]string{"plugin.json": fmt.Sprintf(`{"id":%q,"name":"Owned sidebar","main":"index.js","settings":[{"key":"account","label":"Account","type":"string"}]}`, id), "index.js": `export function account(){return {id:host.setting('account')||'one'}}; export function playlists(){return [{id:'a',name:'A',mine:true},{id:'b',name:'B',mine:true},{id:'c',name:'C',mine:true},{id:'saved-a',name:'Saved A'},{id:'saved-b',name:'Saved B'}]}; export function renamePlaylist(){throw Error('sorting must not edit platform lists')}`} {
			f, _ := z.Create(name)
			fmt.Fprint(f, body)
		}
		z.Close()
		p := unpack[map[string]any](t, upload(t, s, subject, "api/plugins/upload", "owned.zip", b.Bytes()))
		unpack[map[string]any](t, request(t, s, subject, "POST", "api/plugins", map[string]any{"operation": "install", "ticket": p["ticket"], "permissionsSHA256": p["permissionsSHA256"]}))
	}
	install("alice", "sidebar-one")
	install("alice", "sidebar-two")
	install("bob", "sidebar-one")
	context := func(user, source string) string { u, _ := s.user(user); return u.snapshot().SourceContexts[source] }
	read := func(user, source string) string {
		lists := unpack[[]music.Playlist](t, rpc(t, s, user, map[string]any{"source": source, "method": "playlists", "context": context(user, source)}))
		ids := []string{}
		for _, list := range lists {
			ids = append(ids, list.ID)
		}
		return strings.Join(ids, ",")
	}
	move := func(user, source, id, target string) {
		unpack[map[string]bool](t, rpc(t, s, user, map[string]any{"source": source, "method": "sidebarPlaylistMove", "context": context(user, source), "id": id, "target": target}))
	}
	if read("alice", "sidebar-one") != "a,b,c,saved-a,saved-b" {
		t.Fatal("initial order")
	}
	move("alice", "sidebar-one", "c", "a")
	move("alice", "sidebar-one", "saved-b", "saved-a")
	if read("alice", "sidebar-one") != "c,a,b,saved-b,saved-a" {
		t.Fatal("move failed")
	}
	for _, pair := range [][2]string{{"alice", "sidebar-two"}, {"bob", "sidebar-one"}} {
		if read(pair[0], pair[1]) != "a,b,c,saved-a,saved-b" {
			t.Fatal("source/user isolation failed")
		}
	}
	for _, target := range []string{"unknown", "saved-a"} {
		if w := rpc(t, s, "alice", map[string]any{"source": "sidebar-one", "method": "sidebarPlaylistMove", "context": context("alice", "sidebar-one"), "id": "a", "target": target}); w.Code == 200 {
			t.Fatal("cross-section/unknown move accepted")
		}
	}
	old := context("alice", "sidebar-one")
	unpack[map[string]bool](t, rpc(t, s, "alice", map[string]any{"source": "sidebar-one", "method": "setSetting", "key": "account", "value": "two"}))
	if w := rpc(t, s, "alice", map[string]any{"source": "sidebar-one", "method": "sidebarPlaylistMove", "context": old, "id": "a", "target": "b"}); w.Code != 409 {
		t.Fatal("stale account write accepted", w.Code)
	}
	if read("alice", "sidebar-one") != "a,b,c,saved-a,saved-b" {
		t.Fatal("new account inherited previous order")
	}
	move("alice", "sidebar-one", "b", "a")
	unpack[map[string]bool](t, rpc(t, s, "alice", map[string]any{"source": "sidebar-one", "method": "setSetting", "key": "account", "value": "one"}))
	if read("alice", "sidebar-one") != "c,a,b,saved-b,saved-a" {
		t.Fatal("account order lost")
	}
	s.Close()
	s = testServer(t, dir)
	if read("alice", "sidebar-one") != "c,a,b,saved-b,saved-a" {
		t.Fatal("order did not survive real server/VM restart")
	}
	t.Log("real ZIP/JS: mine/saved/source/account/user isolation, stale409, refresh and new server/VM restart all preserved local sidebar order")
}
