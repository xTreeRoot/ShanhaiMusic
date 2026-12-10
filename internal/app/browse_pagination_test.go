package app

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
)

func TestBrowseLinkCardsWrapWhenWindowNarrows(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	const title = "探索更多新模式"
	topics := []string{"国风", "嗓子是租的", "抖音漫游", "车载", "说唱精选", "咖啡馆必听", "华语民谣"}
	links := make([]music.Link, len(topics))
	for i, topic := range topics {
		url := fmt.Sprintf("cover:%d", i)
		giveCover(a, url, coverImage(ui.RGB(45, 70, 155), ui.RGB(160, 95+uint8(i)*20, 150)))
		links[i] = music.Link{Title: topic, Subtitle: "发现更多音乐", ImageURL: url, Page: fmt.Sprintf("topic:%d", i)}
	}
	fake(a).browse = func(page string) (*music.Browse, error) {
		if page == "explore" {
			return &music.Browse{Title: title, Sections: []music.Section{{Title: title, Links: links}}}, nil
		}
		return &music.Browse{Title: "主题详情"}, nil
	}
	a.route = route{page: pageBrowse, src: a.library.id, id: "explore"}
	a.loadBrowse(a.library, a.route.id, false)
	runPost(t, ch)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	headings := 0
	for _, text := range tt.Texts() {
		if text == title {
			headings++
		}
	}
	if headings != 1 {
		t.Fatalf("expected one page heading, got %d", headings)
	}
	card := func(topic string) ui.Rect {
		t.Helper()
		bounds, ok := tt.Find(topic)
		if !ok {
			t.Fatalf("missing card %q", topic)
		}
		return bounds
	}
	first, second, third, fourth := card(topics[0]), card(topics[1]), card(topics[2]), card(topics[3])
	if second.X <= first.X || third.X <= second.X || third.Y != first.Y || fourth.X != first.X || fourth.Y <= first.Y {
		t.Fatalf("expected three cards across before wrapping, got %v %v %v %v", first, second, third, fourth)
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "browse-cards-wide.png", tt.Image())
	}
	tt.SetSize(880, 800)
	settled(tt)
	first, second, third = card(topics[0]), card(topics[1]), card(topics[2])
	if second.X <= first.X || second.Y != first.Y || third.X != first.X || third.Y <= first.Y {
		t.Fatalf("expected two cards across after resize, got %v %v %v", first, second, third)
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "browse-cards-narrow.png", tt.Image())
	}
	if err := tt.Click(topics[2]); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	settled(tt)
	if a.route.id != links[2].Page || !tt.HasText("主题详情") {
		t.Fatalf("card opened the wrong page: %v", a.route)
	}
}

func TestFollowingRowsLoadAtBottomRetryAndOpenCreator(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	calls := make(chan string, 8)
	attempts := 0
	fake(a).browse = func(page string) (*music.Browse, error) {
		calls <- page
		if page == "people:2" {
			attempts++
			if attempts == 1 {
				return nil, errors.New("temporary failure")
			}
		}
		start, count, next := 1, 24, "people:2"
		if page == "people:2" {
			start, count, next = 25, 2, "people:2"
		}
		links := make([]music.Link, count)
		for i := range links {
			n := start + i
			links[i] = music.Link{Title: fmt.Sprintf("Creator %d", n), Subtitle: strings.Repeat("Complete introduction ", 12), Page: fmt.Sprintf("creator:%d", n), ImageURL: fmt.Sprintf("https://example.test/%d.png", n)}
		}
		return &music.Browse{Title: "Following", Sections: []music.Section{{Links: links, MorePage: next}}}, nil
	}
	a.loadBrowse(a.library, "people", false)
	runPost(t, ch)
	if wait(t, calls, "first page") != "people" {
		t.Fatal("wrong first page")
	}
	a.route = route{page: pageBrowse, src: "fake", id: "people"}
	tt := ui.NewTester(a.view, 1000, 800)
	settled(tt)
	if _, ok := tt.Find("Creator 1"); !ok {
		t.Fatal("missing creator")
	}
	select {
	case id := <-calls:
		t.Fatalf("loaded before bottom: %s", id)
	default:
	}
	tt.Scroll(700, 400, 0, 100000)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if wait(t, calls, "next page") != "people:2" {
		t.Fatal("wrong continuation")
	}
	runPost(t, ch)
	settled(tt)
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	if wait(t, calls, "retry") != "people:2" {
		t.Fatal("retry changed route")
	}
	runPost(t, ch)
	settled(tt)
	tt.Scroll(700, 400, 0, 100000)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Creator 26"); err != nil {
		t.Fatal(err)
	}
	if a.route.id != "creator:26" {
		t.Fatal(a.route)
	}
	if d := a.library.browses["people"]; d.next != "" || len(d.page.Sections) != 1 || len(d.page.Sections[0].Links) != 26 || d.page.Sections[0].Links[25].ImageURL != "https://example.test/26.png" {
		t.Fatal("lost avatar or repeated continuation")
	}
}

