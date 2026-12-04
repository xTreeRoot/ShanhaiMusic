package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/fusion"
	"mygo-music/internal/i18n"
	"mygo-music/internal/local"
)

func TestFusionLibraryOpensSavedListAndKeepsItsSource(t *testing.T) {
	a := newTestApp()
	before := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(before) })
	a.local = local.New(t.TempDir())
	if _, err := a.local.CreatePlaylist("Road Mix"); err != nil {
		t.Fatal(err)
	}
	doc := fusion.Empty()
	giveCover(a, "cover:road", coverImage(ui.Hex("#ddaa85"), ui.Hex("#375862")))
	doc.Playlists = append(doc.Playlists, fusion.Playlist{ID: "shared", Title: "沿海公路", Artwork: "cover:road",
		Tracks: []fusion.Track{
			{Ref: fusion.Ref{Source: "fake", ID: "1"}, Title: "Last Light", Artist: "Demo Artist", Artwork: "cover:road"},
			{Ref: fusion.Ref{Source: "fictional", ID: "2"}, Title: "Winter Pines", Artist: "Demo Artist", Kind: "video"},
		}})
	doc.Links = append(doc.Links, fusion.Link{Ref: fusion.Ref{Source: "fake", ID: "mine"}, Title: "Platform Mix"})
	a.fusion.doc = &doc
	tester := ui.NewTester(a.view, 1140, 850)
	settled(tester)
	if err := tester.Click(T("Library")); err != nil {
		t.Fatal(err)
	}
	settled(tester)
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "desktop-fusion-library.png", tester.Image())
	}
	if err := tester.Click("沿海公路"); err != nil {
		t.Fatal(err)
	}
	settled(tester)
	if a.route.page != pageFusion || a.route.id != "shared" {
		t.Fatalf("did not open saved list: %+v", a.route)
	}
	if _, ok := tester.Find(T("Add Tracks")); !ok {
		t.Fatal("playlist cover is missing its add action")
	}
	if _, ok := tester.Find("Last Light"); !ok {
		t.Fatal("stored source item is missing")
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "desktop-fusion-playlist.png", tester.Image())
	}
	if err := tester.Click(T("Videos")); err != nil {
		t.Fatal(err)
	}
	settled(tester)
	if _, ok := tester.Find("Last Light"); ok {
		t.Fatal("audio remained in the video filter")
	}
	if _, ok := tester.Find("Winter Pines"); !ok {
		t.Fatal("video missing from the filtered playlist")
	}
	if err := tester.Click(T("Back to Library")); err != nil {
		t.Fatal(err)
	}
	settled(tester)
	if a.route.page != pageFusion || a.route.id != "" {
		t.Fatalf("back did not return to the library: %+v", a.route)
	}
}
