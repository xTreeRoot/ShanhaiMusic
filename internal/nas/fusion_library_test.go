package nas

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"mygo-music/internal/fusion"
)

func installFusionListFixture(t *testing.T, s *Server) {
	t.Helper()
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	manifest, _ := z.Create("plugin.json")
	fmt.Fprint(manifest, `{"id":"fusion-list-fixture","name":"List fixture","version":"1.0.0","main":"index.js","permissions":{"network":[]}}`)
	script, _ := z.Create("index.js")
	fmt.Fprint(script, `
 export function playlists(){return [{id:'list',name:'Resolved playlist',mine:true}];}
 export function playlist({id,offset}){
   if(id==='broken')return {name:'Broken',tracks:[],more:true,nextOffset:4};
   return {id,name:'Resolved playlist',imageUrl:'https://public.example/cover.jpg',tracks:[{id:offset?'second':'first',name:offset?'Second':'First',artists:[{name:'Author'}]}],more:!offset,nextOffset:offset?0:17};
 }
 `)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	pending := unpack[map[string]any](t, upload(t, s, "alice", "api/plugins/upload", "fusion.zip", archive.Bytes()))
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
}

// The identical probe is used with baseline/modified/restored source overlays.
func TestFusionLibraryTransactionProbe(t *testing.T) {
	s := testServer(t, "")
	installFusionListFixture(t, s)
	list := fusion.Ref{Source: "fusion-list-fixture", ID: "list"}
	linked := unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "fusion", "fusion": fusion.Request{Operation: "link", Lists: []fusion.Ref{list}}}))
	merged := unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "fusion", "fusion": fusion.Request{Operation: "merge", Title: "Merged", Lists: []fusion.Ref{list}}}))
	fmt.Printf("LINKED=%d MERGED_TRACKS=%d\n", len(linked.Fusion.Links), len(merged.Fusion.Playlists[0].Tracks))
}

func TestFusionLibraryResolvePersistenceIsolationAndFailure(t *testing.T) {
	directory := t.TempDir()
	s := testServer(t, directory)
	installFusionListFixture(t, s)
	ref := fusion.Ref{Source: "fusion-list-fixture", ID: "list"}
	edit := func(operation string) State {
		return unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "fusion", "fusion": fusion.Request{Operation: operation, Title: "Merged", Lists: []fusion.Ref{ref}}}))
	}
	linked := edit("link")
	if len(linked.Fusion.Links) != 1 || linked.Fusion.Links[0].Title != "Resolved playlist" {
		t.Fatal(linked.Fusion)
	}
	linked = edit("link")
	if len(linked.Fusion.Links) != 1 {
		t.Fatal("duplicate association")
	}
	merged := edit("merge")
	tracks := merged.Fusion.Playlists[0].Tracks
	if len(tracks) != 2 || tracks[0].ID != "first" || tracks[1].ID != "second" || tracks[0].Source != ref.Source {
		t.Fatal(tracks)
	}
	bob := unpack[State](t, request(t, s, "bob", "GET", "api/state", nil))
	if len(bob.Fusion.Links) != 0 || len(bob.Fusion.Playlists) != 0 {
		t.Fatal("cross-user library")
	}
	u, _ := s.user("alice")
	name := filepath.Join(u.dir, "state.json")
	before, _ := os.ReadFile(name)
	invalids := []fusion.Request{
		{Operation: "merge", Title: "Bad", Lists: []fusion.Ref{{Source: ref.Source, ID: "broken"}}},
		{Operation: "link", Lists: []fusion.Ref{{Source: "local", ID: "forged", Device: "another-device"}}},
		{Operation: "link", Lists: []fusion.Ref{{Source: "missing", ID: "forged"}}},
	}
	for _, input := range invalids {
		w := request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "fusion", "fusion": input})
		if w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
		after, _ := os.ReadFile(name)
		if !bytes.Equal(before, after) {
			t.Fatal("failed resolve mutated library")
		}
	}
	s.Close()
	s = testServer(t, directory)
	restored := unpack[State](t, request(t, s, "alice", "GET", "api/state", nil))
	a, _ := json.Marshal(merged.Fusion)
	b, _ := json.Marshal(restored.Fusion)
	if !bytes.Equal(a, b) {
		t.Fatal("library did not persist")
	}
	unlinked := unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "fusion", "fusion": fusion.Request{Operation: "unlink", Lists: []fusion.Ref{ref}}}))
	if len(unlinked.Fusion.Links) != 0 || len(unlinked.Fusion.Playlists[0].Tracks) != 2 {
		t.Fatal("unlink removed merged content")
	}
}
