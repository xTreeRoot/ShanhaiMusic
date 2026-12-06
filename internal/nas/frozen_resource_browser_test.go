package nas

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The fixture owns only synthetic data. All app HTTP/JS/decoders are served by
// the selected frozen executable, not this test process's linked Server.
func TestFrozenResourceActualOpaqueBrowser(t *testing.T) {
	directory, binary := os.Getenv("SHANHAI_FROZEN_RESOURCE_PROBE"), os.Getenv("SHANHAI_FROZEN_RESOURCE_BINARY")
	if directory == "" || binary == "" {
		t.Skip("explicit owned frozen probe required")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	parent, parentSHA := attachmentParentProbe(t)
	if len(parent) == 0 {
		t.Fatal("frozen real parent module required")
	}
	s := testServer(t, "")
	if os.Getenv("SHANHAI_FROZEN_PLAYER_BAR_MODE") == "1" {
		installPlayerBarFixture(t, s, "queue-browser")
	} else {
		installResourceFileFixture(t, s, "queue-browser")
	}
	s.Close()
	token := filepath.Join(directory, "fixture-token")
	if err := os.WriteFile(token, []byte(testToken), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(token) })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	log, err := os.OpenFile(filepath.Join(directory, "app.stderr"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	command := exec.Command(binary, "--listen", address, "--data-dir", s.cfg.DataDir, "--token-file", token)
	command.Stdout = log
	command.Stderr = log
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	defer func() {
		_ = command.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = command.Process.Kill()
			<-done
		}
	}()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	defer transport.CloseIdleConnections()
	ready := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(40 * time.Millisecond) {
		response, e := client.Get("http://" + address + "/apps/shanhai/healthz")
		if e == nil {
			_ = response.Body.Close()
			if response.StatusCode == 200 {
				ready = true
				break
			}
		}
	}
	if !ready {
		t.Fatal("frozen app failed to become healthy; see owned app.stderr")
	}
	upstream, _ := url.Parse("http://" + address)
	launch := "/apps/shanhai/_session/" + strings.Repeat("b", 43) + "/"
	var mu sync.Mutex
	observed := []map[string]any{}
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	proxy.Transport = transport
	director := proxy.Director
	proxy.Director = func(r *http.Request) {
		director(r)
		r.URL.Path = "/apps/shanhai/" + strings.TrimPrefix(r.URL.Path, launch)
		r.Header.Del("Origin")
		r.Header.Del("Sec-Fetch-Site")
		r.Header.Del("Authorization")
		r.Header.Del("Cookie")
		r.Header.Set("X-NAS-App-Token", testToken)
		r.Header.Set("X-NAS-User", "queue-browser")
	}
	proxy.ModifyResponse = func(r *http.Response) error {
		prefix := "http://" + r.Request.Host + launch
		r.Header.Set("Content-Security-Policy", "default-src 'none'; script-src "+prefix+"; style-src "+prefix+"; connect-src "+prefix+"; img-src "+prefix+" data: blob:; media-src "+prefix+" blob:; object-src 'none'; base-uri 'none'; form-action "+prefix+"; frame-ancestors http://"+r.Request.Host+"; sandbox allow-scripts allow-forms allow-downloads")
		r.Header.Set("Access-Control-Allow-Origin", "null")
		if strings.HasPrefix(r.Request.URL.Path, "/apps/shanhai/media/") || strings.HasPrefix(r.Request.URL.Path, "/apps/shanhai/vendor/pdfjs/wasm/") {
			mu.Lock()
			observed = append(observed, map[string]any{"status": r.StatusCode, "method": r.Request.Method, "contentType": r.Header.Get("Content-Type"), "attachment": strings.HasPrefix(r.Header.Get("Content-Disposition"), "attachment"), "length": r.ContentLength, "asset": strings.TrimPrefix(r.Request.URL.Path, "/apps/shanhai/")})
			mu.Unlock()
		}
		return nil
	}
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, attachmentParentHTML(launch))
			return
		case "/probe/attachment-parent.mjs":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = w.Write(parent)
			return
		case "/probe/status":
			mu.Lock()
			defer mu.Unlock()
			reply(w, map[string]any{"mediaRequests": observed, "frozenAppPID": command.Process.Pid})
			return
		}
		if !strings.HasPrefix(r.URL.Path, launch) {
			w.WriteHeader(404)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" && origin != "null" && origin != "http://"+r.Host {
			w.WriteHeader(403)
			return
		}
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Origin", "null")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Shanhai-Request")
			w.Header().Set("Access-Control-Allow-Methods", "GET,HEAD,POST,OPTIONS")
			w.WriteHeader(204)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	defer gateway.Close()
	metadata := map[string]any{"url": gateway.URL, "launchPath": launch, "frozenBinary": binary, "appPID": command.Process.Pid, "pid": os.Getpid(), "dataRoot": s.cfg.DataDir, "parentModuleSHA256": parentSHA, "syntheticOnly": true, "stopFile": filepath.Join(directory, "stop")}
	b, _ := json.MarshalIndent(metadata, "", "  ")
	if err = os.WriteFile(filepath.Join(directory, "server.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("FROZEN_RESOURCE_READY", gateway.URL)
	for deadline := time.Now().Add(10 * time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if _, err = os.Stat(filepath.Join(directory, "stop")); err == nil {
			mu.Lock()
			b, _ = json.MarshalIndent(map[string]any{"mediaRequests": observed}, "", "  ")
			mu.Unlock()
			if err = os.WriteFile(filepath.Join(directory, "after.json"), b, 0600); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("owned frozen browser probe timed out")
}
