package app

import (
	"fmt"
	"mygo-music/internal/i18n"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
)

type resourceLibraryFixture struct {
	*fakeSource
	mu               sync.Mutex
	snapshot         music.ResourceLibrary
	removed          []music.ResourcePlayback
	searchTrack      *music.Track
	searchWait       <-chan struct{}
	searchStarted    chan<- struct{}
	searchPages      map[int][]music.Track
	actions          []string
	fileSelection    []int
	states           map[string]*music.ResourceState
	folderError      bool
	downloadsWait    <-chan struct{}
	downloadsStarted chan<- struct{}
}

func (s *resourceLibraryFixture) ResourceLibrary(request music.ResourceLibraryRequest) (*music.ResourceLibrary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := s.snapshot
	switch request.Action {
	case "createFolder":
		if s.folderError {
			return nil, fmt.Errorf("Invalid folder link")
		}
		s.snapshot.Folders = append(s.snapshot.Folders, music.ResourceFolder{ID: "created", Name: request.Name})
		result = s.snapshot
	case "downloads":
		if s.downloadsStarted != nil {
			s.downloadsStarted <- struct{}{}
		}
		if s.downloadsWait != nil {
			<-s.downloadsWait
		}
		result.Downloads = []music.ResourceDownloadEntry{}
		for _, folder := range s.snapshot.Folders {
			for _, track := range folder.Resources {
				if state := s.states[track.ID]; state != nil {
					result.Downloads = append(result.Downloads, music.ResourceDownloadEntry{Resource: track, State: *state})
				}
			}
		}
	case "search":
		if s.searchStarted != nil {
			s.searchStarted <- struct{}{}
		}
		if s.searchWait != nil {
			<-s.searchWait
		}
		result.SearchResult = &music.SearchResult{Tracks: []music.Track{{ID: "resource", Name: "Example resource", Source: s.Info().ID, ResourceType: "mixed", ResourceURL: "magnet:?xt=urn:btih:1111111111111111111111111111111111111111"}}, Total: 1}
		if s.searchTrack != nil {
			result.SearchResult.Tracks = []music.Track{*s.searchTrack}
		}
		if s.searchPages != nil {
			page := s.searchPages[request.Offset]
			total := len(s.searchPages[0]) + len(s.searchPages[len(s.searchPages[0])])
			result.SearchResult = &music.SearchResult{Tracks: page, Total: total, More: request.Offset+len(page) < total}
		}
	case "favoriteFiles":
		s.fileSelection = append([]int(nil), request.FileIndices...)
		if request.ResourceID == "resource" && len(request.FileIndices) == 1 && request.FileIndices[0] == 0 {
			s.snapshot.Favorites = append(s.snapshot.Favorites, music.Track{ID: "resource-file:resource:0", Source: s.Info().ID,
				Name: "Unfinished video.mkv", ResourceParentID: "resource", ResourceType: "video"})
		}
		result = s.snapshot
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
	s.mu.Lock()
	defer s.mu.Unlock()
	s.actions = append(s.actions, action)
	if action == "remove" {
		delete(s.states, id)
		return &music.ResourceState{ID: id, State: "removed"}, nil
	}
	if current := s.states[id]; current != nil {
		state := *current
		if action == "pause" {
			state.State = "paused"
		}
		if action == "resume" || action == "start" {
			state.State = "downloading"
		}
		s.states[id] = &state
		return &state, nil
	}
	return &music.ResourceState{ID: id, State: "ready", Transport: "torrent", Files: []music.ResourceFile{{Index: 0, Name: "Unfinished video.mkv", Size: 100, MediaType: "video"}}}, nil
}
func resourceTestApp() (*app, *library) {
	a := newTestApp()
	source := &resourceLibraryFixture{fakeSource: newFakeSource("resource-fixture"), snapshot: music.ResourceLibrary{
		SupportsFileSelection: true,
		SearchHistory:         []music.ResourceSearchHistory{{ID: "history", Query: "Old keyword", Label: "Old keyword"}},
		PlaybackHistory:       []music.ResourcePlayback{{ID: "file", ResourceID: "resource", FileIndex: 0, Track: music.Track{ID: "file", Name: "Watched video", Source: "resource-fixture"}, MediaType: "video", Position: 42000, Duration: 90000, UpdatedAt: 1796200000000}},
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
func TestResourceLibrarySearchLoadsNextPageAtScrollEnd(t *testing.T) {
	a, lib := resourceTestApp()
	source := lib.src.(*resourceLibraryFixture)
	first := make([]music.Track, 24)
	for i := range first {
		first[i] = music.Track{ID: fmt.Sprintf("item-%d", i), Name: fmt.Sprintf("Result %d", i), Source: lib.id}
	}
	source.searchPages = map[int][]music.Track{0: first, len(first): {{ID: "second-page", Name: "Result from next page", Source: lib.id}}}
	ch := posts(a)
	tt := ui.NewTester(a.view, 1400, 900)
	settled(tt)
	if err := tt.Click("Old keyword"); err != nil {
		t.Fatal(err)
	}
	until(t, ch, func() bool { return lib.resourceHub.result != nil })
	settled(tt)
	if len(lib.resourceHub.result.Tracks) != len(first) {
		t.Fatal("search paged before scrolling")
	}
	tt.Scroll(700, 450, 0, 3000)
	settled(tt)
	until(t, ch, func() bool { return len(lib.resourceHub.result.Tracks) == len(first)+1 })
	if lib.resourceHub.result.More {
		t.Fatal("the last page left paging enabled")
	}
}

func TestResourceLibraryCanFavoriteOnlySelectedFiles(t *testing.T) {
	a, lib := resourceTestApp()
	ch := posts(a)
	tt := ui.NewTester(a.view, 1400, 900)
	settled(tt)
	for _, label := range []string{"Old keyword", "Example resource", "Select files", "Select file Unfinished video.mkv", "Favorite selected files"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		until(t, ch, func() bool {
			if lib.resourceHub.busy {
				return false
			}
			data := lib.resources["resource"]
			return data == nil || !data.busy
		})
		settled(tt)
	}
	source := lib.src.(*resourceLibraryFixture)
	if len(source.fileSelection) != 1 || source.fileSelection[0] != 0 {
		t.Fatalf("expected only the selected file index, got %v", source.fileSelection)
	}
	favorites := lib.resourceHub.snapshot.Favorites
	if len(favorites) != 1 || favorites[0].ResourceParentID != "resource" {
		t.Fatalf("expected one saved file, got %+v", favorites)
	}
	if a.pl.Current() != nil {
		t.Fatal("saving a file started playback")
	}
}

func TestResourceLibraryHistoryClearDoesNotShowUndo(t *testing.T) {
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
	if _, ok := tt.Find("Undo removal"); ok {
		t.Fatal("removal left an undo button in the resource workspace")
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

func populatedResourceLibrary(t *testing.T) (*app, *library) {
	t.Helper()
	a, lib := resourceTestApp()
	source := lib.src.(*resourceLibraryFixture)
	tracks := []music.Track{
		{ID: "resource", Name: "山海纪录片合集 · 第一季", Source: lib.id, ResourceType: "mixed", ResourceSources: []string{"公开资源"}},
		{ID: "album", Name: "夜间钢琴 · 无损音乐选集", Source: lib.id, ResourceType: "music", ResourceSources: []string{"公开资源"}},
	}
	source.snapshot.Favorites = tracks
	source.snapshot.Folders = []music.ResourceFolder{{ID: "docs", Name: "想看的纪录片", Resources: tracks[:1]}, {ID: "music", Name: "夜间听歌", Resources: tracks[1:]}, {ID: "later", Name: "稍后整理"}}
	source.states = map[string]*music.ResourceState{
		"resource": {ID: "task", State: "downloading", Progress: .42, Size: 5000000, Downloaded: 2100000, DownloadRate: 120000, Files: []music.ResourceFile{{Index: 0, Name: "第一集 · 海洋.mkv", Size: 3000000, Downloaded: 1000000, MediaType: "video"}, {Index: 1, Name: "原声音乐.flac", Size: 1000000, MediaType: "music"}, {Index: 2, Name: "封面.jpg", Size: 1000000, MediaType: "image"}}},
		"album":    {ID: "album-task", State: "paused", Progress: .25, Size: 400000, Downloaded: 100000, Files: []music.ResourceFile{{Index: 0, Name: "Piano.flac", Size: 400000, MediaType: "music"}}},
	}
	lib.resourceHub.snapshot = source.snapshot
	return a, lib
}

func TestResourceLibraryFolderBrowsesAllFilesWithoutSearch(t *testing.T) {
	a, lib := populatedResourceLibrary(t)
	ch := posts(a)
	tt := ui.NewTester(a.view, 1400, 900)
	settled(tt)
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "resource-discover.png", tt.Image())
	}
	if err := tt.Click("想看的纪录片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return lib.resources["resource"] != nil && lib.resources["resource"].state != nil })
	settled(tt)
	for _, name := range []string{"第一集 · 海洋.mkv", "原声音乐.flac", "封面.jpg"} {
		if !tt.HasText(name) {
			t.Fatalf("folder omitted %q", name)
		}
	}
	if lib.resourceHub.selected != "" {
		t.Fatal("folder opened resource details instead of browsing files")
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "resource-folder-files.png", tt.Image())
	}
	if err := tt.Click("Search folder files"); err == nil {
		t.Fatal("an additional search field is still present in the folder")
	}
	if a.pl.Current() != nil {
		t.Fatal("reading a folder started playback")
	}
}

func TestResourceLibraryDownloadsPauseAllAndResumeInline(t *testing.T) {
	a, lib := populatedResourceLibrary(t)
	ch := posts(a)
	tt := ui.NewTester(a.view, 1400, 900)
	settled(tt)
	if err := tt.Click("Downloads"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return !lib.resourceHub.busy && len(lib.resourceHub.downloads) == 2 })
	settled(tt)
	if err := tt.Click("Pause all"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool {
		for _, e := range lib.resourceHub.downloads {
			if e.State.State != "paused" {
				return false
			}
		}
		return true
	})
	settled(tt)
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "resource-downloads.png", tt.Image())
	}
	// Only one paused task remains, making the row action uniquely addressable.
	lib.resourceHub.downloads = lib.resourceHub.downloads[:1]
	settled(tt)
	if err := tt.Click("Resume download"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return lib.resourceHub.downloads[0].State.State == "downloading" })
}

