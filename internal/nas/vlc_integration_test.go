//go:build darwin

package nas

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Explicit native tests run the real pinned decoder in a child and read actual
// output codecs; this cannot silently fall back to ffmpeg or a fake helper.
func TestNativeVLCAuthoredMediaToBrowserCompatibleHLS(t *testing.T) {
	binary := os.Getenv("SHANHAI_TEST_NAS_BINARY")
	library := os.Getenv("SHANHAI_TEST_VLC_LIBRARY")
	media := os.Getenv("SHANHAI_TEST_VLC_MEDIA")
	if binary == "" || library == "" || media == "" {
		t.Skip("explicit real app/libVLC/authored media required")
	}
	for _, p := range []string{binary, library, media} {
		if !filepath.IsAbs(p) {
			t.Fatal("absolute fixture/runtime path required")
		}
	}
	data, e := os.ReadFile(media)
	if e != nil {
		t.Fatal(e)
	}
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "authored.ogv", time.Time{}, bytes.NewReader(data))
	}))
	defer source.Close()
	root := t.TempDir()
	request, _ := json.Marshal(map[string]any{"Library": library, "Input": source.URL + "/authored.ogv", "Output": root})
	cmd := exec.Command(binary, "--vlc-worker")
	cmd.Stdin = bytes.NewReader(request)
	output, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatal("real VLC failed", e, string(output))
	}
	manifest, e := os.ReadFile(filepath.Join(root, "index.m3u8"))
	if e != nil || !strings.Contains(string(manifest), "#EXTM3U") {
		t.Fatal("no real HLS output", e)
	}
	segments, e := filepath.Glob(filepath.Join(root, "*.ts"))
	if e != nil || len(segments) == 0 {
		t.Fatal("no encoded media segments")
	}
	probe, e := exec.Command("/opt/homebrew/bin/ffprobe", "-v", "error", "-show_entries", "stream=codec_name,codec_type,width,height", "-of", "json", segments[0]).Output()
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(probe, []byte(`"codec_name": "h264"`)) || !bytes.Contains(probe, []byte(`"codec_name": "aac"`)) {
		t.Fatal("VLC output was not H264/AAC", string(probe))
	}
	fmt.Printf("NATIVE_VLC_REAL_HLS_SEGMENTS=%d H264=true AAC=true\n", len(segments))
}
