package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
	"strings"
)

func (a *app) resourceFolderTiles(c *ui.Context, lib *library, folders []music.ResourceFolder) {
	width, _ := c.Size()
	cols := 3
	if width < 1000 {
		cols = 2
	}
	ui.Grid(c).Columns(cols).GapX(12).GapY(12).Children(func() {
		for _, folder := range folders {
			if !strings.Contains(strings.ToLower(folder.Name), strings.ToLower(lib.resourceHub.filter)) {
				continue
			}
			b := ui.ButtonBase(c.Key(folder.ID)).Padding(16).Radius(12).Border(1, a.pal.hairline).Background(a.pal.bg).Label(folder.Name)
			b.OnClick(func() { a.openResourceFolder(lib, folder) }).Children(func() {
				ui.Column(c).Grow(1).AlignItems(ui.Start).Gap(10).MinWidth(0).Children(func() {
					ui.Icon(c, iconFolder).Size(25, 25).TextColor(a.pal.accent)
					ui.Text(c, folder.Name).FontSize(14).FontWeight(600).MaxLines(1)
					count, known := 0, true
					for _, track := range folder.Resources {
						if track.ResourceParentID != "" {
							count++
							continue
						}
						d := lib.resources[track.ID]
						if d == nil || d.state == nil {
							known = false
						} else {
							count += len(d.state.Files)
						}
					}
					meta := fmt.Sprintf(T("%d resources"), len(folder.Resources))
					if known {
						meta = fmt.Sprintf(T("%d files · %d resources"), count, len(folder.Resources))
					}
					ui.Text(c, meta).FontSize(11).TextColor(a.pal.muted)
				})
			})
		}
	})
	if len(folders) == 0 {
		ui.Text(c, T("No folders yet")).FontSize(13).TextColor(a.pal.muted).Margin(12, 0)
	}
}

func (a *app) resourceFolders(c *ui.Context, lib *library) {
	h := lib.resourceHub
	for _, folder := range h.snapshot.Folders {
		if folder.ID != h.folderID {
			continue
		}
		ui.Row(c).Gap(8).Margin(12, 0).AlignItems(ui.Center).Children(func() {
			iconButton(c, iconBack, 18, a.pal.muted, T("All folders")).OnClick(func() { h.folderID = ""; h.filter = "" })
			ui.Text(c, folder.Name).FontSize(19).FontWeight(650).Grow(1).MinWidth(0).MaxLines(2)
			ui.Button(c, T("Rename")).OnClick(func() { a.resourceFolderEditor(lib, nil, &folder) })
			ui.Button(c, T("Delete folder")).Disabled(h.busy).OnClick(func() {
				a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "removeFolder", ID: folder.ID}, 0)
			})
		})
		a.resourceTypeFilters(c, lib, false)
		count := 0
		for _, track := range folder.Resources {
			if track.ResourceParentID != "" && (!resourceMatches(track, h.filter) || !resourceFileTypeMatches(track.ResourceType, h.media)) {
				continue
			}
			ui.Column(c.Key(track.ID)).Margin(12, 0).Gap(6).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.ButtonBase(c).Grow(1).MinWidth(0).Justify(ui.Start).Label(track.Name).OnClick(func() { a.openResource(track) }).Children(func() { ui.Text(c, track.Name).FontSize(13).FontWeight(600).MaxLines(2) })
					iconButton(c, iconX, 16, a.pal.muted, T("Remove from folder")).Disabled(h.busy).OnClick(func() {
						a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "removeFromFolder", ID: folder.ID, ResourceID: track.ID}, 0)
					})
				})
				if track.ResourceParentID != "" {
					count++
					return
				}
				d := lib.resources[track.ID]
				if d == nil || d.state == nil {
					if d != nil && d.err != "" {
						ui.Text(c, d.err).TextColor(a.pal.accent).MaxLines(3)
					}
					ui.Button(c, T("Refresh progress")).Disabled(d != nil && d.busy).OnClick(func() {
						if d == nil {
							lib.resources[track.ID] = &resourceData{track: track}
						}
						a.resourceAction(lib, track.ID, "inspect")
					})
					return
				}
				for _, file := range d.state.Files {
					if !resourceMatches(music.Track{Name: file.Name}, h.filter) || !resourceFileTypeMatches(file.MediaType, h.media) {
						continue
					}
					count++
					a.resourceFileRow(c.Key(file.Index), lib, track, file, nil)
				}
				if len(d.state.Files) == 0 {
					ui.Text(c, T("Fetching file list")).FontSize(12).TextColor(a.pal.muted)
				}
			})
		}
		if count == 0 {
			ui.Text(c, T("No matching files")).FontSize(13).TextColor(a.pal.muted).Margin(12, 0)
		}
		return
	}
	a.resourceFolderTiles(c, lib, h.snapshot.Folders)
}

