package app

import (
	"context"
	"errors"
	"mygo-music/internal/music"
	"testing"
)

func TestCacheCollectsAllPlaylistPagesWithoutRepeatingTrackIdentities(t *testing.T) {
	first := music.Track{Source: "one", ID: "same"}
	fresh := music.Track{Source: "one", ID: "new"}
	other := music.Track{Source: "two", ID: "same"}
	calls := 0
	next := func() ([]music.Track, bool, error) {
		calls++
		if calls == 1 {
			return []music.Track{first, fresh}, true, nil
		}
		return []music.Track{fresh, other}, false, nil
	}
	tracks, err := collectCacheTracks(t.Context(), []music.Track{first, first}, next)
	if err != nil || calls != 2 || len(tracks) != 3 || tracks[2].Source != "two" {
		t.Fatalf("did not collect whole list: %+v calls=%d err=%v", tracks, calls, err)
	}
}

func TestCacheCollectionFailsOnLaterPageOrCancellation(t *testing.T) {
	expected := errors.New("page unavailable")
	_, err := collectCacheTracks(t.Context(), nil, func() ([]music.Track, bool, error) { return nil, false, expected })
	if !errors.Is(err, expected) {
		t.Fatal("later page error hidden")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = collectCacheTracks(ctx, nil, func() ([]music.Track, bool, error) {
		t.Fatal("cancelled download fetched another page")
		return nil, false, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost")
	}
}