func TestResourceLibraryFolderFailureKeepsEditorAndInput(t *testing.T) {
	a, lib := resourceTestApp()
	ch := posts(a)
	source := lib.src.(*resourceLibraryFixture)
	source.folderError = true
	tt := ui.NewTester(a.view, 1180, 900)
	settled(tt)
	if err := tt.Click("Create folder"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if err := tt.Click("Folder name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("My directory")
	settled(tt)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return !lib.resourceHub.busy && lib.resourceHub.err != "" })
	settled(tt)
	if !lib.resourceHub.folderEditor || lib.resourceHub.folderName != "My directory" {
		t.Fatal("failed creation lost the form")
	}
	source.folderError = false
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return !lib.resourceHub.folderEditor })
	settled(tt)
	if lib.resourceHub.tab != 1 || len(lib.resourceHub.snapshot.Folders) != 1 {
		t.Fatal("successful creation did not show saved folder")
	}
}

func TestResourceLibraryCompletedHistoryRestarts(t *testing.T) {
	for _, entry := range []music.ResourcePlayback{{Position: 9700, Duration: 10000}, {Position: 10000, Duration: 10000}} {
		if resourceResume(entry) != 0 {
			t.Fatal("completed entry resumes at the ending")
		}
	}
	if resourceResume(music.ResourcePlayback{Position: 4200, Duration: 10000}) != 4200 {
		t.Fatal("unfinished entry lost its position")
	}
}

