package nas

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mygo-music/internal/network"
	"mygo-music/internal/plugin"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The browser is a private application runtime, not the listener's browser.
// CDP uses inherited pipes only: no debugging port, shared profile or cookies.
type loginBrowser struct {
	cmd          *exec.Cmd
	input        *os.File
	output       *os.File
	dir, session string
	htmlURL      string
	html         string
	mu           sync.Mutex
	write        sync.Mutex
	serial       int
	pending      map[int]chan cdpReply
	done         chan struct{}
	frames       chan struct{}
	once         sync.Once
}
type cdpReply struct {
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	Session string          `json:"sessionId"`
}

var loginBrowserSlots = make(chan struct{}, 2)

func startLoginBrowser(binary, root string, o plugin.WebSignIn, proxy ...*network.ExplicitProxy) (b *loginBrowser, err error) {
	if !filepath.IsAbs(binary) {
		return nil, errors.New("browser runtime must be an explicit absolute path")
	}
	htmlURL := ""
	if o.HTML != "" {
		page, e := url.Parse(o.URL)
		cookies, ce := url.Parse(o.CookiesOf)
		if e != nil || ce != nil || page.Scheme != "https" || cookies.Scheme != "https" || page.Host == "" || page.Host != cookies.Host || page.User != nil || cookies.User != nil || len(o.HTML) > 256<<10 {
			return nil, errors.New("invalid isolated HTML sign-in document")
		}
		page.Fragment = ""
		htmlURL = page.String()
	}
	select {
	case loginBrowserSlots <- struct{}{}:
	default:
		return nil, errors.New("two isolated web sign-ins are already active")
	}
	slotOwned := true
	defer func() {
		if err != nil && slotOwned {
			<-loginBrowserSlots
		}
	}()
	dir, err := os.MkdirTemp(filepath.Join(root, "staging"), "web-login-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
		}
	}()
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		inR.Close()
		inW.Close()
		return nil, err
	}
	cmd := exec.Command(binary, "--headless=new", "--remote-debugging-pipe", "--user-data-dir="+dir, "--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-extensions", "--disable-background-networking", "--force-webrtc-ip-handling-policy=disable_non_proxied_udp", "about:blank")
	configureLoginProcess(cmd)
	cmd.ExtraFiles = []*os.File{inR, outW}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err = cmd.Start(); err != nil {
		inR.Close()
		inW.Close()
		outR.Close()
		outW.Close()
		return nil, errors.New("cannot start isolated browser runtime")
	}
	inR.Close()
	outW.Close()
	b = &loginBrowser{cmd: cmd, input: inW, output: outR, dir: dir, pending: map[int]chan cdpReply{}, done: make(chan struct{}), frames: make(chan struct{}, 1)}
	b.htmlURL, b.html = htmlURL, o.HTML
	go b.read()
	slotOwned = false
	defer func(browser *loginBrowser) {
		if err != nil {
			browser.Close()
		}
	}(b)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var created struct {
		BrowserContextID string `json:"browserContextId"`
	}
	contextOptions := map[string]any{"disposeOnDetach": true}
	if len(proxy) > 0 && proxy[0] != nil && proxy[0].HTTPS != nil {
		contextOptions["proxyServer"] = proxy[0].HTTPS.String()
		contextOptions["proxyBypassList"] = "localhost;127.0.0.0/8;[::1];10.0.0.0/8;172.16.0.0/12;192.168.0.0/16"
	}
	if err = b.call(ctx, "Target.createBrowserContext", contextOptions, "", &created); err != nil {
		return nil, err
	}
	var target struct {
		TargetID string `json:"targetId"`
	}
	if err = b.call(ctx, "Target.createTarget", map[string]any{"url": "about:blank", "browserContextId": created.BrowserContextID}, "", &target); err != nil {
		return nil, err
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err = b.call(ctx, "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, "", &attached); err != nil {
		return nil, err
	}
	b.session = attached.SessionID
	for _, method := range []string{"Page.enable", "Network.enable"} {
		if err = b.call(ctx, method, map[string]any{}, b.session, nil); err != nil {
			return nil, err
		}
	}
	_ = b.call(ctx, "Page.setLifecycleEventsEnabled", map[string]any{"enabled": true}, b.session, nil)
	if err = b.call(ctx, "Fetch.enable", map[string]any{"patterns": []map[string]string{{"urlPattern": "*", "requestStage": "Request"}}}, b.session, nil); err != nil {
		return nil, err
	}
	if err = b.call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{"width": 900, "height": 700, "deviceScaleFactor": 1, "mobile": false}, b.session, nil); err != nil {
		return nil, err
	}
	if o.UserAgent != "" {
		if err = b.call(ctx, "Network.setUserAgentOverride", map[string]string{"userAgent": o.UserAgent}, b.session, nil); err != nil {
			return nil, err
		}
	}
	_ = b.call(ctx, "Target.activateTarget", map[string]string{"targetId": target.TargetID}, "", nil)
	_ = b.call(ctx, "Page.bringToFront", map[string]any{}, b.session, nil)
	err = b.call(ctx, "Page.navigate", map[string]string{"url": o.URL}, b.session, nil)
	return b, err
}
func (b *loginBrowser) read() {
	defer b.output.Close()
	reader := bufio.NewReaderSize(b.output, 64<<10)
	for {
		raw, err := reader.ReadBytes(0)
		if err != nil {
			return
		}
		if len(raw) > 8<<20 {
			b.Close()
			return
		}
		var r cdpReply
		if json.Unmarshal(raw[:len(raw)-1], &r) != nil {
			continue
		}
		if strings.HasPrefix(r.Method, "Page.") {
			select {
			case b.frames <- struct{}{}:
			default:
			}
		}
		if r.Method == "Fetch.requestPaused" {
			go b.filter(r)
			continue
		}
		b.mu.Lock()
		ch := b.pending[r.ID]
		delete(b.pending, r.ID)
		b.mu.Unlock()
		if ch != nil {
			ch <- r
		}
	}
}
func (b *loginBrowser) call(ctx context.Context, method string, params any, session string, out any) error {
	b.mu.Lock()
	b.serial++
	id := b.serial
	ch := make(chan cdpReply, 1)
	b.pending[id] = ch
	b.mu.Unlock()
	defer func() { b.mu.Lock(); delete(b.pending, id); b.mu.Unlock() }()
	raw, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params, "sessionId": session})
	b.write.Lock()
	_, err := b.input.Write(append(raw, 0))
	b.write.Unlock()
	if err != nil {
		return errors.New("isolated login browser disconnected")
	}
	select {
	case r := <-ch:
		if len(r.Error) > 0 {
			var failure struct {
				Code    int
				Message string
			}
			_ = json.Unmarshal(r.Error, &failure)
			if method == "Page.captureScreenshot" && strings.Contains(failure.Message, "Not attached to an active page") {
				return errScreenshotInactive
			}
			return fmt.Errorf("isolated browser %s failed (code %d)", method, failure.Code)
		}
		if out != nil {
			return json.Unmarshal(r.Result, out)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-b.done:
		return errors.New("isolated login browser closed")
	}
}
func publicLoginURL(ctx context.Context, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return false
	}
	if u.Scheme == "data" || u.Scheme == "blob" || raw == "about:blank" {
		return true
	}
	if u.Scheme != "https" || u.Hostname() == "" {
		return false
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil || len(ips) == 0 {
		return false
	}
	for _, ip := range ips {
		if !safeIP(ip.IP) {
			return false
		}
	}
	return true
}
func (b *loginBrowser) filter(r cdpReply) {
	var event struct {
		RequestID    string `json:"requestId"`
		ResourceType string `json:"resourceType"`
		Request      struct {
			URL    string `json:"url"`
			Method string `json:"method"`
		} `json:"request"`
	}
	if json.Unmarshal(r.Params, &event) != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	method := "Fetch.continueRequest"
	args := map[string]any{"requestId": event.RequestID}
	if !publicLoginURL(ctx, event.Request.URL) {
		method = "Fetch.failRequest"
		args["errorReason"] = "BlockedByClient"
	} else if html := b.takeHTML(event.Request.URL, event.Request.Method, event.ResourceType, r.Session); html != "" {
		method = "Fetch.fulfillRequest"
		args["responseCode"] = 200
		args["responseHeaders"] = []map[string]string{{"name": "Content-Type", "value": "text/html; charset=utf-8"}, {"name": "Cache-Control", "value": "no-store"}, {"name": "Referrer-Policy", "value": "no-referrer"}}
		args["body"] = base64.StdEncoding.EncodeToString([]byte(html))
	}
	_ = b.call(ctx, method, args, r.Session, nil)
}

