package nas

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mygo-music/internal/cenc"
	"mygo-music/internal/music"
	"mygo-music/internal/plugin"
)

func encryptedFixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../cenc/testdata/authored-cenc.m4a")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Actual TLS with test-owned names/certificate. Production permission and
// redirect validation remains active; only fixture DNS/trust is injected.
func cencTLSFixture(t *testing.T, handler http.Handler) *http.Client {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "authored audio fixture"}, DNSNames: []string{"audio.example.test", "cdn.example.test", "outside.example.test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true, IsCA: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyBytes, _ := x509.MarshalECPrivateKey(key)
	certificate, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes}))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
	server.StartTLS()
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	parsed, _ := x509.ParseCertificate(der)
	roots.AddCert(parsed)
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, Proxy: nil, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport}
}

func installCENCFixture(t *testing.T, s *Server, who string) *plugin.Plugin {
	t.Helper()
	var bytes bytes.Buffer
	z := zip.NewWriter(&bytes)
	for name, content := range map[string]string{
		"plugin.json": `{"id":"authorized-cenc-fixture","name":"CENC验收","version":"1.0.0","permissions":{"network":["audio.example.test","cdn.example.test"]}}`,
		"index.js":    `export function account(){return {id:String(host.capabilities.cencAudio===true)}};export function home(){return {sections:[{tracks:[{id:'authored',name:'CENC自有音频',duration:150}]}]}};export function signOut(){};export function stream({id}){if(!host.capabilities.cencAudio)throw {code:'unsupported',message:'No CENC policy'};return {url:'https://audio.example.test/'+id,type:'m4a',headers:{'Cookie':'test-session-only','X-Fixture':'owned','Range':'bytes=0-1'},encryption:{scheme:'cenc',key:'00112233445566778899aabbccddeeff'}}}`,
	} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(f, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	pending := unpack[map[string]any](t, upload(t, s, who, "api/plugins/upload", "authored.zip", bytes.Bytes()))
	unpack[map[string]any](t, request(t, s, who, "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
	u, _ := s.user(who)
	return u.plugins["authorized-cenc-fixture"]
}

func TestCENCActualTLSPluginPreparationRangeAndIsolation(t *testing.T) {
	s := testServer(t, "")
	p := installCENCFixture(t, s, "alice")
	u, _ := s.user("alice")
	cipher := encryptedFixture(t)
	key, _ := cenc.Key("00112233445566778899aabbccddeeff")
	clear, err := cenc.Decode(context.Background(), cipher, key)
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	client := cencTLSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Host == "audio.example.test" {
			if r.Header.Get("Cookie") != "test-session-only" || r.Header.Get("X-Fixture") != "owned" || r.Header.Get("Range") != "" {
				t.Error("authorized request headers lost or partial range forwarded")
			}
			switch r.URL.Path {
			case "/denied":
				http.Redirect(w, r, "https://outside.example.test/not-allowed?secret=never-log-this", 302)
			case "/bad":
				_, _ = w.Write([]byte("invalid encrypted container"))
			case "/huge":
				w.Header().Set("Content-Length", strconv.Itoa(cenc.MaxBytes+1))
			default:
				http.Redirect(w, r, "https://cdn.example.test/owned.m4a", 302)
			}
			return
		}
		if r.Host != "cdn.example.test" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Fixture") != "" {
			t.Error("cross-host redirect leaked source headers or reached undeclared host")
		}
		w.Header().Set("Content-Type", "audio/mp4")
		_, _ = w.Write(cipher)
	}))
	p.OnCENCAudio(func(ctx context.Context, input *music.Stream) (*music.Stream, error) {
		return s.prepareCENCUsing(ctx, u, p, input, client)
	})
	if got := unpack[music.Account](t, rpc(t, s, "alice", map[string]any{"source": p.Info().ID, "method": "account"})); got.ID != "true" {
		t.Fatal("actual implemented CENC policy was not advertised")
	}
	prepare := func(id string) *httptest.ResponseRecorder {
		return request(t, s, "alice", "POST", "api/play", map[string]any{"source": p.Info().ID, "id": id, "quality": "high"})
	}
	media := unpack[map[string]string](t, prepare("authorized"))
	serialized, _ := json.Marshal(media)
	for _, secret := range []string{"00112233445566778899aabbccddeeff", "encryption", "example.test", preparedAudioScheme} {
		if bytes.Contains(serialized, []byte(secret)) {
			t.Fatal("upstream authorization reached browser JSON")
		}
	}
	route := strings.TrimPrefix(media["url"], "./")
	full := request(t, s, "alice", "GET", route, nil)
	if full.Code != 200 || !bytes.Equal(full.Body.Bytes(), clear) || full.Header().Get("Content-Type") != "audio/mp4" {
		t.Fatal("actual prepared media did not reach browser handler", full.Code)
	}
	r := httptest.NewRequest("GET", "http://nas.test/apps/shanhai/"+route, nil)
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("X-NAS-App-Token", testToken)
	r.Header.Set("X-NAS-User", "alice")
	r.Header.Set("Range", "bytes=32-95")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 206 || !bytes.Equal(w.Body.Bytes(), clear[32:96]) || w.Header().Get("Content-Range") != "bytes 32-95/"+strconv.Itoa(len(clear)) {
		t.Fatal("prepared Range mismatch", w.Code, w.Header())
	}
	if head := request(t, s, "alice", "HEAD", route, nil); head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Length") != strconv.Itoa(len(clear)) {
		t.Fatal("prepared HEAD mismatch")
	}
	if other := request(t, s, "bob", "GET", route, nil); other.Code != 404 {
		t.Fatal("prepared grant crossed user boundary")
	}
	before := requests.Load()
	unpack[map[string]string](t, prepare("authorized"))
	if requests.Load() != before {
		t.Fatal("matching per-instance authorization cache missed")
	}
	for _, id := range []string{"denied", "bad", "huge"} {
		response := prepare(id)
		if response.Code == 200 || strings.Contains(response.Body.String(), "never-log-this") || strings.Contains(response.Body.String(), "https://") {
			t.Fatal("invalid response/permission accepted or secret leaked", id)
		}
	}
	unpack[map[string]any](t, rpc(t, s, "alice", map[string]any{"source": p.Info().ID, "method": "signOut"}))
	if old := request(t, s, "alice", "GET", route, nil); old.Code == 200 {
		t.Fatal("sign-out retained prepared capability")
	}
	if raw := rpc(t, s, "alice", map[string]any{"source": p.Info().ID, "method": "stream", "id": "authorized"}); raw.Code != 422 {
		t.Fatal("raw encrypted resource exposed through generic RPC")
	}
	for _, name := range []string{"state.json", "plugin-data/authorized-cenc-fixture/storage.json"} {
		data, err := os.ReadFile(filepath.Join(u.dir, name))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("00112233445566778899aabbccddeeff")) || bytes.Contains(data, clear) {
			t.Fatal("key or clear audio persisted in DATA")
		}
	}
	t.Log("actual TLS+real JS+AES-CTR prepare+authenticated GET/HEAD/Range passed; redirect header/permission checks, cache, signout and user isolation; no platform content/credentials")
}

