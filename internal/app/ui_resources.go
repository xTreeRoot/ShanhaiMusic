package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
)

type resourceData struct {
	track           music.Track
	state           *music.ResourceState
	busy            bool
	inFlight        bool
	err             string
	nextAction      string
	selectingFiles  bool
	fileSelection   map[int]bool
	fileSaveMessage string
}

func (a *app) openResource(track music.Track) {
	lib := a.trackLib(&track)
	if lib == nil {
		return
	}
	if lib.resources[track.ID] == nil {
		lib.resources[track.ID] = &resourceData{track: track}
	}
	if lib.can("resourceLibrary") {
		data := lib.resources[track.ID]
		data.selectingFiles, data.fileSelection, data.fileSaveMessage = false, nil, ""
		lib.resourceHub.selected = track.ID
		if a.route.page != pageHome {
			a.open(route{page: pageHome, src: lib.id})
		}
	} else {
		a.open(route{page: pageResource, src: lib.id, id: track.ID})
	}
	a.resourceAction(lib, track.ID, "inspect")
}

func (a *app) resourceAction(lib *library, id, action string) {
	d := lib.resources[id]
	source, ok := lib.src.(music.ResourceSource)
	if d != nil && d.inFlight {
		if action == "start" || action == "pause" || action == "resume" || action == "remove" {
			d.nextAction = action
		}
		return
	}
	if d == nil || !ok || !lib.can("resourceAction") {
		return
	}
	d.inFlight, d.busy, d.err = true, action != "status", ""
	if action == "start" || action == "pause" || action == "resume" || action == "remove" {
		lib.resourceHub.downloadRevision++
	}
	go func() {
		state, err := source.ResourceAction(id, action)
		a.post(func() {
			if lib.resources[id] != d {
				return
			}
			d.inFlight, d.busy = false, false
			if err != nil {
				d.err = a.problem(lib, err, T("Could not update this resource"))
				return
			}
			if action == "remove" {
				h := lib.resourceHub
				kept := h.downloads[:0]
				for _, entry := range h.downloads {
					if entry.Resource.ID != id {
						kept = append(kept, entry)
					}
				}
				h.downloads = kept
				if h.selected == id {
					h.selected = ""
				}
				delete(lib.resources, id)
				return
			}
			d.state = state
			d.track = resourceMetadataTrack(d.track, state)
			if lib.resourceHub.result != nil {
				for i, track := range lib.resourceHub.result.Tracks {
					if track.ID == id {
						lib.resourceHub.result.Tracks[i] = d.track
					}
				}
			}
			if state == nil {
				return
			}
			for i := range lib.resourceHub.downloads {
				if lib.resourceHub.downloads[i].Resource.ID == id {
					lib.resourceHub.downloads[i].State = *state
				}
			}
			if d.nextAction != "" {
				next := d.nextAction
				d.nextAction = ""
				a.resourceAction(lib, id, next)
				return
			}
			if !(a.route.page == pageHome && lib.resourceHub.tab == 3) && a.resourceVisible(lib, id) && state.Active() {
				time.AfterFunc(2*time.Second, func() {
					a.post(func() {
						if a.resourceVisible(lib, id) {
							a.resourceAction(lib, id, "status")
						}
					})
				})
			}
		})
	}()
}

func resourceSize(size int64) string {
	if size >= 1<<30 {
		return fmt.Sprintf("%.2f GB", float64(size)/(1<<30))
	}
	if size >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	}
	if size >= 1<<10 {
		return fmt.Sprintf("%.1f KB", float64(size)/(1<<10))
	}
	return fmt.Sprintf("%d B", size)
}

func resourceStatus(state string) string {
	switch state {
	case "restoring":
		return T("Restoring local files")
	case "checking":
		return T("Checking local files")
	case "metadata":
		return T("Fetching file list")
	case "ready":
		return T("Ready to download")
	case "downloading":
		return T("Downloading")
	case "paused":
		return T("Paused")
	case "complete":
		return T("Download complete")
	case "error":
		return T("Download failed")
	default:
		return state
	}
}

