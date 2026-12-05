package lyrics

import (
	"mygo-music/internal/music"
	"strings"
	"testing"
)

func TestWebVTTUsesRealNormalizedTimingEscapesAndClips(t *testing.T) {
	text := WebVTT(&music.Lyrics{LRC: "[00:00.50]<script>not HTML</script>\n[00:02.00]last", Translation: "[00:00.50]译文"}, 3500)
	for _, want := range []string{"WEBVTT\n\n", "00:00:00.500 --> 00:00:02.000", "&lt;script&gt;not HTML&lt;/script&gt;\n译文", "00:00:02.000 --> 00:00:03.500"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q: %s", want, text)
		}
	}
	if got := WebVTT(nil, 0); got != "WEBVTT\n\n" {
		t.Fatal(got)
	}
}