func TestResourceLibraryChineseFrames(t *testing.T) {
	dir := framesDir(t)
	previous := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(previous)
	for _, width := range []int{1400, 960} {
		a, lib := populatedResourceLibrary(t)
		ch := posts(a)
		tt := ui.NewTester(a.view, width, 900)
		settled(tt)
		saveFrame(t, dir, fmt.Sprintf("resource-discover-zh-%d.png", width), tt.Image())
		a.resourceTab(lib, 2)
		until(t, ch, func() bool { return !lib.resourceHub.busy })
		settled(tt)
		saveFrame(t, dir, fmt.Sprintf("resource-favorites-zh-%d.png", width), tt.Image())
		a.openResourceFolder(lib, lib.resourceHub.snapshot.Folders[0])
		tt.Frame()
		until(t, ch, func() bool { return lib.resources["resource"] != nil && lib.resources["resource"].state != nil })
		settled(tt)
		saveFrame(t, dir, fmt.Sprintf("resource-folder-zh-%d.png", width), tt.Image())
	}
}

func TestResourceLibraryNarrowDetailsUseOverlayAndKeepSearch(t *testing.T) {
	a, lib := resourceTestApp()
	ch := posts(a)
	tt := ui.NewTester(a.view, 960, 800)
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
	bounds, ok := tt.Find("Close")
	if !ok || bounds.Y > 700 || bounds.X+bounds.W > 960 {
		t.Fatalf("detail overlay is outside viewport: %+v", bounds)
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "resource-narrow-details.png", tt.Image())
	}
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if lib.resourceHub.selected != "" || lib.resourceHub.query != "Old keyword" || lib.resourceHub.result == nil {
		t.Fatal("closing overlay discarded search context")
	}
}

