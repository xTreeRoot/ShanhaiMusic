package app

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
)

type cancelableSource struct {
	*fakeSource
	cancel func()
}

func (source *cancelableSource) CancelSignIn() { source.cancel() }

// Clicking Cancel must stop a source's QR sign-in and ignore an account arriving after cancellation.
func TestSignInCancelStopsSource(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	started := make(chan struct{})
	release := make(chan struct{})
	cancelled := false
	source := &cancelableSource{
		fakeSource: newFakeSource("qr"),
		cancel:     func() { cancelled = true; close(release) },
	}
	source.signIn = func() (*music.Account, error) {
		close(started)
		<-release
		return &music.Account{ID: "late", Name: "Late account"}, nil
	}
	lib := addFake(a, source)
	a.promptSignIn(lib)
	a.startSignIn()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("sign-in did not start")
	}
	tt := ui.NewTester(func(c *ui.Context) { a.signInDialog(c, a.pal, false) }, 800, 600)
	settled(tt)
	if err := tt.Click(T("Cancel")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !cancelled || a.signIn.open || a.signIn.waiting {
		t.Fatalf("cancelled %v; dialog %+v", cancelled, a.signIn)
	}
	runPost(t, ch)
	if lib.account != nil {
		t.Fatal("cancelled sign-in installed its late account")
	}
}

// A playlist read started while signed out can finish during browser login.
// Its sign-in error must not cancel that login or replace its dialog.
func TestSignInSurvivesLateSignedOutResponse(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	ch := posts(a)
	listsStarted := make(chan struct{})
	listsFinish := make(chan struct{})
	loginStarted := make(chan struct{})
	loginFinish := make(chan struct{})
	var cancelled atomic.Bool
	source := &cancelableSource{fakeSource: newFakeSource("browser"), cancel: func() { cancelled.Store(true) }}
	source.playlists = func() ([]music.Playlist, error) {
		close(listsStarted)
		<-listsFinish
		return nil, music.ErrSignIn
	}
	source.signIn = func() (*music.Account, error) {
		close(loginStarted)
		<-loginFinish
		return &music.Account{ID: "confirmed", Name: "Confirmed account"}, nil
	}
	lib := addFake(a, source)
	a.loadMine(lib)
	wait(t, listsStarted, "initial playlist request")
	a.promptSignIn(lib)
	a.startSignIn()
	wait(t, loginStarted, "browser login")
	a.signInPrompted(music.SignInPrompt{Text: "Continue in browser"})
	tester := ui.NewTester(func(c *ui.Context) { a.signInDialog(c, a.pal, false) }, 800, 600)
	settled(tester)
	generation := a.signIn.gen
	close(listsFinish)
	runPost(t, ch)
	if cancelled.Load() || !a.signIn.waiting || a.signIn.gen != generation || a.signIn.prompt.Text != "Continue in browser" {
		close(loginFinish)
		t.Fatalf("late signed-out response replaced the active login: cancelled=%v, dialog=%+v", cancelled.Load(), a.signIn)
	}
	// Asking again from settings must keep the same active attempt as well.
	a.promptSignInInSettings(lib)
	settled(tester)
	if _, found := tester.Find("Continue in browser"); !found {
		t.Fatalf("active login prompt disappeared: %q", tester.Texts())
	}
	if _, found := tester.Find(T("Sign In")); found {
		t.Fatal("late signed-out response offered a second login")
	}
	if directory := framesDir(t); directory != "" {
		saveFrame(t, directory, "signin-active-after-late-response.png", tester.Image())
	}
	// Subsequent account refreshes are unrelated to the delayed initial read.
	source.playlists = nil
	a.homeLoading = true
	close(loginFinish)
	until(t, ch, func() bool { return lib.account != nil })
	if a.signIn.open || a.signIn.waiting || lib.account.ID != "confirmed" {
		t.Fatalf("browser result did not close the login dialog: %+v", a.signIn)
	}
	settled(tester)
	if _, found := tester.Find("Continue in browser"); found {
		t.Fatal("login dialog remained after the browser confirmed the account")
	}
}

// With MM_FRAMES set, render the native QR dialog without a platform dependency.
func TestPluginQRDialogFrame(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	lib := a.library
	fake(a).info.Name = "示例平台"
	a.signIn = signInDialog{open: true, waiting: true, lib: lib}
	a.signInPrompted(music.SignInPrompt{
		QR:   "https://login.example.com/qr?code=test",
		Text: "使用平台 App 扫描二维码。",
	})
	tt := ui.NewTester(func(c *ui.Context) { a.signInDialog(c, a.pal, false) }, 800, 600)
	a.pal = paletteFor(ui.LightTheme())
	settled(tt)
	tt.Advance(time.Second)
	tt.Frame()
	saveFrame(t, dir, "plugin-qr-login.png", tt.Image())
}
