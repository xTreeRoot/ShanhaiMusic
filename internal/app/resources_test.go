package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
)

type resourceTestSource struct {
	*fakeSource
	actions chan string
	state   string
}

func (s *resourceTestSource) ResourceAction(id, action string) (*music.ResourceState, error) {
	s.actions <- action
	switch action {
	case "start":
		s.state = "downloading"
	case "pause":
		s.state = "paused"
	case "resume":
		s.state = "downloading"
	}
	return &music.ResourceState{ID: id, State: s.state, Size: 131072, Downloaded: 65536, Progress: .5, Files: []music.ResourceFile{{Index: 0, Name: "fixture.bin", Size: 131072, Downloaded: 65536}}}, nil
}

func TestResourceDownloadActions(t *testing.T) {
	a := newTestApp()
	source := &resourceTestSource{fakeSource: fake(a), actions: make(chan string, 8), state: "ready"}
	a.library.src = source
	a.library.caps = probeCaps(source)
	ch := posts(a)
	track := music.Track{ID: "sample", Source: "fake", Name: "测试资源", ResourceURL: "magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	a.openResource(track)
	if got := wait(t, source.actions, "inspection"); got != "inspect" {
		t.Fatal(got)
	}
	until(t, ch, func() bool { return !a.library.resources[track.ID].busy })
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, step := range []struct{ label, action string }{{"Download locally", "start"}, {"Pause download", "pause"}, {"Resume download", "resume"}} {
		if err := tt.Click(step.label); err != nil {
			t.Fatal(err)
		}
		if got := wait(t, source.actions, step.action); got != step.action {
			t.Fatal(got)
		}
		until(t, ch, func() bool { return !a.library.resources[track.ID].busy })
		tt.Frame()
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "resource-download.png", tt.Image())
	}
	a.route = route{page: pageHome, src: "fake"}
}
