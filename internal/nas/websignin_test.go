package nas

import (
	"archive/zip"
	"bytes"
	"context"
	"image/jpeg"
	"mygo-music/internal/music"
	"mygo-music/internal/plugin"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func webCookieFixture(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range map[string]string{"plugin.json": `{"id":"web-cookie-fixture","name":"Web fixture","version":"1.0.0","permissions":{"network":["auth.example.test"]}}`, "index.js": `export async function signIn(){const {cookie}=await host.webSignIn({url:'https://auth.example.test/login',cookiesOf:'https://auth.example.test/',until:['SID']});host.storage.set('session',cookie);host.storage.set('active',true);return account()};export function account(){return host.storage.get('active')?{id:'contract-owner',name:'Cookie verified'}:null};export function signOut(){host.storage.set('active',false)}`} {
		w, _ := z.Create(name)
		w.Write([]byte(data))
	}
	z.Close()
	return b.Bytes()
}
func installWebCookieFixture(t *testing.T, s *Server, user string) {
	pending := unpack[map[string]any](t, upload(t, s, user, "api/plugins/upload", "web.zip", webCookieFixture(t)))
	unpack[map[string]any](t, request(t, s, user, "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
}
func waitWebChallenge(t *testing.T, s *Server, user, id string) signIn {
	t.Helper()
	for i := 0; i < 100; i++ {
		state := unpack[signIn](t, request(t, s, user, "GET", "api/signin?source=web-cookie-fixture&id="+id, nil))
		if state.Web != nil {
			return state
		}
		if state.Status == "error" {
			t.Fatal(state.Error)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no challenge")
	return signIn{}
}
func TestWebCookieBridgeIsPerUserAndAttemptAndPersistsOnlyInsidePlugin(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	for _, who := range []string{"alice", "bob"} {
		installWebCookieFixture(t, s, who)
	}
	a := unpack[map[string]string](t, request(t, s, "alice", "POST", "api/signin", map[string]string{"source": "web-cookie-fixture"}))
	state := waitWebChallenge(t, s, "alice", a["id"])
	input := map[string]any{"source": "web-cookie-fixture", "id": a["id"], "challenge": state.Web.ID, "cookie": "SID=fixture-session-only"}
	if got := request(t, s, "bob", "POST", "api/signin-cookie", input); got.Code != 409 {
		t.Fatal("cross-user cookie injection", got.Code)
	}
	input["cookie"] = "OTHER=fixture"
	if got := request(t, s, "alice", "POST", "api/signin-cookie", input); got.Code != 400 {
		t.Fatal("missing required cookie accepted")
	}
	input["cookie"] = "SID=fixture-session-only"
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/signin-cookie", input))
	for i := 0; i < 100; i++ {
		result := request(t, s, "alice", "GET", "api/signin?source=web-cookie-fixture&id="+a["id"], nil)
		if bytes.Contains(result.Body.Bytes(), []byte("fixture-session-only")) {
			t.Fatal("cookie leaked into status")
		}
		v := unpack[signIn](t, result)
		if v.Status == "complete" {
			break
		}
		if i == 99 {
			t.Fatal("cookie promise never finished")
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.Close()
	s = testServer(t, dir)
	a2 := unpack[*music.Account](t, rpc(t, s, "alice", map[string]any{"source": "web-cookie-fixture", "method": "account"}))
	if a2 == nil || a2.ID != "contract-owner" {
		t.Fatal("plugin did not persist session")
	}
	b := unpack[*music.Account](t, rpc(t, s, "bob", map[string]any{"source": "web-cookie-fixture", "method": "account"}))
	if b != nil {
		t.Fatal("cookie crossed users")
	}
	u, _ := s.user("alice")
	raw, err := os.ReadFile(filepath.Join(u.dir, "plugin-data/web-cookie-fixture/storage.json"))
	if err != nil || !bytes.Contains(raw, []byte("fixture-session-only")) {
		t.Fatal("not stored in plugin host.storage")
	}
	t.Log("real JS host.webSignIn promise, exact-cookie validation, per-user isolation, status redaction and plugin persistence passed")
}
func TestWebCookieCancelRejectsLateResponse(t *testing.T) {
	s := testServer(t, "")
	installWebCookieFixture(t, s, "alice")
	a := unpack[map[string]string](t, request(t, s, "alice", "POST", "api/signin", map[string]string{"source": "web-cookie-fixture"}))
	challenge := waitWebChallenge(t, s, "alice", a["id"])
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/signin", map[string]any{"source": "web-cookie-fixture", "id": a["id"], "cancel": true}))
	if w := request(t, s, "alice", "POST", "api/signin-cookie", map[string]any{"source": "web-cookie-fixture", "id": a["id"], "challenge": challenge.Web.ID, "cookie": "SID=late"}); w.Code != 409 {
		t.Fatal("late challenge accepted")
	}
}
func TestIsolatedBrowserPipeCookiesCaptureAndCleanup(t *testing.T) {
	binary := os.Getenv("SHANHAI_TEST_BROWSER")
	if binary == "" {
		t.Skip("set explicit runtime to exercise real browser plumbing")
	}
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "staging"), 0700)
	b, err := startLoginBrowser(binary, root, plugin.WebSignIn{URL: "https://example.com", CookiesOf: "https://example.com/", Until: []string{"fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = b.call(ctx, "Network.setCookie", map[string]any{"url": "https://example.com/", "name": "fixture", "value": "authored-test-only", "httpOnly": true, "secure": true}, b.session, nil); err != nil {
		t.Fatal(err)
	}
	cookie, err := b.Cookies(ctx, "https://example.com/")
	if err != nil || !strings.Contains(cookie, "fixture=authored-test-only") {
		t.Fatal("HttpOnly plumbing failed", err)
	}
	other, _ := b.Cookies(ctx, "https://different.example/")
	if strings.Contains(other, "authored-test-only") {
		t.Fatal("origin cookie isolation failed")
	}
	image, err := b.Screenshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = jpeg.Decode(bytes.NewReader(image)); err != nil {
		t.Fatal("not a real rendered JPEG", err)
	}
	dir := b.dir
	b.Close()
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("ephemeral profile retained")
	}
	if len(loginBrowserSlots) != 0 {
		t.Fatal("runtime slot leaked")
	}
	t.Log("actual isolated engine via inherited pipes; HttpOnly synthetic-cookie origin scoping, screenshot and profile cleanup passed; not real platform sign-in")
}

func TestLoginHTMLOnlyFulfillsFirstExactIsolatedDocument(t *testing.T) {
	b := &loginBrowser{htmlURL: "https://auth.example.test/login", html: "owned HTML", session: "isolated"}
	for _, wrong := range [][4]string{
		{"https://auth.example.test/login?elsewhere", "GET", "Document", "isolated"},
		{"https://auth.example.test/login", "POST", "Document", "isolated"},
		{"https://auth.example.test/login", "GET", "Script", "isolated"},
		{"https://auth.example.test/login", "GET", "Document", "another-target"},
	} {
		if b.takeHTML(wrong[0], wrong[1], wrong[2], wrong[3]) != "" {
			t.Fatal("HTML leaked outside first exact navigation")
		}
	}
	if b.takeHTML(b.htmlURL, "GET", "Document", b.session) != "owned HTML" || b.takeHTML(b.htmlURL, "GET", "Document", b.session) != "" {
		t.Fatal("HTML was not one-shot")
	}
}

func TestIsolatedBrowserRendersPluginHTMLAtPermittedOrigin(t *testing.T) {
	binary := os.Getenv("SHANHAI_TEST_BROWSER")
	if binary == "" {
		t.Skip("set explicit runtime to verify actual isolated document rendering")
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "staging"), 0700); err != nil {
		t.Fatal(err)
	}
	b, err := startLoginBrowser(binary, root, plugin.WebSignIn{URL: "https://example.com/login", CookiesOf: "https://example.com/", Until: []string{"SID"}, HTML: `<!doctype html><title>Owned HTML contract</title><p id="result">Isolated</p><script>document.cookie='SID=authored-only; Secure; Path=/';</script>`})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		cookie, e := b.Cookies(ctx, "https://example.com/")
		if e == nil && strings.Contains(cookie, "SID=authored-only") {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("actual plugin document did not execute at expected origin", e)
		case <-time.After(20 * time.Millisecond):
		}
	}
	image, err := b.Screenshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := jpeg.Decode(bytes.NewReader(image)); err != nil {
		t.Fatal(err)
	}
	dir := b.dir
	b.Close()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("HTML sign-in profile retained")
	}
	t.Log("actual HTML document executed at HTTPS origin; synthetic cookie obtained; screenshot decoded; profile removed; no real platform login claimed")
}
