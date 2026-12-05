package nas

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt-in opaque-frame browser check. Authentication and CORS are test-fixture
// gateway behavior only; the production application security policy is unchanged.
func TestSongMenuOpaqueBrowserProbe(t *testing.T) {
	directory := os.Getenv("SHANHAI_MENU_BROWSER_PROBE")
	if directory == "" {
		t.Skip("explicit owned browser probe directory required")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	s := testServer(t, "")
	clipboardWrite := os.Getenv("SHANHAI_MENU_CLIPBOARD_WRITE") == "1"
	allow := "autoplay"
	if clipboardWrite {
		allow += "; clipboard-write *"
	}
	for _, rich := range []bool{false, true} {
		id, name := "menu-minimal", "精简能力"
		if rich {
			id, name = "menu-rich", "菜单验收"
		}
		script := `const track={id:'owned',name:'清晨',artists:[{id:'a',name:'甲'},{id:'b',name:'乙'}],album:{id:'album',name:'片刻'},showId:'podcast',url:'https://example.test/public-song',duration:24000};export function home(){return {sections:[{tracks:[track]}]}};`
		if rich {
			script += `export function artist(){return {artist:{id:'a',name:'甲'},tracks:[]}};export function album(){return {album:{id:'album',name:'片刻'},tracks:[]}};export function show(){return {show:{id:'podcast',name:'自有播客'},episodes:[]}};export function comments(){return {comments:[]}};`
		}
		var buffer bytes.Buffer
		z := zip.NewWriter(&buffer)
		manifest, _ := json.Marshal(map[string]any{"id": id, "name": name, "version": "1.0.0", "permissions": map[string]any{"network": []string{}}})
		for path, body := range map[string]string{"plugin.json": string(manifest), "index.js": script} {
			f, err := z.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.WriteString(f, body); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		ticket := unpack[map[string]any](t, upload(t, s, "menu-browser", "api/plugins/upload", "owned.zip", buffer.Bytes()))
		unpack[map[string]any](t, request(t, s, "menu-browser", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": ticket["ticket"], "permissionsSHA256": ticket["permissionsSHA256"]}))
	}
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, strings.ReplaceAll(`<!doctype html><title>山海菜单沙箱验收</title><iframe title="山海" sandbox="allow-scripts allow-forms allow-downloads" referrerpolicy="no-referrer" allow="PROBE_ALLOW" src="/apps/shanhai/" style="width:100%;height:85vh;border:0"></iframe><textarea aria-label="粘贴回读"></textarea>`, "PROBE_ALLOW", allow))
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" && origin != "null" && origin != "http://"+r.Host {
			w.WriteHeader(403)
			return
		}
		if origin == "null" {
			w.Header().Set("Access-Control-Allow-Origin", "null")
			w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Shanhai-Request")
			w.Header().Set("Vary", "Origin")
		}
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		r.Header.Del("Origin")
		r.Header.Del("Sec-Fetch-Site")
		r.Header.Set("X-NAS-App-Token", testToken)
		r.Header.Set("X-NAS-User", "menu-browser")
		response := httptest.NewRecorder()
		s.ServeHTTP(response, r)
		// Test-only DOM diagnostics: record route/activation/count, never text.
		if strings.HasSuffix(r.URL.Path, "/api.mjs") {
			body := response.Body.String()
			body = strings.Replace(body, `node.addEventListener("click", () => {`, `node.addEventListener("click", (event) => { document.documentElement.dataset.probeTrusted=String(event.isTrusted);`, 1)
			body = strings.Replace(body, `try { await navigator.clipboard.writeText(text); return; }`, `try { document.documentElement.dataset.probeCopy="modern-start"; await navigator.clipboard.writeText(text); document.documentElement.dataset.probeCopy="modern-ok"; return; }`, 1)
			body = strings.Replace(body, `event.clipboardData.setData("text/plain", text);`, `document.documentElement.dataset.probeCopyEvent="fired"; event.clipboardData.setData("text/plain", text);`, 1)
			body = strings.Replace(body, `copied = document.execCommand?.("copy") === true;`, `copied = document.execCommand?.("copy") === true; document.documentElement.dataset.probeCopy="fallback:"+copied; document.documentElement.dataset.probeField=JSON.stringify({focused:document.activeElement===field,start:field.selectionStart,end:field.selectionEnd,length:field.value.length});`, 1)
			response.Body.Reset()
			_, _ = response.Body.WriteString(body)
			response.Header().Del("Content-Length")
		}
		for name, values := range response.Header() {
			for _, value := range values {
				w.Header().Add(name, value)
			}
		}
		prefix := "http://" + r.Host + "/apps/shanhai/"
		w.Header().Set("Content-Security-Policy", fmt.Sprintf("default-src 'none'; script-src %s; style-src %s; connect-src %s; img-src %s data:; media-src %s blob:; font-src %s; object-src 'none'; base-uri 'none'; form-action %s; frame-ancestors http://%s", prefix, prefix, prefix, prefix, prefix, prefix, prefix, r.Host))
		w.WriteHeader(response.Code)
		_, _ = io.Copy(w, response.Body)
	}))
	defer local.Close()
	record, _ := json.MarshalIndent(map[string]any{"url": local.URL + "/", "pid": os.Getpid(), "syntheticOnly": true, "sandbox": "allow-scripts allow-forms allow-downloads", "clipboardWriteDelegated": clipboardWrite, "iframeAllow": allow, "clipboardPolicy": "opaque origin; no clipboard-read delegation", "stopFile": filepath.Join(directory, "stop")}, "", "  ")
	if err := os.WriteFile(filepath.Join(directory, "server.json"), record, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("SONG_MENU_BROWSER_READY", local.URL)
	deadline := time.NewTimer(10 * time.Minute)
	defer deadline.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			if _, err := os.Stat(filepath.Join(directory, "stop")); err == nil {
				t.Log("owned opaque-frame probe stopped")
				return
			}
		case <-deadline.C:
			t.Fatal("owned browser probe timed out")
		}
	}
}
