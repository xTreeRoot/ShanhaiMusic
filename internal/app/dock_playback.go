package app

import (
	"strings"

	"github.com/egoist/mygo"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

type dockPlaybackState struct {
	source, title, credit             string
	hasTrack, playing, canLike, liked bool
	shuffle                           bool
	repeat                            player.RepeatMode
}

// playbackSourceName names the playing track's source, even when another
// source is selected in the window.
func (a *app) playbackSourceName(track *music.Track) string {
	if lib := a.libOf(track.Source); lib != nil {
		return lib.name()
	}
	return a.settingsSourceName(track.Source)
}

func (a *app) dockLikeLibrary(track *music.Track) *library {
	if track == nil {
		return nil
	}
	lib := a.libOf(track.Source)
	if track.Source == "" {
		lib = a.library
	}
	if lib != nil && lib.canLike(track) {
		return lib
	}
	return nil
}

func (a *app) dockPlaybackState() dockPlaybackState {
	if a.pl == nil {
		return dockPlaybackState{}
	}
	track := a.pl.Current()
	state := dockPlaybackState{hasTrack: track != nil, playing: a.pl.Playing(),
		shuffle: a.pl.Shuffle(), repeat: a.pl.Repeat()}
	if track == nil {
		return state
	}
	state.source = a.playbackSourceName(track)
	state.title = track.Name
	artists := make([]string, 0, len(track.Artists))
	for _, artist := range track.Artists {
		if artist.Name != "" {
			artists = append(artists, artist.Name)
		}
	}
	state.credit = strings.Join(artists, "/")
	if track.Album.Name != "" {
		if state.credit != "" {
			state.credit += " - "
		}
		state.credit += track.Album.Name
	}
	if lib := a.dockLikeLibrary(track); lib != nil {
		state.canLike = lib.signedOut() || !lib.likedPending[track.ID]
		state.liked = lib.liked[track.ID]
	}
	return state
}

func (a *app) installDockPlayback() func() {
	var previous dockPlaybackState
	installed := false
	return func() {
		if a.quitting || a.pl == nil {
			return
		}
		if track := a.pl.Current(); track != nil {
			if lib := a.dockLikeLibrary(track); lib != nil && lib.can("isLiked") && !lib.signedOut() && !lib.likeFresh(track.ID) {
				a.askLiked(lib, []string{track.ID})
			}
		}
		state := a.dockPlaybackState()
		if !installed || state != previous {
			previous, installed = state, true
			mygo.App.Dock.SetMenu(a.dockPlaybackMenu(state))
		}
	}
}

func (a *app) dockPlaybackMenu(state dockPlaybackState) *mygo.Menu {
	run := func(action func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			if a.pl == nil || a.pl.Current() == nil {
				return
			}
			action()
			a.redraw()
		}
	}
	heading, playback, like := T("Not Playing"), T("Play"), T("Like Song")
	if state.hasTrack {
		heading = T("Now Playing")
	}
	if state.playing {
		playback = TC("Pause", "dock")
	}
	if state.liked {
		like = T("Unlike")
	}
	items := []*mygo.MenuItem{{Label: heading, Disabled: true}}
	for _, line := range []string{state.source, state.title, state.credit} {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			items = append(items, &mygo.MenuItem{Label: "\u2002" + line, Disabled: true})
		}
	}
	repeat := make([]*mygo.MenuItem, 0, 3)
	for _, choice := range []struct {
		label string
		mode  player.RepeatMode
	}{
		{"Off", player.RepeatOff},
		{"Repeat All", player.RepeatAll},
		{"Repeat One", player.RepeatOne},
	} {
		repeat = append(repeat, &mygo.MenuItem{Label: T(choice.label), Type: mygo.MenuItemRadio,
			Checked: state.repeat == choice.mode, Click: run(func() { a.pl.SetRepeat(choice.mode) })})
	}
	// MyGo places app items above the Dock's own window and quit commands.
	return mygo.NewMenu(append(items,
		&mygo.MenuItem{ID: "play", Label: playback, Disabled: !state.hasTrack, Click: run(func() { a.pl.TogglePlay() })},
		&mygo.MenuItem{ID: "next", Label: TC("Next", "dock"), Disabled: !state.hasTrack, Click: run(func() { a.pl.Next() })},
		&mygo.MenuItem{ID: "previous", Label: TC("Previous", "dock"), Disabled: !state.hasTrack, Click: run(func() { a.pl.Prev() })},
		&mygo.MenuItem{ID: "like", Label: like, Disabled: !state.canLike, Click: run(func() {
			track := a.pl.Current()
			if lib := a.dockLikeLibrary(track); lib != nil && (lib.signedOut() || !lib.likedPending[track.ID]) {
				a.likeCurrent()
			}
		})},
		&mygo.MenuItem{ID: "repeat", Label: TC("Repeat", "dock"), Disabled: !state.hasTrack, Submenu: repeat},
		&mygo.MenuItem{ID: "shuffle", Label: T("Shuffle"), Type: mygo.MenuItemCheckbox, Checked: state.shuffle, Disabled: !state.hasTrack,
			Click: run(func() { a.pl.ToggleShuffle() })},
	))
}
