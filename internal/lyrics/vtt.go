package lyrics

import (
	"fmt"
	"html"
	"mygo-music/internal/music"
	"strings"
	"time"
)

// WebVTT uses the existing source-independent normalization and millisecond
// timeline. Lyrics never become HTML or arbitrary cue headers in the browser.
func WebVTT(raw *music.Lyrics, duration int64) string {
	lines := FromSource(raw)
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	stamp := func(ms int64) string {
		ms = max(0, ms)
		return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
	}
	clean := func(s string) string {
		s = strings.ReplaceAll(s, "\r", "")
		for strings.Contains(s, "\n\n") {
			s = strings.ReplaceAll(s, "\n\n", "\n")
		}
		return html.EscapeString(strings.TrimSpace(s))
	}
	for i, line := range lines {
		start := max(0, int64(line.At/time.Millisecond))
		end := int64(line.End / time.Millisecond)
		if end <= start {
			if i+1 < len(lines) {
				end = int64(lines[i+1].At / time.Millisecond)
			} else if duration > start {
				end = duration
			} else {
				end = start + 5000
			}
		}
		if duration > 0 {
			end = min(end, duration)
		}
		if end <= start {
			continue
		}
		text := line.Text
		if line.Translation != "" {
			text += "\n" + line.Translation
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, stamp(start), stamp(end), clean(text))
	}
	return b.String()
}
