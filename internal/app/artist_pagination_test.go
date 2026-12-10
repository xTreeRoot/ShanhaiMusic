package app

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
)

type pagedArtistSource struct {
	*fakeSource
	load func(string, int) (*music.ArtistPage, error)
}

func (source *pagedArtistSource) Artist(id string) (*music.ArtistPage, error) {
	return source.load(id, 0)
}

func (source *pagedArtistSource) ArtistPage(id string, offset int) (*music.ArtistPage, error) {
	return source.load(id, offset)
}

func TestArtistWorksLoadNextOnScrollAndRetry(t *testing.T) {
	a := newTestApp()
	callbacks := posts(a)
	calls := make(chan int, 8)
	attempts := 0
	rows := make([]music.Track, 26)
	for index := range rows {
		rows[index] = music.Track{ID: fmt.Sprint(index + 1), Source: "fake", Name: fmt.Sprintf("作品 %d", index+1)}
	}
	a.library.src = &pagedArtistSource{fake(a), func(id string, offset int) (*music.ArtistPage, error) {
		calls <- offset
		if id != "creator" {
			return nil, errors.New("wrong author")
		}
		if offset == 0 {
			return &music.ArtistPage{Artist: music.Artist{ID: id, Name: "创作者"}, Tracks: rows[:24:24], More: true, NextOffset: 25}, nil
		}
		attempts++
		if attempts == 1 {
			return nil, errors.New("temporary works failure")
		}
		return &music.ArtistPage{Tracks: rows[23:], NextOffset: 50}, nil
	}}
	a.loadArtist(a.library, "creator")
	runPost(t, callbacks)
	if wait(t, calls, "first author page") != 0 {
		t.Fatal("wrong initial offset")
	}
	a.open(route{page: pageArtist, src: "fake", id: "creator"})
	tester := ui.NewTester(a.view, 1000, 800)
	settled(tester)
	select {
	case offset := <-calls:
		t.Fatalf("loaded before scrolling: %d", offset)
	default:
	}
	tester.Scroll(700, 400, 0, 100000)
	tester.Advance(time.Second)
	settled(tester)
	if wait(t, calls, "next author page") != 25 {
		t.Fatal("did not use the provider cursor")
	}
	until(t, callbacks, func() bool { return !a.artists["creator"].loadingMore })
	settled(tester)
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "artist-next-page-retry.png", tester.Image())
	}
	if err := tester.Click("Retry"); err != nil {
		t.Fatalf("%v; state: %+v; rows: %v", err, a.artists["creator"], tester.Texts())
	}
	if wait(t, calls, "author retry") != 25 {
		t.Fatal("retry advanced the failed cursor")
	}
	until(t, callbacks, func() bool { return !a.artists["creator"].loadingMore })
	settled(tester)
	tester.Scroll(700, 400, 0, 100000)
	tester.Advance(time.Second)
	settled(tester)
	page := a.artists["creator"].page
	if len(page.Tracks) != 26 || page.More || page.NextOffset != 50 {
		t.Fatalf("author continuation: %+v", page)
	}
	if _, ok := tester.Find("作品 26"); !ok {
		t.Fatal("the appended work is not visible")
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "artist-next-page-loaded.png", tester.Image())
	}
	select {
	case offset := <-calls:
		t.Fatalf("continued after the last page: %d", offset)
	default:
	}
}

func TestArtistInitialWorksErrorCanRetryWithoutLosingProfile(t *testing.T) {
	a := newTestApp()
	callbacks := posts(a)
	calls := make(chan string, 4)
	fake(a).artist = func(id string) (*music.ArtistPage, error) {
		calls <- id
		page := &music.ArtistPage{Artist: music.Artist{ID: id, Name: "作者资料"}}
		if len(calls) == 1 {
			page.Empty = "作品暂时无法加载"
		} else {
			page.Tracks = []music.Track{{ID: "first", Name: "恢复的作品"}}
		}
		return page, nil
	}
	a.loadArtist(a.library, "creator")
	runPost(t, callbacks)
	a.open(route{page: pageArtist, src: "fake", id: "creator"})
	tester := ui.NewTester(a.view, 1000, 800)
	settled(tester)
	if _, ok := tester.Find("作者资料"); !ok {
		t.Fatal("missing author profile")
	}
	if err := tester.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	until(t, callbacks, func() bool { return a.artists["creator"].page != nil })
	settled(tester)
	if _, ok := tester.Find("恢复的作品"); !ok {
		t.Fatal("retry did not restore works")
	}
}

func TestArtistContinuationIgnoresReplacedPageAndStopsRepeatedWorks(t *testing.T) {
	a := newTestApp()
	callbacks := posts(a)
	requests := make(chan int, 4)
	replies := make(chan *music.ArtistPage, 4)
	a.library.src = &pagedArtistSource{fake(a), func(_ string, offset int) (*music.ArtistPage, error) {
		requests <- offset
		return <-replies, nil
	}}
	first := music.Track{ID: "one", Name: "作品"}
	old := &artistData{page: &music.ArtistPage{Tracks: []music.Track{first}, More: true, NextOffset: 25}}
	a.artists["creator"] = old
	a.loadArtistNext(a.library, "creator", old)
	a.loadArtistNext(a.library, "creator", old)
	if wait(t, requests, "author continuation") != 25 {
		t.Fatal("wrong offset")
	}
	fresh := &artistData{page: &music.ArtistPage{Tracks: []music.Track{first}, More: true, NextOffset: 25}}
	a.artists["creator"] = fresh
	a.library.accountGen++
	replies <- &music.ArtistPage{Tracks: []music.Track{{ID: "late"}}}
	runPost(t, callbacks)
	if len(fresh.page.Tracks) != 1 || fresh.page.Tracks[0].ID != "one" {
		t.Fatal("late response changed the replacement page")
	}
	a.loadArtistNext(a.library, "creator", fresh)
	if wait(t, requests, "replacement continuation") != 25 {
		t.Fatal("replacement reused old cursor")
	}
	replies <- &music.ArtistPage{Tracks: []music.Track{first}, More: true, NextOffset: 50}
	runPost(t, callbacks)
	if fresh.page.More || len(fresh.page.Tracks) != 1 {
		t.Fatal("repeated works kept paging")
	}
	select {
	case offset := <-requests:
		t.Fatalf("overlapping continuation at %d", offset)
	default:
	}
}

func TestArtistQueueContinuesAtProviderOffset(t *testing.T) {
	a := newTestApp()
	var offsets []int
	a.library.src = &pagedArtistSource{fake(a), func(_ string, offset int) (*music.ArtistPage, error) {
		offsets = append(offsets, offset)
		if len(offsets) == 1 {
			return nil, errors.New("temporary")
		}
		return &music.ArtistPage{Tracks: []music.Track{{ID: "tail"}}, NextOffset: 50}, nil
	}}
	tracks := []music.Track{{ID: "one"}}
	a.artists["creator"] = &artistData{page: &music.ArtistPage{Tracks: tracks, More: true, NextOffset: 25}}
	next := trackListPages(a.library, route{page: pageArtist, id: "creator"}, tracks)
	if next == nil {
		t.Fatal("author queue has no continuation")
	}
	if _, _, err := next(); err == nil {
		t.Fatal("continuation hid a request error")
	}
	last, more, err := next()
	if err != nil || more || len(last) != 1 || last[0].ID != "tail" || len(offsets) != 2 || offsets[0] != 25 || offsets[1] != 25 {
		t.Fatalf("queue continuation: %v, %v, %v, offsets %v", last, more, err, offsets)
	}
}