// Fulfill only the first exact document navigation in this isolated session.
// Subresources, redirects, other targets and subsequent navigations keep the
// normal public-network filter and can never receive the plugin HTML.
func (b *loginBrowser) takeHTML(address, method, kind, session string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.html == "" || address != b.htmlURL || method != "GET" || kind != "Document" || session != b.session {
		return ""
	}
	html := b.html
	b.html = ""
	return html
}

var errScreenshotInactive = errors.New("login page has not committed a render frame")

func (b *loginBrowser) Screenshot(ctx context.Context) ([]byte, error) {
	for {
		var result struct {
			Data string `json:"data"`
		}
		err := b.call(ctx, "Page.captureScreenshot", map[string]any{"format": "jpeg", "quality": 75, "captureBeyondViewport": false}, b.session, &result)
		if errors.Is(err, errScreenshotInactive) {
			select {
			case <-b.frames:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-b.done:
				return nil, errors.New("login browser closed")
			}
		}
		if err != nil {
			return nil, err
		}
		return base64.StdEncoding.DecodeString(result.Data)
	}
}

func (b *loginBrowser) Cookies(ctx context.Context, address string) (string, error) {
	var result struct {
		Cookies []struct{ Name, Value string } `json:"cookies"`
	}
	if err := b.call(ctx, "Network.getCookies", map[string]any{"urls": []string{address}}, b.session, &result); err != nil {
		return "", err
	}
	parts := []string{}
	for _, c := range result.Cookies {
		if c.Name != "" && c.Value != "" && !strings.ContainsAny(c.Name+c.Value, "\r\n\x00;") {
			parts = append(parts, c.Name+"="+c.Value)
		}
	}
	return strings.Join(parts, "; "), nil
}
func (b *loginBrowser) Input(ctx context.Context, action, text, key string, x, y float64) error {
	switch action {
	case "click":
		if x < 0 || x > 900 || y < 0 || y > 700 {
			return errors.New("invalid input coordinates")
		}
		for _, kind := range []string{"mousePressed", "mouseReleased"} {
			if err := b.call(ctx, "Input.dispatchMouseEvent", map[string]any{"type": kind, "x": x, "y": y, "button": "left", "clickCount": 1}, b.session, nil); err != nil {
				return err
			}
		}
		return nil
	case "text":
		if len(text) > 8192 {
			return errors.New("input too long")
		}
		return b.call(ctx, "Input.insertText", map[string]string{"text": text}, b.session, nil)
	case "key":
		keys := map[string]int{"Enter": 13, "Tab": 9, "Backspace": 8, "Escape": 27, "ArrowLeft": 37, "ArrowRight": 39}
		code, ok := keys[key]
		if !ok {
			return errors.New("unsupported key")
		}
		for _, kind := range []string{"keyDown", "keyUp"} {
			if err := b.call(ctx, "Input.dispatchKeyEvent", map[string]any{"type": kind, "key": key, "windowsVirtualKeyCode": code, "nativeVirtualKeyCode": code}, b.session, nil); err != nil {
				return err
			}
		}
		return nil
	case "scroll":
		if y < -1000 || y > 1000 {
			return errors.New("scroll out of range")
		}
		return b.call(ctx, "Input.dispatchMouseEvent", map[string]any{"type": "mouseWheel", "x": 450, "y": 350, "deltaX": 0, "deltaY": y}, b.session, nil)
	}
	return fmt.Errorf("unsupported login action")
}
func (b *loginBrowser) Close() {
	b.once.Do(func() {
		close(b.done)
		b.input.Close()
		killLoginProcess(b.cmd)
		_ = b.cmd.Wait()
		b.output.Close()
		os.RemoveAll(b.dir)
		<-loginBrowserSlots
	})
}
