package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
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
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, T("Resource details")).FontSize(12).TextColor(a.pal.muted).Grow(1)
		iconButton(c, iconX, 18, a.pal.muted, T("Close")).OnClick(func() { h.selected = "" })
	})
	ui.Text(c, d.track.Name).FontSize(20).FontWeight(650).MaxLines(4).Margin(14, 0)
	if !d.selectingFiles {
		ui.Row(c).Gap(8).Wrap().Children(func() {
			liked := false
			for _, t := range h.snapshot.Favorites {
				if t.ID == d.track.ID {
					liked = true
				}
			}
			label := T("Favorite")
			if liked {
				label = T("Unfavorite")
			}
			pillButton(c, iconHeart, label, ui.Transparent, a.pal.text).Disabled(h.busy).OnClick(func() { a.setLikeIn(lib, &d.track, !liked) })
			pillButton(c, iconFolder, T("Save as folder"), ui.Transparent, a.pal.text).OnClick(func() { a.resourceFolderEditor(lib, &d.track, nil) })
		})
	}
	var indices []int
	if d.selectingFiles {
		for index, picked := range d.fileSelection {
			if picked {
				indices = append(indices, index)
			}
		}
		slices.Sort(indices)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			ui.Button(c, T("Favorite selected files")).Disabled(h.busy || len(indices) == 0).OnClick(func() {
				a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "favoriteFiles", ResourceID: d.track.ID, FileIndices: indices}, 0)
			})
			ui.Button(c, T("Save selected files as folder")).Disabled(h.busy || len(indices) == 0).OnClick(func() {
				a.resourceFolderEditor(lib, &d.track, nil)
				h.createFileIndices = indices
			})
		})
	}
	if len(h.snapshot.Folders) > 0 {
		names := []string{T("Choose a folder")}
		for _, folder := range h.snapshot.Folders {
			names = append(names, folder.Name+" · "+folder.ID)
		}
		if h.folderTarget == "" {
			h.folderTarget = names[0]
		}
		ui.Row(c).Gap(8).Margin(12, 0).Children(func() {
			ui.Select(c.Key("target-folder"), &h.folderTarget, names).Grow(1).MinWidth(0).Label(T("Add to folder"))
			label := T("Add to folder")
			if d.selectingFiles {
				label = T("Add selected files to folder")
			}
			ui.Button(c, label).Disabled(h.busy || h.folderTarget == names[0] || d.selectingFiles && len(indices) == 0).OnClick(func() {
				for _, f := range h.snapshot.Folders {
					if h.folderTarget == f.Name+" · "+f.ID {
						a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "addToFolder", ID: f.ID, ResourceID: d.track.ID, FileIndices: indices}, 0)
						break
					}
				}
			})
		})
	}
	if d.fileSaveMessage != "" {
		ui.Text(c, d.fileSaveMessage).FontSize(12).TextColor(a.pal.muted)
	}
	if d.selectingFiles && h.err != "" {
		ui.Text(c, h.err).TextColor(a.pal.accent).MaxLines(3)
	}
	if d.err != "" {
		ui.Text(c, d.err).TextColor(a.pal.accent).MaxLines(4)
	}
	if d.busy {
		ui.Spinner(c)
	}
	state := d.state
	if state != nil {
		if len(state.Files) == 0 && state.Transport != "stream" {
			ui.Text(c, T("Waiting for peers to provide the resource name and file list")).FontSize(13).TextColor(a.pal.muted).MaxLines(3).Margin(16, 0, 8, 0)
			ui.Button(c, T("Retry metadata")).Disabled(d.busy).OnClick(func() { a.resourceAction(lib, d.track.ID, "inspect") })
		} else {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Margin(16, 0, 8, 0).Children(func() {
				label := fmt.Sprintf("%s · %d", T("Files"), len(state.Files))
				if d.selectingFiles {
					label = fmt.Sprintf(T("%d files selected"), len(indices))
				}
				ui.Text(c, label).Grow(1).FontSize(13).FontWeight(600)
				if h.snapshot.SupportsFileSelection && d.track.ResourceParentID == "" && len(state.Files) > 0 {
					action := T("Select files")
					if d.selectingFiles {
						action = T("Cancel selection")
					}
					ui.Button(c, action).Disabled(h.busy).OnClick(func() {
						d.selectingFiles = !d.selectingFiles
						d.fileSelection = map[int]bool{}
						d.fileSaveMessage = ""
					})
				}
			})
		}
		for _, file := range state.Files {
			a.resourceFileRow(c.Key(file.Index), lib, d.track, file, d)
		}
		if state.SavePath != "" && state.State != "complete" {
			ui.Button(c, T("Open download folder")).OnClick(func() { a.revealResourceStorage(lib, state.SavePath) })
		}
		if state.Transport != "stream" {
			a.resourceTransferProgress(c, state)
		}
		if state.Error != "" {
			ui.Text(c, state.Error).TextColor(a.pal.accent).MaxLines(4)
		}
	}
	ui.Row(c).Gap(8).Wrap().Margin(16, 0).Children(func() {
		if d.track.ResourceTransport == "stream" {
			ui.PrimaryButton(c, T("Play in Shanhai")).Disabled(h.busy).OnClick(func() { a.playResourceFile(lib, d.track.ID, 0, 0) })
		} else {
			if state != nil && state.State == "metadata" {
				pillButton(c, iconDown, T("Download locally"), ui.Transparent, a.pal.accent).Disabled(d.busy).OnClick(func() { a.beginResourceDownload(lib, d.track) })
			} else {
				a.resourceDownloadControl(c, lib, d.track, state)
			}
		}
		ui.Button(c, T("Copy magnet link")).OnClick(func() { copyText(d.track.ResourceURL) })
		ui.Button(c, T("Refresh progress")).Disabled(d.busy).OnClick(func() { a.resourceAction(lib, d.track.ID, "status") })
	})
}

