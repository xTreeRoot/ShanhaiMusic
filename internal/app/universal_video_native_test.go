package app

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

func TestNativeResourceVLCFullscreenAndHistory(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("MB_NATIVE_WINDOW_TESTS") != "1" {
		t.Skip("native windows require explicit opt-in")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "MB_NATIVE_RESOURCE_VIDEO_TEST=1")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("native resource playback: %v\n%s", err, output)
	}
	t.Log(string(output))
}

func runNativeResourceVideoTest() int {
	file, err := filepath.Abs("internal/app/testdata/mv.mp4")
	if err != nil {
		fmt.Println(err)
		return 1
	}
	var a *app
	result := make(chan error, 1)
	mygo.App.WhenReady(func() {
		a, _ = resourceTestApp()
		source := a.library.src.(*resourceLibraryFixture)
		source.stream = func(string, string) (*music.Stream, error) {
			return &music.Stream{URL: (&url.URL{Scheme: "file", Path: file}).String(), Type: "mp4"}, nil
		}
		a.pl = player.New(a.post)
		a.pl.Source = a.sourceByID
		a.pl.Picked = a.playbackPicked
		a.pl.Changed = a.syncPlaybackExtras
		a.pl.SetVolume(0)
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "山海资源播放验收", Width: 1180, Height: 780, Content: ui.View(a.view)})
		a.pl.PlayTrack([]music.Track{{ID: "file", Name: "Resource VLC fixture", Source: source.Info().ID, ResourceParentID: "resource", ResourceType: "video"}}, 0)
		go func() {
			result <- exerciseNativeResourceVideo(a)
			mygo.RunOnMain(func() {
				a.quitting = true
				if a.universalVideo != nil {
					a.universalVideo.win.Close()
				}
				a.pl.ClearSession()
				mygo.App.Quit()
			})
		}()
	})
	if err = mygo.App.Run(); err != nil {
		fmt.Println(err)
		return 1
	}
	if err = <-result; err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Println("PASS: native VLC resource playback, fullscreen entry/exit, player controls and watch-history navigation")
	return 0
}

func exerciseNativeResourceVideo(a *app) error {
	wait := func(name string, ready func() bool) error {
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			ok := false
			mygo.RunOnMain(func() { ok = ready() })
			if ok {
				return nil
			}
			time.Sleep(30 * time.Millisecond)
		}
		return fmt.Errorf("timeout: %s", name)
	}
	if err := wait("VLC decoded progress", func() bool {
		return a.universalVideo != nil && a.universalVideo.engine != nil && a.pl.Position() > 100*time.Millisecond
	}); err != nil {
		return err
	}
	entered, left := make(chan struct{}, 1), make(chan struct{}, 1)
	mygo.RunOnMain(func() {
		a.universalVideo.win.OnEnterFullScreen(func() {
			select {
			case entered <- struct{}{}:
			default:
			}
		})
		a.universalVideo.win.OnLeaveFullScreen(func() {
			select {
			case left <- struct{}{}:
			default:
			}
		})
	})
	click := func(label string) error {
		var err error
		mygo.RunOnMain(func() {
			tt := ui.NewTester(a.universalVideoView, 1080, 720)
			err = tt.Click(label)
			if err == nil {
				tt.Frame()
			}
		})
		return err
	}
	if err := click("Full Screen MV"); err != nil {
		return err
	}
	if err := wait("fullscreen entry", func() bool { return a.universalVideo.win.IsFullScreen() }); err != nil {
		return err
	}
	// AppKit changes styleMask before its transition completes; the exit action
	// must wait for windowDidEnterFullScreen rather than interrupt that animation.
	select {
	case <-entered:
	case <-time.After(20 * time.Second):
		return fmt.Errorf("no fullscreen entry event")
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		png, err := a.universalVideo.win.CapturePage()
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dir, "resource-vlc-fullscreen.png"), png, 0600); err != nil {
			return err
		}
	}
	if err := click("Exit full screen"); err != nil {
		return err
	}
	select {
	case <-left:
	case <-time.After(20 * time.Second):
		return fmt.Errorf("no fullscreen exit event")
	}
	if err := wait("fullscreen exit", func() bool { return !a.universalVideo.win.IsFullScreen() }); err != nil {
		return err
	}
	if err := click("Watch history"); err != nil {
		return err
	}
	return wait("watch history navigation", func() bool { return a.library.resourceHub.tab == 4 && a.route.page == pageHome })
}
