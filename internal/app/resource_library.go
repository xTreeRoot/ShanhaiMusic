package app

import (
	"fmt"
	"strings"
	"time"

	"mygo-music/internal/music"
)

type resourceHubData struct {
	snapshot                                                               music.ResourceLibrary
	createFileIndices                                                      []int
	result                                                                 *music.SearchResult
	downloads                                                              []music.ResourceDownloadEntry
	tab                                                                    int
	query, filter, folderID, folderName, folderURL, selected, folderTarget string
	createResource, renameID                                               string
	folderEditor, historyEditor                                            bool
	media, sort                                                            int
	source                                                                 string
	hideEmpty                                                              bool
	loaded, busy                                                           bool
	refreshing                                                             bool
	searching                                                              bool
	searchRevision                                                         uint64
	submittedQuery                                                         string
	nextPageOffset                                                         int
	downloadRevision                                                       uint64
	downloadTimer                                                          *time.Timer
	removeID                                                               string
	err                                                                    string
}

func (a *app) resourceVisible(lib *library, id string) bool {
	return a.library == lib && (a.route == (route{page: pageResource, src: lib.id, id: id}) || a.route.page == pageHome && (lib.resourceHub.selected == id || lib.resourceHub.tab == 3 || a.resourceInOpenFolder(lib, id)))
}

// Every mutation returns a fresh plugin-owned snapshot. Work never retains UI values.
func (a *app) resourceLibraryAction(lib *library, request music.ResourceLibraryRequest, resume int64) {
	source, ok := lib.src.(music.ResourceLibrarySource)
	h := lib.resourceHub
	if !ok || h.busy || request.Action == "downloads" && h.refreshing {
		return
	}
	background := request.Action == "downloads"
	searchRevision := h.searchRevision
	if request.Action == "search" {
		h.searching = true
	}
	revision := h.downloadRevision
	if background {
		h.refreshing = true
	} else {
		h.busy, h.err = true, ""
	}
	go func() {
		result, err := source.ResourceLibrary(request)
		a.post(func() {
			if lib.resourceHub != h || request.Action == "search" && h.searchRevision != searchRevision {
				return
			}
			if request.Action == "search" {
				h.searching = false
			}
			if background {
				h.refreshing = false
				a.scheduleResourceDownloads(lib)
			} else {
				h.busy = false
			}
			if err != nil {
				h.err = a.problem(lib, err, T("Could not update this resource"))
				return
			}
			if result == nil {
				return
			}
			h.snapshot, h.loaded = *result, true
			if len(request.FileIndices) > 0 {
				if data := lib.resources[request.ResourceID]; data != nil {
					label := "%d files saved to folder"
					if request.Action == "favoriteFiles" {
						label = "%d files added to favorites"
					}
					data.fileSaveMessage = fmt.Sprintf(T(label), len(request.FileIndices))
					data.selectingFiles, data.fileSelection = false, nil
				}
			}
			if request.Action == "createFolder" {
				h.folderID = ""
			}
			if request.Action == "createFolder" || request.Action == "renameFolder" {
				h.folderEditor = false
				h.createResource, h.renameID, h.folderURL = "", "", ""
				h.createFileIndices = nil
				h.tab, h.filter = 1, ""
			}
			if request.Action == "removeFolder" {
				h.folderID = ""
			}
			if request.Action == "addToFolder" {
				h.folderTarget = ""
			}
			if result.SearchResult != nil {
				if request.Offset > 0 && h.result != nil {
					result.SearchResult.Tracks = append(h.result.Tracks, result.SearchResult.Tracks...)
				}
				h.result = result.SearchResult
				if request.Action == "search" && request.Offset == 0 && strings.HasPrefix(strings.ToLower(strings.TrimSpace(request.Query)), "magnet:") && len(h.result.Tracks) == 1 {
					a.openResource(h.result.Tracks[0])
				}
			}
			if result.Downloads != nil && revision == h.downloadRevision {
				h.downloads = result.Downloads
				for _, entry := range result.Downloads {
					if data := lib.resources[entry.Resource.ID]; data != nil && !data.inFlight {
						state := entry.State
						data.state = &state
						data.track = resourceMetadataTrack(entry.Resource, &state)
					}
				}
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
	term := strings.TrimSpace(h.query)
	if more {
		term = h.submittedQuery
	}
	if h.busy || term == "" {
		return
	}
	h.searchRevision++
	offset := 0
	if more && h.result != nil {
		offset = len(h.result.Tracks)
	} else {
		h.submittedQuery, h.nextPageOffset = term, 0
		a.pageScroll.Y = 0
	}
	types := []string{"", "music", "video", "mixed", "other"}
	sorts := []string{"seeders", "size", "name"}
	a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "search", Query: term, Offset: offset, MediaType: types[h.media], Sort: sorts[h.sort], Source: h.source, HideNoSeeders: h.hideEmpty}, 0)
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

func (a *app) resourceInOpenFolder(lib *library, id string) bool {
	h := lib.resourceHub
	if h.tab != 1 || h.folderID == "" {
		return false
	}
	for _, folder := range h.snapshot.Folders {
		if folder.ID == h.folderID {
			for _, track := range folder.Resources {
				if track.ID == id {
					return true
				}
			}
		}
	}
	return false
}

func (a *app) openResourceFolder(lib *library, folder music.ResourceFolder) {
	h := lib.resourceHub
	h.tab, h.folderID, h.filter, h.selected = 1, folder.ID, "", ""
	for _, track := range folder.Resources {
		if track.ResourceParentID != "" {
			continue
		}
		if lib.resources[track.ID] == nil {
			lib.resources[track.ID] = &resourceData{track: track}
		}
		a.resourceAction(lib, track.ID, "inspect")
	}
}

func resourceResume(entry music.ResourcePlayback) int64 {
	if entry.Duration > 0 && float64(entry.Position)/float64(entry.Duration) >= .97 {
		return 0
	}
	return entry.Position
}

func (a *app) resourceFolderEditor(lib *library, track *music.Track, folder *music.ResourceFolder) {
	h := lib.resourceHub
	h.folderName, h.folderURL, h.createResource, h.renameID, h.err = "", "", "", "", ""
	h.createFileIndices = nil
	if track != nil {
		h.folderName, h.createResource = track.Name, track.ID
	}
	if folder != nil {
		h.folderName, h.renameID = folder.Name, folder.ID
	}
	h.folderEditor = true
}

// 下载轮询只保留一个计时器，不改变整页加载状态。
func (a *app) scheduleResourceDownloads(lib *library) {
	h := lib.resourceHub
	if h.downloadTimer != nil {
		h.downloadTimer.Stop()
		h.downloadTimer = nil
	}
	if a.library != lib || a.route.page != pageHome || h.tab != 3 {
		return
	}
	h.downloadTimer = time.AfterFunc(2*time.Second, func() {
		a.post(func() {
			if a.library == lib && a.route.page == pageHome && h.tab == 3 {
				if h.busy {
					a.scheduleResourceDownloads(lib)
					return
				}
				a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "downloads"}, 0)
			}
		})
	})
}

func (a *app) clearResourceSearch(lib *library) {
	h := lib.resourceHub
	if h.tab != 0 {
		h.filter = ""
		return
	}
	h.searchRevision++
	if h.searching {
		h.busy, h.searching = false, false
	}
	h.query, h.selected, h.err = "", "", ""
	h.result = nil
}