func TestCENCRejectsCancellationAndClosedHost(t *testing.T) {
	s := testServer(t, "")
	p := installCENCFixture(t, s, "alice")
	u, _ := s.user("alice")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.prepareCENC(ctx, u, p, &music.Stream{}); !errors.Is(err, context.Canceled) {
		t.Fatal("request cancellation not propagated", err)
	}
	s.Close()
	if _, err := s.prepareCENC(context.Background(), u, p, &music.Stream{}); err == nil {
		t.Fatal("closed host prepared new audio")
	}
}

func TestCENCInflightAuthorizationRevocationAndConcurrencyBound(t *testing.T) {
	s := testServer(t, "")
	p := installCENCFixture(t, s, "alice")
	u, _ := s.user("alice")
	input := func(id string) *music.Stream {
		return &music.Stream{URL: "https://audio.example.test/" + id, Type: "m4a", Encryption: &music.AudioEncryption{Scheme: "cenc", Key: "00112233445566778899aabbccddeeff"}}
	}
	entered := make(chan struct{}, 3)
	release := make(chan struct{})
	cipher := encryptedFixture(t)
	client := cencTLSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		select {
		case <-release:
			_, _ = w.Write(cipher)
		case <-r.Context().Done():
		}
	}))
	done := make(chan error, 2)
	for _, id := range []string{"first", "second"} {
		go func(id string) {
			_, err := s.prepareCENCUsing(context.Background(), u, p, input(id), client)
			done <- err
		}(id)
	}
	for range 2 {
		select {
		case <-entered:
		case <-time.After(3 * time.Second):
			t.Fatal("two preparation requests did not reach TLS fixture")
		}
	}
	if _, err := s.prepareCENCUsing(context.Background(), u, p, input("third"), client); err == nil {
		t.Fatal("third preparation exceeded the two-worker bound")
	}
	oldEpoch := u.preparedEpoch.Load()
	s.forgetPrepared(u, p.Info().ID) // Same invalidation used by successful signOut/signIn.
	close(release)
	for range 2 {
		if err := <-done; err == nil {
			t.Fatal("revoked in-flight content reentered cache")
		}
	}
	s.preparedMu.Lock()
	count := len(s.prepared)
	s.preparedMu.Unlock()
	if count != 0 {
		t.Fatal("revoked content remained in memory cache")
	}
	staleCtx := context.WithValue(context.Background(), preparedEpochKey{}, oldEpoch)
	if _, err := s.prepareCENCUsing(staleCtx, u, p, input("stale-js-result"), client); err == nil {
		t.Fatal("authorization changed between JS stream resolution and callback")
	}
	ctx, cancel := context.WithCancel(context.Background())
	// Use a separate slow response so cancellation must interrupt actual TLS body IO.
	slowReady := make(chan struct{})
	slow := cencTLSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		close(slowReady)
		<-r.Context().Done()
	}))
	go func() { _, err := s.prepareCENCUsing(ctx, u, p, input("cancel-body"), slow); done <- err }()
	select {
	case <-slowReady:
	case <-time.After(3 * time.Second):
		t.Fatal("slow TLS body did not begin")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled body read succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled body read did not stop")
	}
	t.Log("two live TLS preparations bound; signout-generation rejects both late results and pre-callback stale JS result; cancellation stops body IO")
}

