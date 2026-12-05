package nas

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mygo-music/internal/music"
	"testing"
)

func discoveryFixture(t *testing.T, version string, extra bool) []byte {
	t.Helper()
	sections := []map[string]any{{"id": "one", "title": "One", "page": "one"}, {"id": "two", "title": "Two", "page": "two"}, {"id": "hidden", "title": "Hidden", "page": "hidden", "defaultEnabled": false}}
	if extra {
		sections = append(sections, map[string]any{"id": "new", "title": "New section", "page": "new"})
	}
	manifest := map[string]any{"id": "discovery-contract-fixture", "name": "Discovery fixture", "version": version, "main": "index.js", "permissions": map[string]any{}, "discovery": sections}
	raw, _ := json.Marshal(manifest)
	js := `function called(id){const calls=host.storage.get('calls')||[];calls.push(id);host.storage.set('calls',calls)};export function home(){called('home');return {title:'Fixture home',sections:[{title:'Unfiltered',links:[{title:'Original',page:'one',imageUrl:'https://covers.example.test/home.png'}]}]}};export function browse({page}){called(page);return {sections:[{title:page,tracks:[{id:page,name:page,album:{imageUrl:'file://'+host.dir+'/cover-'+page+'.png'}}]}]}};export function account(){return {id:'contract-only',name:JSON.stringify(host.storage.get('calls')||[])}};`
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range map[string][]byte{"plugin.json": raw, "index.js": []byte(js)} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	var artwork bytes.Buffer
	image := image.NewRGBA(image.Rect(0, 0, 2, 2))
	image.Set(0, 0, color.RGBA{R: 80, G: 180, B: 120, A: 255})
	if err := png.Encode(&artwork, image); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two", "hidden", "new"} {
		w, err := z.Create("cover-" + name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(artwork.Bytes())
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func installDiscoveryFixture(t *testing.T, s *Server, version string, extra bool) {
	t.Helper()
	p := unpack[map[string]any](t, upload(t, s, "alice", "api/plugins/upload", "discovery.zip", discoveryFixture(t, version, extra)))
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": p["ticket"], "permissionsSHA256": p["permissionsSHA256"]}))
}
func discoveryInput(beforeOrder, draftOrder []string, before, draft map[string]bool) map[string]any {
	return map[string]any{"operation": "discovery", "id": "discovery-contract-fixture", "before": map[string]any{"order": beforeOrder, "enabled": before}, "draft": map[string]any{"order": draftOrder, "enabled": draft}}
}

// This probe uses only the pre-existing public request helpers, so the identical
// command can execute against baseline and rollback Go source overlays too.
func TestDiscoveryBehaviorProbe(t *testing.T) {
	s := testServer(t, "")
	installDiscoveryFixture(t, s, "1.0.0", false)
	before := map[string]bool{"one": true, "two": true, "hidden": false}
	after := map[string]bool{"one": false, "two": true, "hidden": false}
	w := request(t, s, "alice", "POST", "api/plugins", discoveryInput([]string{"one", "two", "hidden"}, []string{"two", "one", "hidden"}, before, after))
	page := unpack[music.Browse](t, rpc(t, s, "alice", map[string]any{"source": "discovery-contract-fixture", "method": "home"}))
	titles := []string{}
	for _, row := range page.Sections {
		titles = append(titles, row.Title)
	}
	fmt.Printf("DISCOVERY_CONFIG_HTTP=%d DISCOVERY_HOME=%v\n", w.Code, titles)
}
