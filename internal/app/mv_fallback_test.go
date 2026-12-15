package app

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"mygo-music/internal/music"
)

func TestMVBackupSelectedBeforeBytesAndPinnedAcrossRanges(t *testing.T) {
	var primaryCalls, backupCalls atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryCalls.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer primary.Close()
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		backupCalls.Add(1)
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Token") != "" {
			t.Error("private headers sent to a different origin")
		}
		if r.Header.Get("Referer") != "https://source.example/" {
			t.Error("public referer lost")
		}
		http.ServeContent(w, r, "video.mp4", time.Time{}, bytes.NewReader([]byte("0123456789")))
	}))
	defer backup.Close()
	proxy, err := newMVProxy(&music.VideoStream{URL: primary.URL, BackupURLs: []string{backup.URL}, Headers: map[string]string{
		"Cookie": "private", "Authorization": "private", "X-Token": "private", "Referer": "https://source.example/",
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	for _, span := range []string{"bytes=0-3", "bytes=4-7"} {
		request, _ := http.NewRequest(http.MethodGet, proxy.url, nil)
		request.Header.Set("Range", span)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || response.StatusCode != http.StatusPartialContent || len(body) != 4 {
			t.Fatalf("range failed: %d %q %v", response.StatusCode, body, err)
		}
	}
	if primaryCalls.Load() != 1 || backupCalls.Load() != 2 {
		t.Fatalf("selection not pinned: %d/%d", primaryCalls.Load(), backupCalls.Load())
	}
}

func TestMVNormalizesMatchingPartialOKResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "bytes 4-7/10")
		w.Header().Set("Content-Length", "4")
		io.WriteString(w, "4567")
	}))
	defer server.Close()
	proxy, err := newMVProxy(&music.VideoStream{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	request, _ := http.NewRequest(http.MethodGet, proxy.url, nil)
	request.Header.Set("Range", "bytes=4-7")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 206 {
		t.Fatalf("status=%d", response.StatusCode)
	}
}

func TestMVRangeRedirectKeepsPlaybackHeaders(t *testing.T) {
	body := []byte("0123456789")
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Token") != "" {
			t.Error("private headers followed the CDN redirect")
		}
		if r.Header.Get("Referer") != "https://source.example/" || r.Header.Get("User-Agent") != "Video fixture" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		http.ServeContent(w, r, "video.mp4", time.Time{}, bytes.NewReader(body))
	}))
	defer cdn.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=0-1" {
			http.ServeContent(w, r, "video.mp4", time.Time{}, bytes.NewReader(body))
			return
		}
		http.Redirect(w, r, cdn.URL+"/video.mp4", http.StatusFound)
	}))
	defer origin.Close()
	proxy, err := newMVProxy(&music.VideoStream{URL: origin.URL + "?signed=fixture", Headers: map[string]string{
		"Cookie": "private", "Authorization": "private", "X-Token": "private",
		"Referer": "https://source.example/", "User-Agent": "Video fixture",
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	for _, n := range []int{2, len(body)} {
		request, _ := http.NewRequest(http.MethodGet, proxy.url, nil)
		request.Header.Set("Range", "bytes=0-"+strconv.Itoa(n-1))
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || response.StatusCode != http.StatusPartialContent || !bytes.Equal(got, body[:n]) {
			t.Fatalf("range failed: %d %q %v", response.StatusCode, got, err)
		}
	}
}

func TestMVDoesNotMixBackupAfterPlaybackStarts(t *testing.T) {
	var fail atomic.Bool
	var backups atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		http.ServeContent(w, r, "video.mp4", time.Time{}, bytes.NewReader([]byte("original")))
	}))
	defer primary.Close()
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { backups.Add(1); io.WriteString(w, "different") }))
	defer backup.Close()
	proxy, err := newMVProxy(&music.VideoStream{URL: primary.URL, BackupURLs: []string{backup.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	response, err := http.Get(proxy.url)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	fail.Store(true)
	response, err = http.Get(proxy.url)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 503 || backups.Load() != 0 || !proxy.refreshable.Load() {
		t.Fatal("changed rendition after exposing media bytes")
	}
}