func TestCENCPreparedCacheBindsInstanceSourceAndEviction(t *testing.T) {
	s := testServer(t, "")
	p := installCENCFixture(t, s, "alice")
	u, _ := s.user("alice")
	other, _ := s.user("bob")
	cipher := encryptedFixture(t)
	client := cencTLSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(cipher) }))
	prepare := func(id string) *music.Stream {
		t.Helper()
		out, err := s.prepareCENCUsing(context.Background(), u, p, &music.Stream{URL: "https://audio.example.test/" + id, Type: "m4a", Encryption: &music.AudioEncryption{Scheme: "cenc", Key: "00112233445566778899aabbccddeeff"}}, client)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	first := prepare("first")
	g := mediaGrant{source: p.Info().ID, address: first.URL, kind: "audio"}
	if _, ok := s.preparedBytes(other, g); ok {
		t.Fatal("cross-user cache reuse")
	}
	wrongSource := g
	wrongSource.source = "local"
	if _, ok := s.preparedBytes(u, wrongSource); ok {
		t.Fatal("cross-source cache reuse")
	}
	u.mu.Lock()
	delete(u.plugins, p.Info().ID)
	u.mu.Unlock()
	if _, ok := s.preparedBytes(u, g); ok {
		t.Fatal("retired plugin instance retained access")
	}
	u.mu.Lock()
	u.plugins[p.Info().ID] = p
	u.mu.Unlock()
	for i := range preparedAudioCapacity {
		prepare(strconv.Itoa(i))
	}
	if len(s.prepared) != preparedAudioCapacity {
		t.Fatal("memory cache exceeded capacity")
	}
	if _, ok := s.preparedBytes(u, g); ok {
		t.Fatal("oldest entry was not evicted")
	}
	latest := prepare("latest")
	address, _ := url.Parse(latest.URL)
	s.preparedMu.Lock()
	entry := s.prepared[address.Host]
	entry.expires = time.Now().Add(-time.Second)
	s.prepared[address.Host] = entry
	s.preparedMu.Unlock()
	if _, ok := s.preparedBytes(u, mediaGrant{source: p.Info().ID, address: latest.URL}); ok {
		t.Fatal("expired preparation accessible")
	}
	// Exercise the actual enabled/remove handlers, not just the invalidator helper.
	prepare("before-disable")
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": p.Info().ID, "enabled": false}))
	if len(s.prepared) != 0 {
		t.Fatal("disable kept prepared media")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": p.Info().ID, "enabled": true}))
	prepare("before-remove")
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "remove", "id": p.Info().ID}))
	if len(s.prepared) != 0 {
		t.Fatal("remove kept prepared media")
	}
	t.Log("cache user/source/instance/expiry/LRU bounds and actual disable/remove invalidation passed")
}

// Opt-in local Codex browser probe: actual app shell/JS -> TLS encrypted fixture
// -> preparation -> authenticated media -> browser AAC decoder. No account DATA.
func TestCENCActualBrowserProbe(t *testing.T) {
	directory := os.Getenv("SHANHAI_CENC_BROWSER_PROBE")
	if directory == "" {
		t.Skip("explicit owned probe directory required")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	s := testServer(t, "")
	p := installCENCFixture(t, s, "cenc-browser-owned")
	u, _ := s.user("cenc-browser-owned")
	cipher := encryptedFixture(t)
	var fetched atomic.Int32
	client := cencTLSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fetched.Add(1); _, _ = w.Write(cipher) }))
	p.OnCENCAudio(func(ctx context.Context, input *music.Stream) (*music.Stream, error) {
		return s.prepareCENCUsing(ctx, u, p, input, client)
	})
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-NAS-App-Token", testToken)
		r.Header.Set("X-NAS-User", "cenc-browser-owned")
		s.ServeHTTP(w, r)
	}))
	defer local.Close()
	record := map[string]any{"url": local.URL + "/apps/shanhai/", "pid": os.Getpid(), "syntheticOnly": true, "encryptedBytes": len(cipher), "tlsVerified": true, "stopFile": filepath.Join(directory, "stop")}
	encoded, _ := json.MarshalIndent(record, "", "  ")
	if err := os.WriteFile(filepath.Join(directory, "server.json"), encoded, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("CENC_BROWSER_READY", local.URL)
	timer := time.NewTimer(10 * time.Minute)
	defer timer.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if _, err := os.Stat(filepath.Join(directory, "stop")); err == nil {
				if fetched.Load() < 1 {
					t.Fatal("browser did not request encrypted fixture")
				}
				t.Logf("ACTUAL_CENC_TLS_FETCHES=%d", fetched.Load())
				return
			}
		case <-timer.C:
			t.Fatal("owned browser probe timed out")
		}
	}
}