func TestResourceLibraryRevealsActualDownloadDirectory(t *testing.T) {
	a, lib := populatedResourceLibrary(t)
	ch := posts(a)
	folder := t.TempDir()
	source := lib.src.(*resourceLibraryFixture)
	source.states["resource"].State = "complete"
	source.states["resource"].SavePath = folder
	opened := make(chan string, 1)
	a.revealResourceDirectory = func(path string) error { opened <- path; return nil }
	tt := ui.NewTester(a.view, 1180, 800)
	settled(tt)
	if err := tt.Click("Downloads"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return !lib.resourceHub.busy && len(lib.resourceHub.downloads) > 0 })
	settled(tt)
	if err := tt.Click("Open download folder"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := wait(t, opened, "system folder request"); got != folder {
		t.Fatalf("opened %q instead of storage folder", got)
	}
	if lib.resourceHub.selected != "" || lib.resourceHub.tab != 3 {
		t.Fatal("folder action navigated to plugin details instead of system storage")
	}
}

func TestResourceLibraryPollKeepsLayoutAndTaskRemovalPersists(t *testing.T) {
	a, lib := populatedResourceLibrary(t)
	ch := posts(a)
	tt := ui.NewTester(a.view, 1400, 900)
	settled(tt)
	if err := tt.Click("Downloads"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return !lib.resourceHub.refreshing && len(lib.resourceHub.downloads) == 2 })
	settled(tt)
	track := lib.resourceHub.downloads[0].Resource
	lib.resources[track.ID] = &resourceData{track: track, state: &music.ResourceState{Progress: -1}}
	before, ok := tt.Find(track.Name)
	if !ok {
		t.Fatal("download row missing")
	}
	source := lib.src.(*resourceLibraryFixture)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	source.downloadsStarted = started
	source.downloadsWait = release
	a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "downloads"}, 0)
	<-started
	settled(tt)
	if lib.resourceHub.busy || !lib.resourceHub.refreshing {
		t.Fatal("background poll changed page loading state")
	}
	after, ok := tt.Find(track.Name)
	if !ok || before.Y != after.Y {
		t.Fatal("poll moved the download row")
	}
	close(release)
	until(t, ch, func() bool { return !lib.resourceHub.refreshing })
	if lib.resources[track.ID].state.Progress < 0 {
		t.Fatal("background poll did not update the open detail state")
	}
	source.downloadsStarted = nil
	source.downloadsWait = nil
	// Keep one row so its removal button is uniquely addressable.
	lib.resourceHub.downloads = lib.resourceHub.downloads[:1]
	settled(tt)
	if err := tt.Click("Remove download task"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !tt.HasText("Downloaded files will be kept") {
		t.Fatal("removal must preserve files explicitly")
	}
	if err := tt.Click("Delete task"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	until(t, ch, func() bool { return len(lib.resourceHub.downloads) == 0 })
	settled(tt)
	a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "downloads"}, 0)
	until(t, ch, func() bool { return !lib.resourceHub.refreshing })
	for _, entry := range lib.resourceHub.downloads {
		if entry.Resource.ID == track.ID {
			t.Fatal("removed task returned after refresh")
		}
	}
	if lib.resourceHub.downloadTimer != nil {
		lib.resourceHub.downloadTimer.Stop()
	}
}