func (a *app) resourceDialogs(c *ui.Context, lib *library) {
	h := lib.resourceHub
	ui.DialogBase(c.Key("resource-folder-editor"), &h.folderEditor, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .3))
		panel.Width(420).Padding(24).Gap(16).Radius(16).Background(a.pal.bg)
		title := T("Create folder")
		if h.renameID != "" {
			title = T("Rename")
		}
		ui.Text(c, title).FontSize(20).FontWeight(650)
		ui.TextInput(c.Key("folder-name"), &h.folderName).Placeholder(T("Folder name")).Label(T("Folder name")).AutoFocus()
		if h.renameID == "" && h.createResource == "" {
			ui.TextInput(c.Key("folder-link"), &h.folderURL).Placeholder(T("Optional magnet or media URL")).Label(T("Optional magnet or media URL"))
		}
		if len(h.createFileIndices) > 0 {
			ui.Text(c, fmt.Sprintf(T("%d files selected"), len(h.createFileIndices))).FontSize(12).TextColor(a.pal.muted)
		} else if h.createResource != "" {
			if details := lib.resources[h.createResource]; details == nil || details.track.ResourceParentID == "" {
				ui.Text(c, T("All resource files will be saved in this folder")).FontSize(12).TextColor(a.pal.muted).MaxLines(2)
			}
		}
		if h.err != "" {
			ui.Text(c, h.err).TextColor(a.pal.accent).MaxLines(4)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			ui.Button(c, T("Cancel")).Disabled(h.busy).OnClick(func() { h.folderEditor = false })
			ui.PrimaryButton(c, T("Save")).Disabled(h.busy || strings.TrimSpace(h.folderName) == "").OnClick(func() {
				action := "createFolder"
				if h.renameID != "" {
					action = "renameFolder"
				}
				a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: action, ID: h.renameID, Name: h.folderName, URL: h.folderURL, ResourceID: h.createResource, FileIndices: h.createFileIndices}, 0)
			})
		})
	})
	ui.DialogBase(c.Key("search-history-editor"), &h.historyEditor, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .3))
		panel.Width(440).MaxHeight(600).Padding(24).Gap(12).Radius(16).Background(a.pal.bg)
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("Search history")).FontSize(20).FontWeight(650).Grow(1)
			iconButton(c, iconX, 18, a.pal.muted, T("Close")).OnClick(func() { h.historyEditor = false })
		})
		ui.Scroll(c).MaxHeight(400).Children(func() {
			for _, entry := range h.snapshot.SearchHistory {
				ui.Row(c.Key(entry.ID)).Padding(8, 0).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.ButtonBase(c).Grow(1).MinWidth(0).Label(entry.Label).OnClick(func() { h.query = entry.Query; h.historyEditor = false; h.tab = 0; a.searchResources(lib, false) }).Children(func() { ui.Text(c, entry.Label).FontSize(13).MaxLines(2) })
					iconButton(c, iconX, 16, a.pal.muted, T("Remove")).Disabled(h.busy).OnClick(func() {
						a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "removeSearchHistory", ID: entry.ID}, 0)
					})
				})
			}
		})
		ui.Button(c, T("Clear search history")).Disabled(h.busy || len(h.snapshot.SearchHistory) == 0).OnClick(func() { a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "clearSearchHistory"}, 0) })
	})
}

func resourceFileTypeMatches(kind string, index int) bool {
	if index == 0 {
		return true
	}
	if index == 4 {
		return kind != "music" && kind != "video" && kind != "image"
	}
	return kind == []string{"", "music", "video", "image"}[index]
}
