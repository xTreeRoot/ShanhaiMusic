package app

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
)

type resourceLibraryFixture struct {
	*fakeSource
	mu       sync.Mutex
	snapshot music.ResourceLibrary
	removed  []music.ResourcePlayback
}

func (s *resourceLibraryFixture) ResourceLibrary(request music.ResourceLibraryRequest) (*music.ResourceLibrary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := s.snapshot
	switch request.Action {
	case "search":
		result.SearchResult = &music.SearchResult{Tracks: []music.Track{{ID: "resource", Name: "Example resource", Source: s.Info().ID, ResourceType: "mixed", ResourceURL: "magnet:?xt=urn:btih:1111111111111111111111111111111111111111"}}, Total: 1}
	case "clearPlaybackHistory":
		s.removed = s.snapshot.PlaybackHistory
		s.snapshot.PlaybackHistory = nil
		s.snapshot.UndoAvailable = true
		result = s.snapshot
	case "undo":
		s.snapshot.PlaybackHistory = s.removed
		s.snapshot.UndoAvailable = false
		result = s.snapshot
	}
	return &result, nil
}
func (s *resourceLibraryFixture) ResourceAction(id, action string) (*music.ResourceState, error) {
	return &music.ResourceState{ID: id, State: "ready", Transport: "torrent", Files: []music.ResourceFile{{Index: 0, Name: "Unfinished video.mkv", Size: 100, MediaType: "video"}}}, nil
}
func resourceTestApp() (*app, *library) {
	a := newTestApp()
	source := &resourceLibraryFixture{fakeSource: newFakeSource("resource-fixture"), snapshot: music.ResourceLibrary{
		SearchHistory:   []music.ResourceSearchHistory{{ID: "history", Query: "Old keyword", Label: "Old keyword"}},
		PlaybackHistory: []music.ResourcePlayback{{ID: "file", ResourceID: "resource", FileIndex: 0, Track: music.Track{ID: "file", Name: "Watched video", Source: "resource-fixture"}, MediaType: "video", Position: 42000, Duration: 90000, UpdatedAt: 1796200000000}},
	}}
	lib := newLibrary(source)
	lib.started = true
	lib.resourceHub.loaded = true
	lib.resourceHub.snapshot = source.snapshot
	a.libs = []*library{lib}
	a.library = lib
	a.route = route{page: pageHome, src: lib.id}
	return a, lib
}
func TestResourceLibraryRequiresItsOptionalInterface(t *testing.T) {
	if probeCaps(newFakeSource("legacy"))["resourceLibrary"] {
		t.Fatal("a legacy source was routed into an unsupported resource workspace")
	}
	a, _ := resourceTestApp()
	if !probeCaps(a.library.src)["resourceLibrary"] {
		t.Fatal("a resource source lost its workspace")
	}
}
func TestResourceLibrarySearchRetainsContextInFileDetails(t *testing.T) {
	a, lib := resourceTestApp()
	ch := posts(a)
	tt := ui.NewTester(a.view, 1400, 900)
	settled(tt)
	if err := tt.Click("Old keyword"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return lib.resourceHub.result != nil })
	settled(tt)
	if err := tt.Click("Example resource"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return lib.resources["resource"] != nil && lib.resources["resource"].state != nil })
	settled(tt)
	if lib.resourceHub.query != "Old keyword" || lib.resourceHub.tab != 0 || a.route.page != pageHome {
		t.Fatal("opening details discarded the search context")
	}
	if !tt.HasText("Unfinished video.mkv") || !tt.HasText("Download this file before playing") {
		t.Fatal("an incomplete media file was not explained")
	}
	if a.pl.Current() != nil {
		t.Fatal("inspecting incomplete files started playback")
	}
	for _, name := range []string{"Close", "Copy magnet link", "Refresh progress"} {
		bounds, ok := tt.Find(name)
		if !ok || bounds.X < 0 || bounds.X+bounds.W > 1400 || bounds.Y < 46 {
			t.Fatalf("detail action %q is clipped or covered by the window toolbar: %+v", name, bounds)
		}
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		saveFrame(t, dir, "resource-search-details.png", tt.Image())
	}
}
func TestResourceLibraryHistoryClearAndUndo(t *testing.T) {
	a, lib := resourceTestApp()
	ch := posts(a)
	tt := ui.NewTester(a.view, 1180, 900)
	settled(tt)
	if err := tt.Click("Watch history"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return !lib.resourceHub.busy })
	settled(tt)
	if !tt.HasText("Watched video") {
		t.Fatal("history did not render its media")
	}
	if err := tt.Click("Clear watch history"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return len(lib.resourceHub.snapshot.PlaybackHistory) == 0 })
	settled(tt)
	if err := tt.Click("Undo removal"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return len(lib.resourceHub.snapshot.PlaybackHistory) == 1 })
	settled(tt)
	if !tt.HasText("Watched video") {
		t.Fatal("undo did not restore the history row")
	}
	if a.pl.Current() != nil {
		t.Fatal("history management started playback")
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		saveFrame(t, dir, "resource-watch-history.png", tt.Image())
	}
}

func TestResourceLibraryMixedQueueRoutesEachFile(t *testing.T) {
	a := newTestApp()
	posts(a)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.PlaybackMode = playbackMusic
	video := music.Track{ID: "video", Name: "Video", Source: "fake", ResourceParentID: "parent", ResourceType: "video"}
	audio := music.Track{ID: "audio", Name: "Audio", Source: "fake", ResourceParentID: "parent", ResourceType: "music"}
	a.pl.Cue([]music.Track{video})
	a.syncResourcePlaybackMode()
	if a.settings.PlaybackMode != playbackMusic {
		t.Fatal("paused restoration opened video")
	}
	a.pl.Hold(0)
	a.syncResourcePlaybackMode()
	if a.settings.PlaybackMode != playbackVideo {
		t.Fatal("video file did not choose the video presentation")
	}
	a.pl.Cue([]music.Track{audio})
	a.pl.Hold(0)
	a.syncResourcePlaybackMode()
	if a.settings.PlaybackMode != playbackMusic {
		t.Fatal("queue advancement kept a video presentation for audio")
	}
}
