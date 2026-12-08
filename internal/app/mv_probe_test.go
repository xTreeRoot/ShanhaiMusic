package app

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	video "github.com/egoist/mygo/mbvideo"
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
	"mygo-music/internal/plugin"
)

// TestMVRemoteStream is an opt-in probe for an explicitly supplied public stream.
func TestMVRemoteStream(t *testing.T) {
	path, pluginPath := os.Getenv("MB_MV_TEST_STREAM"), os.Getenv("MB_MV_TEST_PLUGIN")
	if path == "" && pluginPath == "" {
		t.Skip("set MB_MV_TEST_STREAM to a public VideoStream JSON file")
	}
	var stream music.VideoStream
	if pluginPath != "" {
		p, err := plugin.Load(pluginPath, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		value, err := p.Video(os.Getenv("MB_MV_TEST_TRACK"), "lossless")
		if err != nil {
			t.Fatal(err)
		}
		stream = *value
	} else {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &stream); err != nil {
			t.Fatal(err)
		}
	}
	proxy, err := newMVProxy(&stream)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	player, err := video.OpenURL(proxy.url)
	if err != nil {
		t.Fatal(err)
	}
	defer player.Close()
	player.SetMuted(true)
	player.Play()
	tester := ui.NewTester(func(c *ui.Context) { ui.Video(c, player).Fill() }, 640, 360)
	for deadline := time.Now().Add(20 * time.Second); !player.Ready(); {
		pumpMVRunLoop()
		tester.Frame()
		if err := player.Err(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("public video did not decode")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
