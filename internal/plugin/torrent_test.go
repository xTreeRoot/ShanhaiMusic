package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mygo-music/internal/music"
	"mygo-music/internal/torrent"
)

func TestUniversalTorrentPluginSearchFavoritesAndNativeMetadata(t *testing.T) {
	path, err := filepath.Abs("../../resources/darwin-arm64/bt-engine/mb-bt-engine")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Skip("native build required")
	}
	previous := torrent.EnginePath
	torrent.EnginePath = path
	defer func() { torrent.EnginePath = previous }()
	t.Setenv("MB_BT_TEST_OFFLINE", "1")
	p, err := Load("testdata/bittorrent", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	id := strings.Repeat("a", 40)
	result, err := p.Search("magnet:?xt=urn:btih:"+id+"&dn=LocalTest", "resources", 0)
	if err != nil || len(result.Tracks) != 1 {
		t.Fatalf("search: %+v %v", result, err)
	}
	if result.Tracks[0].ResourceURL == "" {
		t.Fatal("lost resource link")
	}
	if err := p.Like(id, true); err != nil {
		t.Fatal(err)
	}
	liked, err := p.Liked(0)
	if err != nil || len(liked.Tracks) != 1 {
		t.Fatalf("favorites: %+v %v", liked, err)
	}
	state, err := p.ResourceAction(id, "inspect")
	if err != nil || state.State != "metadata" || state.Downloaded != 0 {
		t.Fatalf("inspect: %+v %v", state, err)
	}
	state, err = p.ResourceAction(id, "pause")
	if err != nil || state.State != "paused" {
		t.Fatalf("pause: %+v %v", state, err)
	}
	payload := filepath.Join(state.SavePath, "preserved.bin")
	if err := os.WriteFile(payload, []byte("keep this download"), 0600); err != nil {
		t.Fatal(err)
	}
	removed, err := p.ResourceAction(id, "remove")
	if err != nil || removed.State != "removed" {
		t.Fatalf("remove: %+v %v", removed, err)
	}
	if bytes, err := os.ReadFile(payload); err != nil || string(bytes) != "keep this download" {
		t.Fatal("removing a task lost downloaded content")
	}
	downloads, err := p.ResourceLibrary(music.ResourceLibraryRequest{Action: "downloads"})
	if err != nil || len(downloads.Downloads) != 0 {
		t.Fatalf("removed task remains: %+v %v", downloads, err)
	}
}

func TestTorrentHostRequiresExplicitPermission(t *testing.T) {
	dir, data := write(t, `{"id":"test","permissions":{"network":["*"]}}`, `export async function suggest() { return await host.torrent({action:"list"}); }`)
	p, err := Load(dir, data)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := p.Suggest(""); err == nil {
		t.Fatal("network wildcard allowed local BT access")
	}
}

func TestTorrentHostUsesThePackagedEngine(t *testing.T) {
	path, err := filepath.Abs("../../resources/darwin-arm64/bt-engine/mb-bt-engine")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Skip("native engine is verified by the native build job")
	}
	old := torrent.EnginePath
	torrent.EnginePath = path
	defer func() { torrent.EnginePath = old }()
	t.Setenv("MB_BT_TEST_OFFLINE", "1")
	dir, data := write(t, `{"id":"test","permissions":{"torrent":true}}`, `export async function suggest() { return await host.torrent({action:"list"}); }`)
	p, err := Load(dir, data)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	values, err := p.Suggest("")
	if err != nil || len(values) != 0 {
		t.Fatalf("native list: %v, %v", values, err)
	}
}
