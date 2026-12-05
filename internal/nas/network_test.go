package nas

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"mygo-music/internal/music"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestUserProxyUIContractActualPluginTCPAndRestartIsolation(t *testing.T) {
	var hits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Host != "app-proxy-fixture.invalid" {
			t.Error("unexpected proxied destination")
		}
		fmt.Fprint(w, `{"title":"actual-proxy-response"}`)
	}))
	defer proxy.Close()
	dir := t.TempDir()
	s := testServer(t, dir)
	config := map[string]any{"enabled": true, "http": proxy.URL, "https": proxy.URL, "noProxy": "*.direct.invalid"}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/network", config))
	b := new(bytes.Buffer)
	z := zip.NewWriter(b)
	for name, body := range map[string]string{"plugin.json": `{"id":"proxy-fixture","name":"Proxy fixture","main":"index.js","permissions":{"network":["app-proxy-fixture.invalid"]}}`, "index.js": `export async function home(){const r=await fetch('http://app-proxy-fixture.invalid/page');return await r.json()}`} {
		f, _ := z.Create(name)
		fmt.Fprint(f, body)
	}
	z.Close()
	pending := unpack[map[string]any](t, upload(t, s, "alice", "api/plugins/upload", "proxy.zip", b.Bytes()))
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
	home := unpack[music.Browse](t, rpc(t, s, "alice", map[string]any{"source": "proxy-fixture", "method": "home"}))
	if home.Title != "actual-proxy-response" || hits.Load() != 1 {
		t.Fatal("plugin fetch did not use user proxy", home, hits.Load())
	}
	bob, _ := s.user("bob")
	a, _ := s.user("alice")
	target, _ := url.Parse("http://app-proxy-fixture.invalid/test")
	if p, e := bob.proxy(&http.Request{URL: target}); e != nil || p != nil {
		t.Fatal("proxy configuration leaked across users")
	}
	for _, raw := range []string{"http://127.0.0.1/private", "http://192.168.1.12/api/me", "http://localhost/node", "http://any.direct.invalid/file"} {
		u, _ := url.Parse(raw)
		p, e := a.proxy(&http.Request{URL: u})
		if e != nil || p != nil {
			t.Fatal("local/bypass did not stay direct", raw)
		}
	}
	for _, bad := range []string{"http://public.invalid:80", "http://user:secret@127.0.0.1:123", "http://127.0.0.1:123/path"} {
		if w := request(t, s, "alice", "POST", "api/network", map[string]any{"enabled": true, "http": bad}); w.Code != 400 {
			t.Fatal("invalid proxy accepted")
		}
	}
	// The same VM/transport observes a setting update without dropping cookies.
	config["enabled"] = false
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/network", config))
	if proxyURL, e := a.proxy(&http.Request{URL: target}); e != nil || proxyURL != nil {
		t.Fatal("disable did not take effect")
	}
	config["enabled"] = true
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/network", config))
	if home := unpack[music.Browse](t, rpc(t, s, "alice", map[string]any{"source": "proxy-fixture", "method": "home"})); home.Title != "actual-proxy-response" || hits.Load() != 2 {
		t.Fatal("existing VM ignored updated network policy")
	}
	s.Close()
	s = testServer(t, dir)
	again, _ := s.user("alice")
	if p, e := again.proxy(&http.Request{URL: target}); e != nil || p == nil || p.String() != proxy.URL {
		t.Fatal("saved app proxy lost on restart")
	}
	saved := request(t, s, "alice", "GET", "api/network", nil)
	var settings map[string]any
	json.Unmarshal(saved.Body.Bytes(), &settings)
	if settings["explicitProxy"] != true {
		t.Fatal(settings)
	}
	t.Log("real plugin fetch TCP hit configured per-user proxy; private/local/NO_PROXY direct; invalid endpoints refused; user isolation and persistence passed")
}
