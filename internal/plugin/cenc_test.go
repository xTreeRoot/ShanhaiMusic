package plugin

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"mygo-music/internal/cenc"
)

func TestCENCStreamPreparesNativeAudioAndChecksPermissionOnCacheHit(t *testing.T) {
	input, err := os.ReadFile("../cenc/testdata/cenc-aac.m4a")
	if err != nil {
		t.Fatal(err)
	}
	const key = "00112233445566778899aabbccddeeff"
	decodedKey, _ := hex.DecodeString(key)
	clear, err := cenc.Decode(input, decodedKey)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("X-Fixture") != "retained" || r.Header.Get("Range") != "" || r.Header.Get("Accept-Encoding") != "identity" {
			t.Error("audio request did not preserve headers or request the complete container")
		}
		w.Write(input)
	}))
	defer remote.Close()
	previous := http.DefaultClient
	http.DefaultClient = remote.Client()
	defer func() { http.DefaultClient = previous }()
	p := load(t, `{"id":"cenc-fixture","permissions":{"network":["127.0.0.1"]}}`, fmt.Sprintf(`
export function stream() {
 if (host.capabilities.cencAudio !== true) throw Error('missing CENC capability');
 return {url:%q,type:'m4a',quality:'high',headers:{'X-Fixture':'retained','Range':'bytes=0-100'},encryption:{scheme:'cenc',key:%q}};
}`, remote.URL, key))
	for range 2 {
		stream, err := p.Stream("fixture", "high")
		if err != nil {
			t.Fatal(err)
		}
		address, _ := url.Parse(stream.URL)
		prepared, err := os.ReadFile(address.Path)
		if err != nil || !bytes.Equal(prepared, clear) || address.Scheme != "file" || len(stream.Headers) > 0 || stream.Size != int64(len(clear)) {
			t.Fatalf("native resource was not prepared: %v", err)
		}
		encoded, _ := json.Marshal(stream)
		if strings.Contains(string(encoded), key) || strings.Contains(string(encoded), "encryption") {
			t.Fatal("content key escaped into persistent stream metadata")
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("prepared audio fetched %d times", calls.Load())
	}
	p.manifest.Permissions.Network = nil
	if _, err := p.Stream("fixture", "high"); err == nil {
		t.Fatal("cache hit bypassed revoked permission")
	}
	if calls.Load() != 1 {
		t.Fatal("denied resource made another request")
	}
}

func TestCENCStreamRejectsInvalidAndExternalRedirects(t *testing.T) {
	input, err := os.ReadFile("../cenc/testdata/cenc-aac.m4a")
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "https://outside.invalid/private?token=fixture-secret", http.StatusFound)
		case "/large":
			w.Header().Set("Content-Length", fmt.Sprint(cencAudioLimit+1))
		default:
			w.Write(input[:20])
		}
	}))
	defer remote.Close()
	previous := http.DefaultClient
	http.DefaultClient = remote.Client()
	defer func() { http.DefaultClient = previous }()
	p := load(t, `{"id":"cenc-fixture","permissions":{"network":["127.0.0.1"]}}`, fmt.Sprintf(`
export function stream({id}) {
 const value={url:%q+'/'+id,type:'m4a',encryption:{scheme:'cenc',key:'00112233445566778899aabbccddeeff'}};
 if(id==='scheme')value.encryption.scheme='other';
 if(id==='key')value.encryption.key='invalid';
 if(id==='type')value.type='mp3';
 if(id==='credentials')value.url='https://user:fixture-secret@127.0.0.1/audio';
 if(id==='insecure')value.url=value.url.replace('https:','http:');
 return value;
}`, remote.URL))
	for _, id := range []string{"scheme", "key", "type", "credentials", "insecure", "redirect", "large", "truncated"} {
		if _, err := p.Stream(id, ""); err == nil || strings.Contains(err.Error(), "fixture-secret") {
			t.Fatalf("%s did not fail safely: %v", id, err)
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("invalid input or forbidden redirect made a request: %d", calls.Load())
	}
	if matches, _ := filepath.Glob(filepath.Join(p.data, "cache/cenc-audio/*")); len(matches) > 0 {
		t.Fatal("failed preparation left temporary data")
	}
}
