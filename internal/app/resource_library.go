package app

import (
	"strings"
	"time"

	"mygo-music/internal/music"
)

type resourceHubData struct {
	snapshot                                                               music.ResourceLibrary
	result                                                                 *music.SearchResult
	downloads                                                              []music.ResourceDownloadEntry
	tab                                                                    int
	query, filter, folderID, folderName, folderURL, selected, folderTarget string
	media, sort                                                            int
	source                                                                 string
	hideEmpty                                                              bool
	loaded, busy                                                           bool
	err                                                                    string
}

func (a *app) resourceVisible(lib *library, id string) bool {
	return a.library == lib && (a.route == (route{page: pageResource, src: lib.id, id: id}) || a.route.page == pageHome && lib.resourceHub.selected == id)
}

// Every mutation returns a fresh plugin-owned snapshot. Work never retains UI values.
func (a *app) resourceLibraryAction(lib *library, request music.ResourceLibraryRequest, resume int64) {
	source, ok := lib.src.(music.ResourceLibrarySource)
	h := lib.resourceHub
	if !ok || h.busy {
		return
	}
	h.busy, h.err = true, ""
	go func() {
		result, err := source.ResourceLibrary(request)
		a.post(func() {
			if lib.resourceHub != h {
				return
			}
			h.busy = false
			if err != nil {
				h.err = a.problem(lib, err, T("Could not update this resource"))
				return
			}
			if result == nil {
				return
			}
			h.snapshot, h.loaded = *result, true
			if result.SearchResult != nil {
				if request.Offset > 0 && h.result != nil {
					result.SearchResult.Tracks = append(h.result.Tracks, result.SearchResult.Tracks...)
				}
				h.result = result.SearchResult
			}
			if result.Downloads != nil {
				h.downloads = result.Downloads
			}
			if result.Playable != nil {
				queue := result.Queue
				if len(queue) == 0 {
					queue = []music.Track{*result.Playable}
				}
				index := 0
				for i := range queue {
					if queue[i].ID == result.Playable.ID {
						index = i
					}
				}

				a.pl.PlayTrack(queue, index)
				if resume > 0 {
					a.pl.Seek(time.Duration(resume) * time.Millisecond)
				}
			}
		})
	}()
}

func (a *app) searchResources(lib *library, more bool) {
	h := lib.resourceHub
	if strings.TrimSpace(h.query) == "" {
		return
	}
	offset := 0
	if more && h.result != nil {
		offset = len(h.result.Tracks)
	}
	types := []string{"", "music", "video", "mixed", "other"}
	sorts := []string{"seeders", "size", "name"}
	a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "search", Query: h.query, Offset: offset, MediaType: types[h.media], Sort: sorts[h.sort], Source: h.source, HideNoSeeders: h.hideEmpty}, 0)
}

func (a *app) playResourceFile(lib *library, id string, index int, position int64) {
	a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "playFile", ResourceID: id, FileIndex: &index}, position)
}

// Capture the outgoing file before replacing a queue and periodically while playing.
func (a *app) recordResourcePlayback() {
	if a.pl == nil || a.pl.Current() == nil {
		return
	}
	track := *a.pl.Current()
	if track.ResourceParentID == "" {
		return
	}
	lib := a.trackLib(&track)
	source, ok := lib.src.(music.ResourceLibrarySource)
	if !ok {
		return
	}
	position, duration := a.pl.Position().Milliseconds(), a.pl.Duration().Milliseconds()
	request := music.ResourceLibraryRequest{Action: "recordPlayback", ID: track.ID, Track: &track, Position: &position, Duration: &duration}
	go func() {
		result, err := source.ResourceLibrary(request)
		if err == nil && result != nil {
			a.post(func() {
				if lib.resourceHub != nil {
					lib.resourceHub.snapshot.PlaybackHistory = result.PlaybackHistory
				}
			})
		}
	}()
}

// Route each resource file again when the queue advances, while ordinary sources
// retain their original playback preference. Paused session restoration stays quiet.
func (a *app) syncResourcePlaybackMode() {
	if a.pl == nil {
		return
	}
	track := a.pl.Current()
	if track == nil || track.ResourceParentID == "" {
		if a.resourceModeKey != "" {
			a.resourceModeKey = ""
			if a.universalVideo != nil && a.universalVideo.win != nil {
				a.universalVideo.win.Close()
			}
			a.choosePlaybackMode(a.resourcePreviousMode)
		}
		return
	}
	if !a.pl.Playing() {
		return
	}
	key := track.Source + "\x00" + track.ID
	if a.resourceModeKey == key {
		return
	}
	if a.resourceModeKey == "" {
		a.resourcePreviousMode = a.settings.PlaybackMode
	}
	a.resourceModeKey = key
	mode := playbackMusic
	if track.ResourceType == "video" {
		mode = playbackVideo
	}
	if mode == playbackMusic && a.universalVideo != nil && a.universalVideo.win != nil {
		a.universalVideo.win.Close()
	}
	a.choosePlaybackMode(mode)
}
