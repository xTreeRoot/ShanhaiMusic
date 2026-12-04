package app

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

func TestPlayerBarKeepsTrackDetailsAtMinimumWidth(t *testing.T) {
	a := newTestApp()
	a.library.localName = "浏览中的另一个插件"
	source := newFakeSource("playing")
	source.info.Name = "网易云音乐"
	source.caps["video"] = true
	addFake(a, &mvSource{fakeSource: source, video: func(string, string) (*music.VideoStream, error) {
		return nil, music.ErrUnsupported
	}})
	track := song("1", "海边的最后一班车", "陈粒")
	track.Source = "playing"
	track.Album.ImageURL = "cover:player-bar"
	giveCover(a, track.Album.ImageURL, coverImage(ui.RGB(30, 130, 110), ui.RGB(210, 220, 140)))
	a.pl.Cue([]music.Track{track})
	a.pl.Hold(54 * time.Second)
	const width = 880 - sidebarWidth
	tester := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.playerBar(c)
	}, width, 580)
	settled(tester)

	progress, ok := tester.Find(T("Progress"))
	if !ok || progress.W < 100 || progress.X+progress.W >= width {
		t.Fatalf("the slider is not usable in the compact player bar: %v", progress)
	}
	for _, label := range []string{track.Name, track.Artists[0].Name, source.info.Name} {
		box, found := tester.Find(label)
		if !found || box.W < 70 || box.X+box.W >= progress.X || box.Y < 580-playerBarHeight {
			t.Errorf("%q has no readable space before the progress slider: %v (present %t)", label, box, found)
		}
	}
	if tester.HasText(a.library.localName) {
		t.Error("the player bar used the browsing platform instead of the playing platform")
	}
	afterProgress := progress.X + progress.W
	for _, label := range []string{T("Like"), T("Current Track Actions"), T("Open MV Mini Player"), T("Lyrics"), T("Queue"), T("Volume")} {
		box, found := tester.Find(label)
		if !found || box.X <= afterProgress || box.X+box.W > width {
			t.Fatalf("%q is out of order or clipped in the right toolbar: %v", label, box)
		}
		afterProgress = box.X + box.W
	}
	if err := tester.Click(T("Open Now Playing")); err != nil || !a.nowPlaying {
		t.Fatalf("the enlarged info area must still open Now Playing: %v", err)
	}
	a.nowPlaying = false
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		window := ui.NewTester(a.view, 1047, 726)
		settled(window)
		saveFrame(t, dir, "desktop-player-bar.png", window.Image())
	}
}

func TestDockPlaybackMenuShowsLiveSourceAndControls(t *testing.T) {
	a := newTestApp()
	src := newFakeSource("playing")
	src.info.Name = "网易云音乐"
	lib := addFake(a, src)
	lib.account = &music.Account{ID: "listener"}
	track := song("1", "负重一万斤长大 (Live版)", "胡彦斌", "希林娜依高")
	track.Source = "playing"
	track.Album.Name = "天赐的声音第四季 第 10 期"
	a.pl.Cue([]music.Track{track})
	a.pl.Hold(time.Second)
	a.pl.SetRepeat(player.RepeatAll)

	menu := a.dockPlaybackMenu(a.dockPlaybackState())
	items := menu.Items()
	for i, label := range []string{T("Now Playing"), "\u2002网易云音乐", "\u2002" + track.Name, "\u2002胡彦斌/希林娜依高 - " + track.Album.Name} {
		if items[i].Label != label || items[i].IsEnabled() {
			t.Fatalf("metadata row %d = %q, want disabled %q", i, items[i].Label, label)
		}
	}
	if menu.ItemByID("play").Label != TC("Pause", "dock") {
		t.Fatal("playing track did not offer Pause")
	}
	shuffle := menu.ItemByID("shuffle")
	shuffle.Click(shuffle, nil)
	repeat := menu.ItemByID("repeat").Submenu
	if !repeat[1].IsChecked() {
		t.Fatal("the active repeat mode is missing")
	}
	repeat[2].Click(repeat[2], nil)
	lib.rememberLike(track.ID, true)
	updated := a.dockPlaybackMenu(a.dockPlaybackState())
	if !updated.ItemByID("shuffle").IsChecked() || !updated.ItemByID("repeat").Submenu[2].IsChecked() ||
		updated.ItemByID("like").Label != T("Unlike") {
		t.Fatal("Dock controls did not reflect shuffle, repeat and like state")
	}
}
