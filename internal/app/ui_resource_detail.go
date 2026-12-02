package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
)

func (a *app) beginResourceDownload(lib *library, track music.Track) {
	if lib.resources[track.ID] == nil {
		lib.resources[track.ID] = &resourceData{track: track}
	}
	lib.resourceHub.selected = track.ID
	a.resourceAction(lib, track.ID, "start")
}

func (a *app) resourceHubDetails(c *ui.Context, lib *library) {
	h := lib.resourceHub
	d := lib.resources[h.selected]
	if d == nil {
		return
	}
	ui.Row(c).Gap(8).Children(func() {
		ui.Text(c, d.track.Name).FontSize(18).FontWeight(600).Grow(1).MinWidth(0).MaxLines(3)
		ui.Button(c, T("Close")).OnClick(func() { h.selected = "" })
	})
	ui.Row(c).Gap(8).Wrap().Margin(12, 0).Children(func() {
		if d.track.ResourceTransport != "stream" {
			action, label := "start", "Download locally"
			if d.state != nil {
				switch d.state.State {
				case "downloading":
					action, label = "pause", "Pause download"
				case "paused":
					action, label = "resume", "Resume download"
				case "complete":
					label = "Downloaded"
				}
			}
			ui.Button(c, T(label)).Disabled(d.busy || label == "Downloaded").OnClick(func() { a.resourceAction(lib, d.track.ID, action) })
		}
		ui.Button(c, T("Copy magnet link")).OnClick(func() { copyText(d.track.ResourceURL) })
		ui.Button(c, T("Refresh progress")).Disabled(d.busy).OnClick(func() { a.resourceAction(lib, d.track.ID, "status") })
	})
	if d.err != "" {
		ui.Text(c, d.err).TextColor(a.pal.accent).MaxLines(4)
	}
	if d.busy {
		ui.Spinner(c)
	}
	if len(h.snapshot.Folders) > 0 {
		names := []string{T("Choose a folder")}
		for _, folder := range h.snapshot.Folders {
			names = append(names, folder.Name+" · "+folder.ID)
		}
		if h.folderTarget == "" {
			h.folderTarget = names[0]
		}
		ui.Select(c.Key("target-folder"), &h.folderTarget, names).Label(T("Add to folder"))
		ui.Button(c, T("Add to folder")).Disabled(h.busy).OnClick(func() {
			for _, folder := range h.snapshot.Folders {
				if h.folderTarget == folder.Name+" · "+folder.ID {
					a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "addToFolder", ID: folder.ID, ResourceID: d.track.ID}, 0)
					break
				}
			}
		})
	}
	if d.state == nil {
		return
	}
	state := d.state
	ui.Text(c, resourceStatus(state.State)).FontSize(13).Margin(12, 0)
	if state.Transport != "stream" {
		ui.Progress(c, state.Progress)
		ui.Text(c, fmt.Sprintf("%.1f%% · %s / %s · %s/s", state.Progress*100, resourceSize(state.Downloaded), resourceSize(state.Size), resourceSize(state.DownloadRate))).FontSize(12).TextColor(a.pal.muted)
	}
	if state.Error != "" {
		ui.Text(c, state.Error).TextColor(a.pal.accent).MaxLines(4)
	}
	for _, file := range state.Files {
		ui.Column(c.Key(file.Index)).Padding(10, 0).Gap(5).Children(func() {
			ui.Text(c, file.Name).MaxLines(3)
			ui.Text(c, file.MediaType+" · "+resourceSize(file.Downloaded)+" / "+resourceSize(file.Size)).FontSize(12).TextColor(a.pal.muted)
			playable := file.MediaType == "music" || file.MediaType == "video"
			ready := file.Path != "" || file.URL != ""
			if playable {
				ui.Button(c, T("Play in Shanhai")).Disabled(!ready || h.busy).OnClick(func() { a.playResourceFile(lib, d.track.ID, file.Index, 0) })
			}
			if playable && !ready {
				ui.Text(c, T("Download this file before playing")).FontSize(12).TextColor(a.pal.muted)
			}
		})
	}
}
