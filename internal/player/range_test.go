package player

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mygo-music/internal/music"
)

func TestAudioBackupStaysOnSelectedAddress(t *testing.T) {
	media := bytes.Repeat([]byte{0x5a}, 2*mediaBlock)
	copy(media[4:], "ftyp")
	var primary, denied, selected, unused atomic.Int32
	main := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primary.Add(1)
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("primary did not receive authorization")
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer main.Close()
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Private") != "" {
			t.Error("private headers reached a different origin")
		}
		if r.Header.Get("Referer") != "https://source.example/" {
			t.Error("backup did not receive the referer")
		}
		switch r.URL.Path {
		case "/denied":
			denied.Add(1)
			w.WriteHeader(http.StatusForbidden)
		case "/selected":
			selected.Add(1)
			if r.Header.Get("If-Range") != "" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Header().Set("ETag", `"selected"`)
			http.ServeContent(w, r, "fixture.mp4", time.Time{}, bytes.NewReader(media))
		default:
			unused.Add(1)
			w.Write(media)
		}
	}))
	defer cdn.Close()
	dl := (*Cache)(nil).download("platform", "id", "high", &music.Stream{
		Type: "m4a", URL: main.URL, BackupURLs: []string{main.URL, cdn.URL + "/denied", cdn.URL + "/selected", cdn.URL + "/unused"},
		Headers: map[string]string{"Authorization": "Bearer test", "Cookie": "secret=test", "X-Private": "test", "Referer": "https://source.example/"},
	})
	defer dl.Close()
	if dl.waitFor(12) < 12 || !bytes.Equal(dl.peek(0, 12), media[:12]) {
		t.Fatal("backup's opening bytes were not available")
	}
	if n, err := (&downloadFile{dl: dl}).ReadAt(make([]byte, 8), mediaBlock); n != 0 || !errors.Is(err, mediaHTTPError(403)) {
		t.Fatalf("late failure spliced %d bytes: %v", n, err)
	}
	if primary.Load() == 0 || denied.Load() == 0 || selected.Load() != 2 || unused.Load() != 0 {
		t.Fatalf("requests: primary=%d denied=%d selected=%d unused=%d", primary.Load(), denied.Load(), selected.Load(), unused.Load())
	}
}

func TestAudioBackupSkipsErrorPageAndEmptyBody(t *testing.T) {
	const media = "audio fixture bytes"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, "<html>expired</html>")
		case "/short":
			io.WriteString(w, "short")
		case "/audio":
			io.WriteString(w, media)
		}
	}))
	defer server.Close()
	dl := (*Cache)(nil).download("platform", "id", "high", &music.Stream{
		URL: server.URL + "/html", BackupURLs: []string{server.URL + "/short", server.URL + "/audio"},
	})
	defer dl.Close()
	body, err := io.ReadAll(&downloadReader{d: dl})
	if err != nil || string(body) != media {
		t.Fatalf("got %q: %v", body, err)
	}
}

func TestIndexedMediaReadsTailInsteadOfDownloadingPrefix(t *testing.T) {
	media := bytes.Repeat([]byte{0x5a}, 5*mediaBlock)
	copy(media[4:], "ftyp")
	media[4*mediaBlock+5] = 0x72
	var mu sync.Mutex
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Header.Get("Range"))
		mu.Unlock()
		if r.Header.Get("Range") != "bytes=0-262143" && r.Header.Get("If-Range") != `"media-one"` {
			t.Error("missing If-Range validator")
		}
		w.Header().Set("ETag", `"media-one"`)
		http.ServeContent(w, r, "fixture.mp4", time.Time{}, bytes.NewReader(media))
	}))
	defer server.Close()
	dl := (*Cache)(nil).download("platform", "id", "high", &music.Stream{Type: "m4a", URL: server.URL})
	defer dl.Close()
	dl.waitFor(12)
	file := &downloadFile{dl: dl}
	dst := make([]byte, 1)
	for range 2 {
		if n, err := file.ReadAt(dst, 4*mediaBlock+5); n != 1 || err != nil || dst[0] != 0x72 {
			t.Fatalf("tail: %x, %v", dst, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 2 || requests[0] != "bytes=0-262143" || requests[1] != "bytes=1048576-1310719" {
		t.Fatalf("downloaded unneeded bytes: %v", requests)
	}
}

func TestIndexedMediaDoesNotSpliceAChangedRepresentation(t *testing.T) {
	media := make([]byte, 2*mediaBlock)
	copy(media[4:], "ftyp")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tag := `"first"`
		if r.Header.Get("If-Range") != "" {
			tag = `"other"`
		}
		w.Header().Set("ETag", tag)
		http.ServeContent(w, r, "fixture.mp4", time.Time{}, bytes.NewReader(media))
	}))
	defer server.Close()
	dl := (*Cache)(nil).download("platform", "id", "high", &music.Stream{Type: "m4a", URL: server.URL})
	defer dl.Close()
	dl.waitFor(12)
	if n, err := (&downloadFile{dl: dl}).ReadAt(make([]byte, 128), mediaBlock); n != 0 || !errors.Is(err, errMediaChanged) {
		t.Fatalf("spliced %d bytes: %v", n, err)
	}
}
