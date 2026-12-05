package nas

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdaptiveRepeatedManifestReusesCapabilitiesAndVLCTargetDuration(t *testing.T) {
	s := testServer(t, "")
	installFixture(t, s, "1.0.0")
	u, _ := s.user("alice")
	root := filepath.Join(u.dir, "plugins", "nas-contract-fixture")
	os.WriteFile(filepath.Join(root, "audio.ts"), []byte("owned segment"), 0600)
	base, _ := url.Parse("file://" + filepath.Join(root, "master.m3u8"))
	parent := mediaGrant{address: base.String(), source: "nas-contract-fixture", kind: "audio"}
	first := ""
	for i := 0; i < 2100; i++ {
		body, e := s.playlist(u, parent, base, "#EXTM3U\n#EXTINF:2,\naudio.ts\n")
		if e != nil {
			t.Fatal(e)
		}
		if i == 0 {
			first = body
		} else if body != first {
			t.Fatal("refresh rotated immutable segment capability")
		}
	}
	u.grantsMu.Lock()
	count := len(u.grants)
	u.grantsMu.Unlock()
	if count != 1 {
		t.Fatal("live playlist exhausted grants", count)
	}
	parent.transcode = "owned-job"
	done := make(chan struct{})
	close(done)
	u.transcodes[parent.transcode] = &transcodeJob{root: root, done: done, cancel: func() {}}
	body, e := s.playlist(u, parent, base, "#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXTINF:11.93,\naudio.ts\n")
	if e != nil || !strings.Contains(body, "#EXT-X-TARGETDURATION:12") {
		t.Fatal("invalid libVLC playlist not normalized", e, fmt.Sprint(body))
	}
}