func TestBrowseTrackRowsContinueNumberingWithoutDuplicateHeading(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	tracks := make([]music.Track, 24)
	for index := range tracks {
		tracks[index] = music.Track{ID: fmt.Sprint(index + 1), Source: "fake", Name: fmt.Sprintf("作品 %d", index+1)}
	}
	tracks[20].Name = "《无名的人》致所有顶天立地却平凡普通"
	fake(a).browse = func(page string) (*music.Browse, error) {
		section := music.Section{Title: "视频", Tracks: tracks[:20:20], MorePage: "works:2"}
		switch page {
		case "works:2":
			section.Tracks, section.MorePage = tracks[19:], "works:3"
		case "works:3":
			section.Tracks, section.MorePage = tracks[19:], "works:4"
		}
		return &music.Browse{Title: "创作者", Sections: []music.Section{section}}, nil
	}
	a.loadBrowse(a.library, "works", false)
	runPost(t, ch)
	d := a.library.browses["works"]
	a.loadBrowseNext(a.library, d)
	runPost(t, ch)
	if d.next != "works:3" || len(d.page.Sections) != 1 || len(d.page.Sections[0].Tracks) != 24 {
		t.Fatalf("continuation did not extend the existing section: %q, %+v", d.next, d.page.Sections)
	}
	a.loadBrowseNext(a.library, d)
	runPost(t, ch)
	if d.next != "" || len(d.page.Sections[0].Tracks) != 24 {
		t.Fatal("repeated page must not append or keep paging")
	}
	a.route = route{page: pageBrowse, src: "fake", id: "works"}
	tt := ui.NewTester(a.view, 1000, 800)
	settled(tt)
	tt.Scroll(700, 400, 0, 100000)
	tt.Advance(time.Second)
	settled(tt)
	title, hasTitle := tt.Find(tracks[20].Name)
	number, hasNumber := tt.Find("21")
	if !hasTitle || !hasNumber || number.Y < title.Y || number.Y+number.H > title.Y+title.H || tt.HasText("视频") {
		t.Fatalf("expected item 21 in the same row without a new heading, got %v", tt.Texts())
	}
}

func TestBrowseContinuationPreservesIndependentSections(t *testing.T) {
	first := music.Track{ID: "first"}
	second := music.Track{ID: "second"}
	sections, added := appendBrowseSections([]music.Section{{Title: "Videos", Tracks: []music.Track{first}}, {Title: "Artists"}},
		[]music.Section{{Title: "Highlights", Tracks: []music.Track{first}}, {Title: "Videos", Tracks: []music.Track{first, second}}})
	if !added || len(sections) != 3 || len(sections[0].Tracks) != 2 || sections[0].Tracks[1].ID != second.ID ||
		sections[1].Title != "Artists" || sections[2].Title != "Highlights" || len(sections[2].Tracks) != 1 {
		t.Fatalf("continuation collapsed independent sections: %+v", sections)
	}
}

func TestPluginPlaylistTrackStartsFullQueueWithoutHeaderPlayAll(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click("宝船"); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "2" || len(a.pl.Queue()) != 2 {
		t.Fatal("lost playlist queue")
	}
}

type paginatedTestSource struct {
	*fakeSource
	page func(string, int) (*music.Playlist, error)
}

func (src *paginatedTestSource) PlaylistPage(id string, offset int) (*music.Playlist, error) {
	return src.page(id, offset)
}

func TestPlaylistLoadsNextPageAtBottomAndKeepsScroll(t *testing.T) {
	a := newTestApp()
	lib := a.library
	ch := posts(a)
	calls := make(chan int, 8)
	tracks := make([]music.Track, 24)
	for index := range tracks {
		tracks[index] = song(fmt.Sprint(index+1), fmt.Sprintf("Favorite %d", index+1))
	}
	lib.src = &paginatedTestSource{fake(a), func(_ string, offset int) (*music.Playlist, error) {
		calls <- offset
		return &music.Playlist{ID: "folder", Tracks: []music.Track{song("25", "Favorite 25")}}, nil
	}}
	lib.playlists["folder"] = &music.Playlist{ID: "folder", Name: "Favorites", TrackCount: 25, More: true, NextOffset: 30, Tracks: tracks}
	lib.plAt["folder"] = time.Now()
	a.route = route{page: pagePlaylist, src: lib.id, id: "folder"}
	tt := ui.NewTester(a.view, 1000, 800)
	settled(tt)
	select {
	case offset := <-calls:
		t.Fatalf("prefetched before scroll: %d", offset)
	default:
	}
	tt.Scroll(700, 400, 0, 100000)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if got := wait(t, calls, "playlist continuation"); got != 30 {
		t.Fatalf("lost plugin cursor: %d", got)
	}
	until(t, ch, func() bool { return len(lib.playlists["folder"].Tracks) == 25 })
	settled(tt)
	tt.Scroll(700, 400, 0, 100000)
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("Favorite 25"); !ok || lib.playlists["folder"].More {
		t.Fatal("final playlist row did not appear at bottom")
	}
}
