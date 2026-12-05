package nas

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"mygo-music/internal/plugin"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mygo-music/internal/music"
)

const testToken = "test-only-not-a-real-credential-0123456789abcdef"

func testServer(t *testing.T, dir string) *Server {
	t.Helper()
	if dir == "" {
		dir = t.TempDir()
	}
	s, err := New(Config{DataDir: dir, BasePath: "/apps/shanhai/", Token: testToken})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}
func request(t *testing.T, s *Server, user, method, route string, input any) *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(b)
	}
	r := httptest.NewRequest(method, "http://nas.test/apps/shanhai/"+route, body)
	r.RemoteAddr = "127.0.0.1:3333"
	if user != "" {
		r.Header.Set("X-NAS-App-Token", testToken)
		r.Header.Set("X-NAS-User", user)
	}
	r.Header.Set("X-Shanhai-Request", "1")
	if input != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func unpack[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	if w.Code != 200 {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
	}
	var value T
	if err := json.Unmarshal(w.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}
func rpc(t *testing.T, s *Server, user string, input map[string]any) *httptest.ResponseRecorder {
	return request(t, s, user, "POST", "api/source", input)
}
func upload(t *testing.T, s *Server, user, route, name string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	f, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write(data)
	_ = writer.Close()
	r := httptest.NewRequest("POST", "http://nas.test/apps/shanhai/"+route, &b)
	r.RemoteAddr = "127.0.0.1:3333"
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.Header.Set("X-Shanhai-Request", "1")
	r.Header.Set("X-NAS-App-Token", testToken)
	r.Header.Set("X-NAS-User", user)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func wavBytes() []byte {
	const samples = 8000
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+samples*2))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, uint32(16))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint32(8000))
	_ = binary.Write(&b, binary.LittleEndian, uint32(16000))
	_ = binary.Write(&b, binary.LittleEndian, uint16(2))
	_ = binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(samples*2))
	for i := 0; i < samples; i++ {
		_ = binary.Write(&b, binary.LittleEndian, int16((i%80-40)*200))
	}
	return b.Bytes()
}
func tracksReady(t *testing.T, s *Server, user string) []music.Track {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		out := unpack[music.SearchResult](t, rpc(t, s, user, map[string]any{"source": "local", "method": "search", "kind": "tracks", "query": "", "offset": 0}))
		u, _ := s.user(user)
		if len(out.Tracks) > 0 && !u.local.Scanning() {
			return out.Tracks
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("local index did not finish")
	return nil
}
func TestAuthenticationCSRFAndSubpathMIME(t *testing.T) {
	s := testServer(t, "")
	for _, route := range []string{"", "style.css", "main.mjs", "api/bootstrap", "media/unknown"} {
		w := request(t, s, "", "GET", route, nil)
		if w.Code != 401 {
			t.Fatalf("anonymous %q=%d", route, w.Code)
		}
	}
	if w := request(t, s, "", "GET", "healthz", nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	for route, typ := range map[string]string{"": "text/html", "style.css": "text/css", "main.mjs": "text/javascript", "api.mjs": "text/javascript"} {
		w := request(t, s, "alice", "GET", route, nil)
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), typ) {
			t.Fatalf("MIME %s: %d %s", route, w.Code, w.Header())
		}
	}
	r := httptest.NewRequest("POST", "http://nas.test/apps/shanhai/api/state", strings.NewReader(`{"operation":"clearHistory"}`))
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("X-NAS-App-Token", testToken)
	r.Header.Set("X-NAS-User", "alice")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Shanhai-Request", "1")
	r.Header.Set("Origin", "https://evil.test")
	for _, origin := range []string{"https://evil.test", "null"} {
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("origin %q accepted: %d", origin, w.Code)
		}
	}
	r.Header.Del("Origin")
	r.Header.Set("X-NAS-App-Token", "forged")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("forged subject accepted")
	}
	t.Log("anonymous=401; forged-token=401; foreign/null-backend-origin=403; subpath HTML/CSS/JS MIME verified")
}
func TestRealLocalPlaybackRangeAndUserIsolation(t *testing.T) {
	s := testServer(t, "")
	data := wavBytes()
	unpack[map[string]any](t, upload(t, s, "alice", "api/upload", "Original-CC0-Test.wav", data))
	tracks := tracksReady(t, s, "alice")
	track := tracks[0]
	media := unpack[map[string]string](t, request(t, s, "alice", "POST", "api/play", map[string]any{"source": "local", "id": track.ID, "quality": "high"}))
	route := strings.TrimPrefix(media["url"], "./")
	full := request(t, s, "alice", "GET", route, nil)
	if full.Code != 200 || !bytes.Equal(full.Body.Bytes(), data) {
		t.Fatal("actual WAV bytes differ")
	}
	if !strings.HasPrefix(full.Header().Get("Content-Type"), "audio/") {
		t.Fatal(full.Header())
	}
	r := httptest.NewRequest("GET", "http://nas.test/apps/shanhai/"+route, nil)
	r.RemoteAddr = "127.0.0.1:3"
	r.Header.Set("X-NAS-App-Token", testToken)
	r.Header.Set("X-NAS-User", "alice")
	r.Header.Set("Range", "bytes=4096-8191")
	rangeOut := httptest.NewRecorder()
	s.ServeHTTP(rangeOut, r)
	if rangeOut.Code != 206 || !bytes.Equal(rangeOut.Body.Bytes(), data[4096:8192]) || rangeOut.Header().Get("Content-Range") != "bytes 4096-8191/16044" {
		t.Fatalf("Range: %d %s", rangeOut.Code, rangeOut.Header())
	}
	r.Method = "HEAD"
	head := httptest.NewRecorder()
	s.ServeHTTP(head, r)
	if head.Code != 206 || head.Body.Len() != 0 {
		t.Fatalf("HEAD %d %d", head.Code, head.Body.Len())
	}
	if out := request(t, s, "bob", "GET", route, nil); out.Code != 404 {
		t.Fatalf("cross-user media=%d", out.Code)
	}
	bob := unpack[music.SearchResult](t, rpc(t, s, "bob", map[string]any{"source": "local", "method": "search", "kind": "tracks", "query": ""}))
	if len(bob.Tracks) != 0 {
		t.Fatal("cross-user library leak")
	}
	sum := sha256.Sum256(data)
	t.Logf("actual authored WAV sha256=%x bytes=%d; full=200; seek-range=206 bytes=4096-8191; HEAD=206 empty; other-user=404", sum, len(data))
}
func TestPersistenceAcrossRestartWithSameInputs(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	unpack[map[string]any](t, upload(t, s, "alice", "api/upload", "Original.wav", wavBytes()))
	track := tracksReady(t, s, "alice")[0]
	unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": "local", "method": "like", "id": track.ID, "on": true}))
	list := unpack[music.Playlist](t, rpc(t, s, "alice", map[string]any{"source": "local", "method": "createPlaylist", "name": "persistent playlist"}))
	unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": "local", "method": "addToPlaylist", "id": list.ID, "ids": []string{track.ID}}))
	unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": "local", "method": "played", "track": track}))
	for _, input := range []map[string]any{{"operation": "settings", "settings": map[string]string{"quality": "lossless", "mode": "loop"}}, {"operation": "session", "queue": []music.Track{track}, "index": 0, "position": .625}, {"operation": "favorite", "track": track, "on": true}, {"operation": "fusion", "fusion": map[string]any{"operation": "create", "title": "fusion persist", "tracks": []map[string]any{{"source": "local", "device": "nas", "id": track.ID, "title": track.Name}}}}} {
		unpack[State](t, request(t, s, "alice", "POST", "api/state", input))
	}
	s.Close()
	restored := testServer(t, dir)
	tracksReady(t, restored, "alice")
	state := unpack[State](t, request(t, restored, "alice", "GET", "api/state", nil))
	if state.Settings["quality"] != "lossless" || len(state.Queue) != 1 || state.Position != .625 || len(state.History) != 1 || len(state.Favorites) != 1 || len(state.Fusion.Playlists) != 1 {
		t.Fatalf("not restored: %+v", state)
	}
	got := unpack[music.Playlist](t, rpc(t, restored, "alice", map[string]any{"source": "local", "method": "playlist", "id": list.ID}))
	if len(got.Tracks) != 1 {
		t.Fatal("local playlist lost")
	}
	liked := unpack[music.Page](t, rpc(t, restored, "alice", map[string]any{"source": "local", "method": "liked"}))
	if len(liked.Tracks) != 1 {
		t.Fatal("local likes lost")
	}
	bob := unpack[State](t, request(t, restored, "bob", "GET", "api/state", nil))
	if len(bob.Queue) > 0 || len(bob.Favorites) > 0 || len(bob.Fusion.Playlists) > 0 {
		t.Fatal("cross-user state leak")
	}
	t.Log("restart restored local likes/playlist, fusion playlist, app favorites/history/settings/queue/position; bob remained empty")
}
func fixturePlugin(t *testing.T, version, permissions string) []byte {
	t.Helper()
	manifest := fmt.Sprintf(`{"id":"nas-contract-fixture","name":"Contract fixture (test only)","version":%q,"main":"index.js","permissions":%s,"settings":[{"key":"greeting","label":"Greeting"}]}`, version, permissions)
	js := `const track={id:'one',name:'Owned fixture',album:{},duration:1000};export function home(){return {title:host.setting('greeting')||'Fixture',sections:[{tracks:[track]}]}};export function search({offset}){return {tracks:[track],more:offset===0,nextOffset:offset===0?17:0}};export function signIn(){host.signInPrompt({qr:'shanhai-test-only',text:'Testing'});host.storage.set('account',{id:'fixture-owner',name:'Test owner'});return host.storage.get('account')};export function account(){return host.storage.get('account')||null};export function stream(){return {url:'file://'+host.dir+'/owned.wav',type:'wav'}};export function lyrics(){return {lrc:'[00:00.00]First\n[00:00.50]Second'}};`
	var b bytes.Buffer
	writer := zip.NewWriter(&b)
	for name, data := range map[string][]byte{"plugin.json": []byte(manifest), "index.js": []byte(js), "owned.wav": wavBytes()} {
		f, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write(data)
	}
	_ = writer.Close()
	return b.Bytes()
}
func installFixture(t *testing.T, s *Server, version string) {
	t.Helper()
	pending := unpack[map[string]any](t, upload(t, s, "alice", "api/plugins/upload", "fixture.zip", fixturePlugin(t, version, `{"network":[]}`)))
	bad := request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": "forged"})
	if bad.Code != 409 {
		t.Fatal("permissions not explicitly confirmed")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
}
func TestPluginRealRuntimeInstallUpgradeAndRetainedStorage(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	installFixture(t, s, "1.0.0")
	call := func(method string, params map[string]any) *httptest.ResponseRecorder {
		if params == nil {
			params = map[string]any{}
		}
		params["source"] = "nas-contract-fixture"
		params["method"] = method
		return rpc(t, s, "alice", params)
	}
	found := unpack[music.SearchResult](t, call("search", map[string]any{"query": "Owned", "kind": "tracks", "offset": 0}))
	if len(found.Tracks) != 1 || found.Tracks[0].Source != "nas-contract-fixture" || found.NextOffset != 17 {
		t.Fatal(found)
	}
	unpack[map[string]any](t, call("setSetting", map[string]any{"key": "greeting", "value": "Persisted setting"}))
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/signin", map[string]any{"source": "nas-contract-fixture"}))
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		out := unpack[signIn](t, request(t, s, "alice", "GET", "api/signin?source=nas-contract-fixture", nil))
		if out.Status == "complete" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	account := unpack[*music.Account](t, call("account", nil))
	if account == nil || account.ID != "fixture-owner" {
		t.Fatal("real host.storage account missing")
	}
	lines := unpack[music.Lyrics](t, call("lyrics", map[string]any{"id": "one"}))
	if len(lines.Lines) != 2 || lines.Lines[1].Start != 500 {
		t.Fatal(lines)
	}
	if out := call("stream", map[string]any{"id": "one"}); out.Code != 422 {
		t.Fatal("raw media URL exposed")
	}
	media := unpack[map[string]string](t, request(t, s, "alice", "POST", "api/play", map[string]any{"source": "nas-contract-fixture", "id": "one", "quality": "high"}))
	if bytes.Contains([]byte(media["url"]), []byte("file:")) {
		t.Fatal("file path exposed")
	}
	full := request(t, s, "alice", "GET", strings.TrimPrefix(media["url"], "./"), nil)
	if full.Code != 200 || !bytes.Equal(full.Body.Bytes(), wavBytes()) {
		t.Fatal("plugin asset playback failed")
	}
	installFixture(t, s, "1.0.1")
	if got := unpack[*music.Account](t, call("account", nil)); got == nil || got.ID != "fixture-owner" {
		t.Fatal("upgrade deleted plugin account")
	}
	if got := unpack[string](t, call("setting", map[string]any{"key": "greeting"})); got != "Persisted setting" {
		t.Fatal("upgrade deleted setting")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": "nas-contract-fixture", "enabled": false}))
	if out := request(t, s, "alice", "GET", strings.TrimPrefix(media["url"], "./"), nil); out.Code != 403 {
		t.Fatal("disabled plugin grant still served")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "remove", "id": "nas-contract-fixture"}))
	installFixture(t, s, "1.0.2")
	if out := call("account", nil); out.Code != 404 {
		t.Fatal("disabled source should remain disabled")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": "nas-contract-fixture", "enabled": true}))
	if got := unpack[*music.Account](t, call("account", nil)); got == nil || got.ID != "fixture-owner" {
		t.Fatal("remove/reinstall lost account")
	}
	s.Close()
	restored := testServer(t, dir)
	if got := unpack[*music.Account](t, rpc(t, restored, "alice", map[string]any{"source": "nas-contract-fixture", "method": "account"})); got == nil || got.ID != "fixture-owner" {
		t.Fatal("restart lost account")
	}
	t.Log("real JS runtime: ZIP confirmation, search pagination, shared lyric parser, source asset WAV, upgrade/remove/reinstall/restart retained isolated host.storage")
}
func TestRejectNativePermissionsAndUnsafeMedia(t *testing.T) {
	s := testServer(t, "")
	pending := unpack[map[string]any](t, upload(t, s, "alice", "api/plugins/upload", "fixture.zip", fixturePlugin(t, "1.0.0", `{"process":["sh"],"torrent":true}`)))
	out := request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]})
	if out.Code != 422 {
		t.Fatal("unsupported native permissions accepted")
	}
	u, _ := s.user("alice")
	for _, address := range []string{"file:///etc/passwd", "http://127.0.0.1:15244/api/me", "http://169.254.169.254/latest/meta-data/", "https://public.example/anything", "data:text/plain,hello"} {
		if err := s.authorize(u, mediaGrant{source: "local", address: address}); err == nil {
			t.Fatal("unsafe media accepted", address)
		}
	}
	if out := rpc(t, s, "alice", map[string]any{"source": "nonexistent", "method": "home"}); out.Code != 404 {
		t.Fatal("missing source not rejected")
	}
}
func TestCorruptStateNeverReset(t *testing.T) {
	s := testServer(t, "")
	u, err := s.user("alice")
	if err != nil {
		t.Fatal(err)
	}
	dir := s.cfg.DataDir
	state := filepath.Join(u.dir, "state.json")
	if err = os.WriteFile(state, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	s.Close()
	restored := testServer(t, dir)
	out := request(t, restored, "alice", "GET", "api/state", nil)
	if out.Code != 500 {
		t.Fatal(out.Code)
	}
	data, _ := os.ReadFile(state)
	if string(data) != "{broken" {
		t.Fatal("corrupt state silently overwritten")
	}
	sum := sha256.Sum256(data)
	t.Log("corrupt state retained sha256=" + hex.EncodeToString(sum[:]))
}

func TestPlaylistCredentialsDoNotCrossCDNAndArtworkHeadersAreReused(t *testing.T) {
	s := testServer(t, "")
	u, _ := s.user("alice")
	dir := t.TempDir()
	manifest := `{"id":"headers-fixture","name":"Headers test only","main":"index.js","permissions":{"network":["*.example.test"]},"requestHeaders":[{"hosts":["cdn.example.test"],"kinds":["image","audio"],"headers":{"X-Contract-Header":"declared-cdn-only"}}]}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte(`export function home(){return {}}`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := plugin.Load(dir, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u.plugins[p.Info().ID] = p
	base, _ := url.Parse("https://origin.example.test/master.m3u8")
	parent := mediaGrant{source: p.Info().ID, address: base.String(), headers: map[string]string{"Cookie": "test-only-not-a-real-cookie"}, kind: "audio"}
	output, err := s.playlist(u, parent, base, "#EXTM3U\nhttps://cdn.example.test/segment.ts\n/same-host.ts\n#EXT-X-KEY:METHOD=AES-128,URI=\"https://cdn.example.test/key\"\n")
	if err != nil || strings.Contains(output, "https:") {
		t.Fatal(output, err)
	}
	for _, g := range u.grants {
		if strings.Contains(g.address, "cdn.example.test") {
			if g.headers["Cookie"] != "" {
				t.Fatal("stream cookie leaked across CDN")
			}
			if g.headers["X-Contract-Header"] != "declared-cdn-only" {
				t.Fatal("declared CDN headers missing")
			}
		}
		if strings.Contains(g.address, "origin.example.test") && g.headers["Cookie"] != "test-only-not-a-real-cookie" {
			t.Fatal("same-origin stream header lost")
		}
	}
	href, err := s.grant(u, mediaGrant{source: p.Info().ID, address: "https://cdn.example.test/artwork.jpg", kind: "image"})
	if err != nil {
		t.Fatal(err)
	}
	g := u.grants[strings.TrimPrefix(href, "./media/")]
	if g.headers["X-Contract-Header"] != "declared-cdn-only" {
		t.Fatal("image declaration not reused")
	}
	t.Log("HLS different-host segments/keys drop original stream credentials; per-host desktop headers apply to audio/video/artwork; browser receives opaque handles only")
}
