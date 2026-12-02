package plugin

import (
	"mygo-music/internal/music"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestResourceStreamIsConfinedToTheOwningPlugin(t *testing.T) {
	root := t.TempDir()
	p := &Plugin{data: root, manifest: Manifest{Permissions: Permissions{Torrent: true}}}
	downloads := filepath.Join(root, "torrent", "downloads")
	if err := os.MkdirAll(downloads, 0700); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(downloads, "song with spaces.flac")
	outside := filepath.Join(root, "account.json")
	for _, path := range []string{inside, outside} {
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	address := func(path string) string { return (&url.URL{Scheme: "file", Path: path}).String() }
	if err := p.authorizeResourceStream(address(inside)); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(downloads, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{address(outside), address(link), address(downloads), "file://remote" + inside, address(inside) + "?token=x", "data:text/plain,x"} {
		if err := p.authorizeResourceStream(input); err == nil {
			t.Errorf("allowed %s", input)
		}
	}
	p.manifest.Permissions.Torrent = false
	if err := p.authorizeResourceStream(address(inside)); err == nil {
		t.Fatal("local playback without download permission")
	}
	if err := p.authorizeResourceStream("https://media.example/master.m3u8"); err != nil {
		t.Fatal(err)
	}
}

func TestResourceLibraryStampsEveryPlayableReference(t *testing.T) {
	p := load(t, plain, `export function resourceLibrary() {
 const track={id:"file",name:"Example",source:"forged",resourceParentId:"parent"};
 return {favorites:[track],folders:[{id:"folder",name:"Folder",resources:[track]}],playbackHistory:[{id:"history",track}],playable:track,queue:[track],searchResult:{tracks:[track]},downloads:[{resource:track,state:{}}]};
 }`)
	result, err := p.ResourceLibrary(music.ResourceLibraryRequest{})
	if err != nil {
		t.Fatal(err)
	}
	tracks := []music.Track{result.Favorites[0], result.Folders[0].Resources[0], result.PlaybackHistory[0].Track, *result.Playable, result.Queue[0], result.SearchResult.Tracks[0], result.Downloads[0].Resource}
	for _, track := range tracks {
		if track.Source != p.Info().ID {
			t.Errorf("forged source survived: %+v", track)
		}
	}
}
