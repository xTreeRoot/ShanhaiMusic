package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"mygo-music/internal/plugin"
)

// Use the real browser and cookie store, in a subprocess with temporary app
// data. No remote service, user account or interactive input is involved.
func TestNativeWebSignInHTML(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("MB_NATIVE_WINDOW_TESTS") != "1" {
		t.Skip("native browser requires explicit opt-in")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "MB_NATIVE_WEB_SIGNIN_TEST=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("native HTML sign-in: %v\n%s", err, output)
	}
}

func runNativeWebSignInTest() int {
	result := make(chan error, 1)
	mygo.App.WhenReady(func() {
		a := newTestApp()
		a.postFn = mygo.RunOnMain
		// Keep the browser alive between sign-ins without showing another UI.
		a.win = mygo.NewWindow(mygo.WindowOptions{Hidden: true})
		go func() {
			err := exerciseNativeWebSignIn(a)
			if directory := os.Getenv("MB_SIGNIN_PROBE_PLUGIN"); err == nil && directory != "" {
				err = probeExternalWebSignIn(a, directory)
			}
			result <- err
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println(err)
		return 1
	}
	if err := <-result; err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Println("PASS: HTML login origin, browser scripts, cookie handoff, session isolation and cancellation")
	return 0
}

// Optional live check of an installed external plugin, with new temporary data.
// Observe only whether its browser renders a QR; never export its contents.
func probeExternalWebSignIn(a *app, directory string) error {
	data, err := os.MkdirTemp("", "mb-signin-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(data)
	p, err := plugin.Load(directory, data)
	if err != nil {
		return err
	}
	defer p.Close()
	plugin.SetWebSignIn(a.webSignIn)
	done := make(chan error, 1)
	go func() { _, err := p.SignIn(); done <- err }()
	defer func() {
		p.CancelSignIn()
		mygo.RunOnMain(func() { a.closeSignInPage(p.Info().ID) })
	}()
	deadline := time.Now().Add(35 * time.Second)
	var readyAt time.Time
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			return fmt.Errorf("external sign-in ended before QR check: %v", err)
		default:
		}
		var window *mygo.Window
		mygo.RunOnMain(func() { window = a.signInPages[p.Info().ID] })
		if window != nil {
			ready, err := mygo.EvalAs[bool](window.Page(), "Array.from(document.images).some(image=>!image.hidden&&image.complete&&image.src.startsWith('data:image/'))")
			if err == nil && ready {
				if readyAt.IsZero() {
					readyAt = time.Now()
				}
				if time.Since(readyAt) >= 7*time.Second {
					fmt.Println("PASS: external plugin rendered its live login QR and kept polling")
					return nil
				}
			} else if !readyAt.IsZero() {
				return fmt.Errorf("external plugin stopped displaying its login QR")
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("external plugin did not render a live login QR")
}

func exerciseNativeWebSignIn(a *app) error {
	const document = `<!doctype html><meta charset="utf-8"><title>网页登录回归</title>
<body style="font:20px sans-serif;padding:32px"><h2>网页登录回归</h2><p id="status">等待确认</p>
<script>window.completeFixture=()=>{document.cookie='SID=synthetic-session; Path=/; Secure';};</script>`
	options := plugin.WebSignIn{Plugin: "fixture", Name: "Fixture", URL: "https://login.example.test/passport/", CookiesOf: "https://login.example.test/", Until: []string{"SID"}, HTML: new(string)}
	*options.HTML = document
	for attempt := 0; attempt < 2; attempt++ {
		type answer struct {
			cookie string
			err    error
		}
		done := make(chan answer, 1)
		go func() { cookie, err := a.webSignIn(options); done <- answer{cookie, err} }()
		var window *mygo.Window
		var renderError error
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case got := <-done:
				return fmt.Errorf("login ended before rendering: %v", got.err)
			default:
			}
			mygo.RunOnMain(func() { window = a.signInPages["fixture"] })
			if window != nil {
				ready, err := mygo.EvalAs[bool](window.Page(), "typeof completeFixture==='function'")
				renderError = err
				if err == nil && ready {
					break
				}
			}
			window = nil
			time.Sleep(20 * time.Millisecond)
		}
		if window == nil {
			return fmt.Errorf("login document did not render: %v", renderError)
		}
		origin, err := mygo.EvalAs[string](window.Page(), "location.origin")
		if err != nil || origin != "https://login.example.test" {
			return fmt.Errorf("incorrect HTML login origin: %v", err)
		}
		cookies, err := mygo.EvalAs[string](window.Page(), "document.cookie")
		if err != nil || cookies != "" {
			return fmt.Errorf("new login inherited a browser session: %v", err)
		}
		if attempt == 0 {
			if directory := os.Getenv("MM_FRAMES"); directory != "" {
				png, err := window.CapturePage()
				if err != nil {
					return err
				}
				if err = os.WriteFile(filepath.Join(directory, "web-signin-html.png"), png, 0o600); err != nil {
					return err
				}
			}
			if _, err := window.Page().Eval("completeFixture()"); err != nil {
				return err
			}
		} else {
			window.Close()
		}
		select {
		case got := <-done:
			if attempt == 0 && (got.err != nil || got.cookie != "SID=synthetic-session") {
				return fmt.Errorf("login cookie handoff failed: %v", got.err)
			}
			if attempt == 1 && (got.err == nil || got.cookie != "") {
				return fmt.Errorf("cancelled login returned a session")
			}
		case <-time.After(5 * time.Second):
			return fmt.Errorf("login did not finish after confirmation or cancellation")
		}
	}
	return nil
}
