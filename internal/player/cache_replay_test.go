package player

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"

	"mygo-music/internal/music"
)

func TestDisabledCacheReplaysCompleteAudioBeforeMissingSource(t *testing.T) {
	data, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	cache := NewCache(t.TempDir(), int64(len(data))*8)
	info := &music.Stream{Type: "mp3", Quality: "standard"}
	part := cache.part(info)
	if part == nil {
		t.Fatal("no cache staging file")
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	part.Close()
	path, kept := cache.keep("source", "track", "standard", info, part.Name(), int64(len(data)))
	if !kept {
		t.Fatal("audio not cached")
	}
	cache.SetLimit(0)
	if !cache.Index().Has("source", "track") {
		t.Fatal("turning caching off removed the replay")
	}
	if cache.part(info) != nil {
		t.Fatal("disabled cache accepted new audio")
	}
	player := &Player{Cache: cache}
	_, stream, err := player.open(nil, music.Track{Source: "source", ID: "track"}, "lossless", nil)
	if err != nil {
		t.Fatal(err)
	}
	stream.Close()
	if err := os.Truncate(path, int64(len(data)/2)); err != nil {
		t.Fatal(err)
	}
	if cache.Index().Has("source", "track") {
		t.Fatal("truncated audio marked cached")
	}
	if _, _, ok := cache.lookup("source", "track", "high"); ok {
		t.Fatal("truncated audio replayed")
	}
}

func TestManualCacheWorksWhenAutomaticCachingIsOff(t *testing.T) {
	data, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write(data)
	}))
	defer server.Close()
	asked := 0
	src := streamer{st: music.Stream{URL: server.URL, Type: "mp3"}, asked: &asked}
	p := &Player{Cache: NewCache(t.TempDir(), 0)}
	tr := music.Track{Source: "fixture", ID: "manual"}
	for range 2 {
		if err := p.CacheSong(t.Context(), src, tr, "high"); err != nil {
			t.Fatal(err)
		}
	}
	if requests.Load() != 1 || asked != 1 || !p.Cache.Index().Has(tr.Source, tr.ID) {
		t.Fatal("manual download failed or downloaded cached audio again")
	}
	if p.Cache.enabled {
		t.Fatal("manual download enabled automatic caching")
	}
}

func TestManualCacheRejectsCancelledTruncatedAndClearedDownloads(t *testing.T) {
	for _, mode := range []string{"cancelled", "truncated", "cleared"} {
		t.Run(mode, func(t *testing.T) {
			p := &Player{Cache: NewCache(t.TempDir(), 0)}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "audio/mpeg")
				switch mode {
				case "truncated":
					w.Header().Set("Content-Length", strconv.Itoa(500))
				case "cleared":
					p.Cache.Clear()
				case "cancelled":
					cancel()
				}
				w.Write([]byte("incomplete audio"))
			}))
			defer server.Close()
			asked := 0
			src := streamer{st: music.Stream{URL: server.URL, Type: "mp3"}, asked: &asked}
			if err := p.CacheSong(ctx, src, music.Track{Source: "fixture", ID: "bad"}, "high"); err == nil {
				t.Fatal("incomplete or obsolete download accepted")
			}
			if len(p.Cache.Index()) != 0 {
				t.Fatal("invalid download marked cached")
			}
		})
	}
}

func TestCacheDirectorySwitchPreservesOldAudioAndClearLeavesUnrelatedFiles(t *testing.T) {
	old, next := t.TempDir(), t.TempDir()
	p := &Player{Cache: NewCache(old, 0)}
	asked := 0
	input, err := os.CreateTemp(t.TempDir(), "*.mp3")
	if err != nil {
		t.Fatal(err)
	}
	input.Write([]byte("audio"))
	input.Close()
	src := streamer{st: music.Stream{URL: "file://" + input.Name(), Type: "mp3"}, asked: &asked}
	// Use a file URL from the same common media contract as local playback.
	first := music.Track{Source: "fixture", ID: "first"}
	if err := p.CacheSong(t.Context(), src, first, "high"); err != nil {
		t.Fatal(err)
	}
	if err := p.Cache.SetDirectories(next, []string{old}); err != nil {
		t.Fatal(err)
	}
	second := music.Track{Source: "fixture", ID: "second"}
	if err := p.CacheSong(t.Context(), src, second, "high"); err != nil {
		t.Fatal(err)
	}
	if !p.Cache.Index().Has(first.Source, first.ID) || !p.Cache.Index().Has(second.Source, second.ID) {
		t.Fatal("switch hid existing cache")
	}
	other := next + "/personal.mp3"
	os.WriteFile(other, []byte("keep"), 0600)
	p.Cache.Clear()
	if _, err := os.Stat(other); err != nil {
		t.Fatal("clear removed unrelated media")
	}
	if len(p.Cache.Index()) != 0 {
		t.Fatal("clear did not include prior cache directory")
	}
}
