package app

import (
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
	"os"
	"path/filepath"
)

func (a *app) resourceDownloads(c *ui.Context, lib *library) {
	h := lib.resourceHub
	active := false
	for _, e := range h.downloads {
		if e.State.Active() {
			active = true
		}
	}
	ui.Row(c).Margin(12, 0).Children(func() {
		ui.Text(c, fmt.Sprintf(T("%d tasks"), len(h.downloads))).FontSize(13).TextColor(a.pal.muted).Grow(1)
		ui.Button(c, T("Pause all")).Disabled(!active).OnClick(func() {
			for _, e := range h.downloads {
				if e.State.Active() {
					a.resourceDownloadAction(lib, e.Resource, "pause")
				}
			}
		})
	})
	for _, entry := range h.downloads {
		if !resourceMatches(entry.Resource, h.filter) {
			continue
		}
		ui.Row(c.Key(entry.Resource.ID)).Gap(12).Padding(14, 0).AlignItems(ui.Center).Border(1, a.pal.hairline).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Icon(c, resourceIcon(entry.Resource.ResourceType)).Size(24, 24).TextColor(a.pal.muted)
			ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
				ui.ButtonBase(c).Justify(ui.Start).Label(entry.Resource.Name).OnClick(func() { a.openResource(entry.Resource) }).Children(func() { ui.Text(c, entry.Resource.Name).FontSize(14).FontWeight(600).MaxLines(2) })
				a.resourceTransferProgress(c, &entry.State)
				if d := lib.resources[entry.Resource.ID]; d != nil && d.err != "" {
					ui.Text(c, d.err).FontSize(12).TextColor(a.pal.accent).MaxLines(3)
				}
			})
			if entry.State.SavePath != "" && entry.State.State != "complete" {
				iconButton(c, iconFolder, 18, a.pal.muted, T("Open download folder")).OnClick(func() { a.revealResourceStorage(lib, entry.State.SavePath) })
			}
			a.resourceDownloadControl(c, lib, entry.Resource, &entry.State)
			iconButton(c, iconTrash, 18, a.pal.muted, T("Remove download task")).OnClick(func() { h.removeID = entry.Resource.ID })
		})
	}
	if len(h.downloads) == 0 {
		a.empty(c, T("No downloads yet"))
	}
}

func (a *app) resourceDownloadAction(lib *library, track music.Track, action string) {
	if lib.resources[track.ID] == nil {
		lib.resources[track.ID] = &resourceData{track: track}
	}
	a.resourceAction(lib, track.ID, action)
}

func (a *app) resourceDownloadControl(c *ui.Context, lib *library, track music.Track, state *music.ResourceState) {
	action, label, icon := "start", T("Download locally"), iconDown
	if state != nil {
		switch state.State {
		case "metadata", "restoring", "checking", "downloading":
			action, label, icon = "pause", T("Pause download"), iconPause
		case "paused":
			action, label, icon = "resume", T("Resume download"), iconPlay
		case "complete":
			pillButton(c, iconFolder, T("Open download folder"), ui.Transparent, a.pal.accent).OnClick(func() { a.revealResourceStorage(lib, state.SavePath) })
			return
		}
	}
	d := lib.resources[track.ID]
	pillButton(c, icon, label, ui.Transparent, a.pal.accent).Disabled(d != nil && d.busy).OnClick(func() { a.resourceDownloadAction(lib, track, action) })
}

func (a *app) revealResourceStorage(lib *library, path string) {
	open := a.revealResourceDirectory
	if open == nil {
		open = mygo.Shell.OpenPath
	}
	go func() {
		var err error
		if !filepath.IsAbs(path) {
			err = fmt.Errorf("%s", T("Download folder unavailable"))
		} else {
			var info os.FileInfo
			info, err = os.Stat(path)
			if err == nil && !info.IsDir() {
				err = fmt.Errorf("%s", T("Download folder unavailable"))
			}
		}
		if err == nil {
			err = open(path)
		}
		if err != nil {
			a.post(func() { lib.resourceHub.err = T("Download folder unavailable") })
		}
	}()
}

func (a *app) resourceRemoveDialog(c *ui.Context, lib *library) {
	h := lib.resourceHub
	open := h.removeID != ""
	ui.DialogBase(c.Key("remove-resource-task"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .3))
		panel.Width(360).Padding(24).Gap(16).Radius(14).Background(a.pal.bg)
		ui.Text(c, T("Remove download task")).FontSize(18).FontWeight(600)
		ui.Text(c, T("Downloaded files will be kept")).FontSize(13).TextColor(a.pal.muted)
		ui.Row(c).Justify(ui.End).Gap(12).Children(func() {
			ui.Button(c, T("Cancel")).OnClick(func() { h.removeID = "" })
			ui.Button(c, T("Delete task")).OnClick(func() {
				id := h.removeID
				h.removeID = ""
				for _, entry := range h.downloads {
					if entry.Resource.ID == id {
						a.resourceDownloadAction(lib, entry.Resource, "remove")
						break
					}
				}
			})
		})
	})
	if !open {
		h.removeID = ""
	}
}

// Preparation has its own status; a missing file layout is not a zero-byte download.
func (a *app) resourceTransferProgress(c *ui.Context, state *music.ResourceState) {
	text := resourceStatus(state.State)
	if state.State == "checking" {
		ui.Progress(c, state.CheckProgress).Height(4)
	} else if !state.Preparing() {
		ui.Progress(c, state.Progress).Height(4)
		text = fmt.Sprintf("%s · %.1f%% · %s / %s · %s/s", text, state.Progress*100, resourceSize(state.Downloaded), resourceSize(state.Size), resourceSize(state.DownloadRate))
	}
	ui.Text(c, text).FontSize(12).TextColor(a.pal.muted).MaxLines(2)
	if state.Message != "" {
		ui.Text(c, state.Message).FontSize(12).TextColor(a.pal.muted).MaxLines(3)
	}
}