func (a *app) resourceFileRow(c *ui.Context, lib *library, track music.Track, file music.ResourceFile, detail *resourceData) {
	ready := file.Path != "" || file.URL != ""
	av := file.MediaType == "music" || file.MediaType == "video"
	ui.Row(c).Gap(10).Padding(12, 0).AlignItems(ui.Center).Border(1, a.pal.hairline).BorderWidth(0, 0, 1, 0).Children(func() {
		ui.Icon(c, resourceIcon(file.MediaType)).Size(19, 19).TextColor(a.pal.muted)
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, file.Name).FontSize(13).MaxLines(3)
			status := T("Not downloaded")
			if ready {
				status = T("Downloaded")
			} else if av && file.Streamable {
				status = T("Play while downloading")
			}
			ui.Text(c, resourceKind(file.MediaType)+" · "+resourceSize(file.Size)+" · "+status).FontSize(11).TextColor(a.pal.muted).MaxLines(2)
			if av && !ready && !file.Streamable {
				ui.Text(c, T("Download this file before playing")).FontSize(11).TextColor(a.pal.muted)
			}
		})
		if detail != nil && detail.selectingFiles {
			checked := detail.fileSelection[file.Index]
			ui.Checkbox(c.Key("pick"), &checked, "").Label(T("Select file") + " " + file.Name).
				Disabled(lib.resourceHub.busy).OnClick(func() { detail.fileSelection[file.Index] = checked })
			return
		}
		if av && (ready || file.Streamable) {
			label := T("Play in Shanhai")
			if !ready {
				label = T("Play while downloading")
			}
			iconButton(c, iconPlay, 18, a.pal.accent, label).Disabled(lib.resourceHub.busy).OnClick(func() { a.playResourceFile(lib, track.ID, file.Index, 0) })
		}
		if opener, ok := lib.src.(interface{ ResourcePreviewPath(string) (string, error) }); ok && !av && file.Path != "" {
			switch strings.ToLower(filepath.Ext(file.Path)) {
			case ".pdf", ".epub", ".txt", ".md", ".csv", ".log", ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic":
				ui.Button(c, T("Open file")).OnClick(func() {
					go func() {
						path, err := opener.ResourcePreviewPath(file.Path)
						if err == nil {
							err = mygo.Shell.OpenPath(path)
						}
						if err != nil {
							a.post(func() { lib.resourceHub.err = T("Could not open this file") })
						}
					}()
				})
			}
		}
		if !ready {
			iconButton(c, iconDown, 18, a.pal.accent, T("Download locally")).OnClick(func() { a.beginResourceDownload(lib, track) })
		}
	})
}
