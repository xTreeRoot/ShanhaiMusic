package nas

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestMediaBackupsRangeHeadAndConditionalRequests(t *testing.T) {
	owned := wavBytes()
	s, source := backupFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "primary.example.test" {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "origin failure")
			return
		}
		w.Header().Set("ETag", `"owned-v1"`)
		http.ServeContent(w, r, "owned.wav", time.Time{}, bytes.NewReader(owned))
	}, `['http://backup.example.test/owned.wav']`)
	out := unpack[map[string]string](t, request(t, s, "alice", "POST", "api/play", map[string]any{"source": source, "id": "owned"}))
	u, _ := s.user("alice")
	id := strings.TrimPrefix(out["url"], "./media/")
	for _, tt := range []struct {
		method, rangeValue, etag string
		status                   int
		body                     []byte
	}{
		{"GET", "bytes=4096-8191", "", 206, owned[4096:8192]},
		{"HEAD", "bytes=4096-8191", "", 206, nil},
		{"GET", "bytes=999999-", "", 416, nil},
		{"GET", "", `"owned-v1"`, 304, nil},
	} {
		r := httptest.NewRequest(tt.method, "http://nas.test/media/"+id, nil)
		r.Header.Set("Range", tt.rangeValue)
		r.Header.Set("If-None-Match", tt.etag)
		w := httptest.NewRecorder()
		s.media(w, r, u, id)
		if w.Code != tt.status {
			t.Fatalf("%s Range=%s: %d", tt.method, tt.rangeValue, w.Code)
		}
		if tt.body != nil && !bytes.Equal(w.Body.Bytes(), tt.body) {
			t.Fatal("Range bytes changed")
		}
		if tt.method == "HEAD" && (w.Body.Len() != 0 || w.Header().Get("Content-Length") != "4096") {
			t.Fatal("HEAD did not preserve Range length")
		}
		if tt.status == 206 && w.Header().Get("Content-Range") != "bytes 4096-8191/16044" {
			t.Fatal("Range metadata changed")
		}
	}
}

func TestMediaBackupsNeverDialForbiddenOrExposeSecrets(t *testing.T) {
	var hits []string
	s, source := backupFixture(t, func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Host)
		w.WriteHeader(503)
	}, `['http://undeclared.example/secret?token=not-for-logs','http://127.0.0.1/private','http://192.168.1.12/private','file:///etc/passwd','http://user:secret@backup.example.test/media','http://backup.example.test/owned.wav']`)
	out := unpack[map[string]string](t, request(t, s, "alice", "POST", "api/play", map[string]any{"source": source, "id": "owned"}))
	w := request(t, s, "alice", "GET", strings.TrimPrefix(out["url"], "./"), nil)
	if w.Code != 502 || strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "example") {
		t.Fatal("unsafe fallback or error leak")
	}
	if strings.Join(hits, ",") != "primary.example.test,backup.example.test" {
		t.Fatal("unauthorized target dialed", hits)
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": source, "enabled": false}))
	if w := request(t, s, "alice", "GET", strings.TrimPrefix(out["url"], "./"), nil); w.Code != 403 {
		t.Fatal("disabled plugin still streamed")
	}
}

func TestMediaBackupsTransportFailureCancellationAndRedirect(t *testing.T) {
	var mode string
	var backupHits int
	s, source := backupFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "primary.example.test" {
			switch mode {
			case "transport":
				conn, _, _ := w.(http.Hijacker).Hijack()
				conn.Close()
				return
			case "redirect":
				http.Redirect(w, r, "http://undeclared.example/never", 302)
				return
			}
		}
		backupHits++
		fmt.Fprint(w, "owned")
	}, `['http://backup.example.test/owned.wav']`)
	u, _ := s.user("alice")
	for _, value := range []string{"transport", "redirect"} {
		mode = value
		out := unpack[map[string]string](t, request(t, s, "alice", "POST", "api/play", map[string]any{"source": source, "id": "owned"}))
		w := request(t, s, "alice", "GET", strings.TrimPrefix(out["url"], "./"), nil)
		if w.Code != 200 || w.Body.String() != "owned" {
			t.Fatal("transport/redirect fallback failed", value, w.Code)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, _, err := s.openRemoteMedia(ctx, httptest.NewRequest("GET", "http://nas.test", nil), u, mediaGrant{address: "http://primary.example.test/owned", backupURLs: []string{"http://backup.example.test/owned"}, source: source})
	if err == nil || backupHits != 2 {
		t.Fatal("canceled request dialed fallback")
	}
}

func TestMediaBackupsBoundedAndManifestChildrenDontInherit(t *testing.T) {
	s, source := backupFixture(t, func(w http.ResponseWriter, r *http.Request) {}, `[]`)
	values := []string{"http://primary.example.test/owned", "http://backup.example.test/one", "http://backup.example.test/one", "file:///private", "http://u:secret@backup.example.test/private", "http://backup.example.test/fragment#x"}
	for i := 0; i < 20; i++ {
		values = append(values, fmt.Sprintf("http://backup.example.test/%d", i))
	}
	if got := mediaBackups(values[0], values); len(got) != 4 || got[0] != values[1] {
		t.Fatal("backup bounds/duplicates failed", got)
	}
	u, _ := s.user("alice")
	parent := mediaGrant{address: "http://primary.example.test/master.m3u8", source: source, kind: "video", backupURLs: []string{"http://backup.example.test/master.m3u8"}}
	base, _ := url.Parse("http://backup.example.test/live/master.m3u8")
	body, err := s.playlist(u, parent, base, "#EXTM3U\n#EXTINF:2,\nsegment.ts\n")
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(strings.Split(body, "\n")[2])
	u.grantsMu.Lock()
	child := u.grants[id]
	u.grantsMu.Unlock()
	if child.address != "http://backup.example.test/live/segment.ts" || len(child.backupURLs) != 0 {
		t.Fatal("segment inherited manifest fallback")
	}
	if _, err := s.dashAddress(u, parent, base, "segment.m4s"); err != nil {
		t.Fatal(err)
	}
	u.grantsMu.Lock()
	defer u.grantsMu.Unlock()
	for _, g := range u.grants {
		if len(g.backupURLs) != 0 {
			t.Fatal("DASH child inherited manifest fallback")
		}
	}
}

func TestMediaBackupsNeverSpliceCommittedBody(t *testing.T) {
	var fallback bool
	s, source := backupFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "primary.example.test" {
			w.Header().Set("Content-Length", "100")
			fmt.Fprint(w, "prefix")
			return
		}
		fallback = true
		fmt.Fprint(w, "alternate")
	}, `['http://backup.example.test/owned.wav']`)
	u, _ := s.user("alice")
	g := mediaGrant{address: "http://primary.example.test/owned", backupURLs: []string{"http://backup.example.test/owned"}, source: source}
	res, _, closeBody, err := s.openRemoteMedia(context.Background(), httptest.NewRequest("GET", "http://nas.test", nil), u, g)
	if err != nil {
		t.Fatal(err)
	}
	defer closeBody()
	b, err := io.ReadAll(res.Body)
	if string(b) != "prefix" || err == nil || fallback {
		t.Fatal("truncated stream was spliced", string(b), err, fallback)
	}
}