func TestResourceLibraryMagnetAutomaticallyInspectsAndUpdatesMetadata(t *testing.T) {
	for _, width := range []int{1400, 960} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a, lib := resourceTestApp()
			ch := posts(a)
			source := lib.src.(*resourceLibraryFixture)
			magnet := "magnet:?xt=urn:btih:1111111111111111111111111111111111111111"
			source.searchTrack = &music.Track{ID: "resource", Name: "Resolving magnet…", Source: lib.id, ResourceURL: magnet, ResourceTransport: "torrent"}
			source.states = map[string]*music.ResourceState{"resource": {ID: "native", Name: "bare-hash", State: "metadata", Transport: "torrent", Message: "暂未获取到名称和文件列表，仍在尝试"}}
			tt := ui.NewTester(a.view, width, 900)
			settled(tt)
			if err := tt.Click("Search resources"); err != nil {
				t.Fatal(err)
			}
			tt.Type(magnet)
			tt.Frame()
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			until(t, ch, func() bool { return lib.resources["resource"] != nil && lib.resources["resource"].state != nil })
			settled(tt)
			if lib.resourceHub.selected != "resource" || !tt.HasText("Waiting for peers to provide the resource name and file list") {
				t.Fatal("direct magnet did not expose metadata progress")
			}
			if !tt.HasText("暂未获取到名称和文件列表，仍在尝试") {
				t.Fatal("slow metadata feedback is missing")
			}
			if lib.resources["resource"].track.Name == "bare-hash" {
				t.Fatal("hash replaced the resource name before metadata arrived")
			}
			if dir := os.Getenv("MM_FRAMES"); dir != "" {
				saveFrame(t, dir, fmt.Sprintf("resource-metadata-waiting-%d.png", width), tt.Image())
			}
			source.mu.Lock()
			source.states["resource"] = &music.ResourceState{ID: "native", Name: "Resolved resource", State: "ready", Size: 300, Files: []music.ResourceFile{{Index: 0, Name: "Movie.mkv", MediaType: "video", Size: 200, Streamable: true}, {Index: 1, Name: "Soundtrack.flac", MediaType: "music", Size: 100}}}
			source.mu.Unlock()
			if err := tt.Click("Retry metadata"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			until(t, ch, func() bool { return lib.resources["resource"].track.Name == "Resolved resource" })
			settled(tt)
			if !tt.HasText("Movie.mkv") || !tt.HasText("Soundtrack.flac") || lib.resourceHub.result.Tracks[0].Name != "Resolved resource" {
				t.Fatal("metadata was not applied to details and search results")
			}
			if _, ok := tt.Find("Play while downloading"); !ok {
				t.Fatal("the streamable file had no playback action")
			}
			if lib.resources["resource"].track.ResourceType != "mixed" {
				t.Fatal("actual file kinds did not classify the resource")
			}
			if dir := os.Getenv("MM_FRAMES"); dir != "" {
				saveFrame(t, dir, fmt.Sprintf("resource-metadata-resolved-%d.png", width), tt.Image())
			}
			if err := tt.Click("Close"); err != nil {
				t.Fatal(err)
			}
			settled(tt)
			bounds, ok := tt.Find("Resolved resource")
			if !ok {
				t.Fatal("resolved result disappeared")
			}
			tt.ClickAt(bounds.X+8, bounds.Y+bounds.H/2)
			tt.Frame()
			until(t, ch, func() bool { return lib.resourceHub.selected == "resource" && !lib.resources["resource"].inFlight })
			if err := tt.Click("Close"); err != nil {
				t.Fatal(err)
			}
			settled(tt)
			if err := tt.Click("Discover"); err != nil {
				t.Fatal(err)
			}
			settled(tt)
			if lib.resourceHub.result != nil || !tt.HasText("Old keyword") {
				t.Fatal("Discover tab did not return to the discovery page")
			}
			source.mu.Lock()
			defer source.mu.Unlock()
			for _, action := range source.actions {
				if action != "inspect" && action != "status" {
					t.Fatalf("metadata inspection unexpectedly started payload: %s", action)
				}
			}
		})
	}
}

func TestResourceLibraryClearSearchRejectsLateResultsAndKeepsHistory(t *testing.T) {
	a, lib := resourceTestApp()
	ch := posts(a)
	source := lib.src.(*resourceLibraryFixture)
	release, started := make(chan struct{}), make(chan struct{}, 1)
	source.searchWait, source.searchStarted = release, started
	tt := ui.NewTester(a.view, 1400, 900)
	settled(tt)
	if _, ok := tt.Find("Clear search"); ok {
		t.Fatal("empty search exposes a useless clear control")
	}
	if err := tt.Click("Search resources"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Delayed keyword")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	wait(t, started, "held search")
	if err := tt.Click("Clear search"); err != nil {
		close(release)
		t.Fatal(err)
	}
	settled(tt)
	if lib.resourceHub.query != "" || lib.resourceHub.result != nil || lib.resourceHub.busy || !tt.HasText("Old keyword") {
		close(release)
		t.Fatal("clear did not restore discovery with history intact")
	}
	close(release)
	runPost(t, ch)
	settled(tt)
	if lib.resourceHub.result != nil || lib.resourceHub.selected != "" {
		t.Fatal("late search resurrected cleared content")
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "resource-search-cleared.png", tt.Image())
	}
}