func (a *app) resourceRow(c *ui.Context, track music.Track) {
	ui.Row(c).Gap(12).Padding(10).AlignItems(ui.Center).Children(func() {
		ui.Button(c.Key("resource"), track.Name).Grow(1).OnClick(func() { a.openResource(track) })
		if track.Description != "" {
			ui.Text(c, track.Description).FontSize(12).TextColor(a.pal.muted).MaxLines(2)
		}
	})
}

func (a *app) resourcePage(c *ui.Context) {
	lib, id := a.library, a.route.id
	d := lib.resources[id]
	if d == nil {
		a.centered(c, T("Reopen this resource"), nil)
		return
	}
	a.scrollPage(c, func() {
		a.heading(c, d.track.Name, T("Resources"))
		ui.Row(c).Gap(10).Children(func() {
			if lib.can("resourceAction") {
				action, label := "start", "Download locally"
				if d.state != nil {
					switch d.state.State {
					case "downloading", "restoring", "checking":
						action, label = "pause", "Pause download"
					case "paused":
						action, label = "resume", "Resume download"
					case "complete":
						label = "Downloaded"
					}
				}
				ui.Button(c, T(label)).Disabled(d.busy || label == "Downloaded").OnClick(func() { a.resourceAction(lib, id, action) })
				ui.Button(c, T("Refresh progress")).Disabled(d.busy).OnClick(func() { a.resourceAction(lib, id, "status") })
			}
			if lib.can("like") {
				label := "Save to local favorites"
				lib.wantLikes = append(lib.wantLikes, d.track.ID)
				liked := a.isLiked(&d.track)
				if liked {
					label = "Remove from local favorites"
				}
				ui.Button(c, T(label)).OnClick(func() { a.setLikeIn(lib, &d.track, !liked) })
			}
			ui.Button(c, T("Copy magnet link")).OnClick(func() { copyText(d.track.ResourceURL) })
		})
		if d.err != "" {
			ui.Text(c, d.err).TextColor(a.pal.accent).MaxLines(4)
		}
		if state := d.state; state != nil {
			a.resourceTransferProgress(c, state)
			if state.SavePath != "" {
				ui.Text(c, state.SavePath).FontSize(12).TextColor(a.pal.muted).MaxLines(3)
				ui.Button(c, T("Open download folder")).OnClick(func() { go mygo.Shell.OpenPath(state.SavePath) })
			}
			if state.Error != "" {
				ui.Text(c, state.Error).TextColor(a.pal.accent)
			}
			for _, file := range state.Files {
				ui.Row(c.Key(file.Index)).Padding(8).Gap(12).Children(func() {
					ui.Text(c, file.Name).Grow(1).MaxLines(2)
					ui.Text(c, resourceSize(file.Downloaded)+" / "+resourceSize(file.Size)).FontSize(12).TextColor(a.pal.muted)
				})
			}
		}
	})
}

// 元数据就绪后才采纳引擎名称；没有文件时原生名称可能只是裸哈希。
func resourceMetadataTrack(track music.Track, state *music.ResourceState) music.Track {
	if track.ResourceParentID != "" || state == nil || len(state.Files) == 0 {
		return track
	}
	if strings.TrimSpace(state.Name) != "" {
		track.Name = state.Name
		track.Description = ""
	}
	size := state.Size
	track.ResourceSize = &size
	kinds := map[string]bool{}
	for _, file := range state.Files {
		if file.MediaType == "music" || file.MediaType == "video" {
			kinds[file.MediaType] = true
		}
	}
	if len(kinds) > 1 {
		track.ResourceType = "mixed"
	} else {
		for kind := range kinds {
			track.ResourceType = kind
		}
	}
	return track
}
