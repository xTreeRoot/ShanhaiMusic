package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
)

func (a *app) resourceHubPage(c *ui.Context) {
	lib, h := a.library, a.library.resourceHub
	width, _ := c.Size()
	ui.Row(c.Key("resource-hub")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			a.scrollPage(c, func() {
				a.heading(c, lib.name(), "")
				if segmented(c.Key("resource-tabs"), &h.tab, T("Discover"), T("Folders"), T("Favorites"), T("Downloads"), T("Watch history")) {
					h.filter = ""
					h.media = 0
					action := "snapshot"
					if h.tab == 3 {
						action = "downloads"
					}
					a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: action}, 0)
				}
				ui.Row(c).Gap(8).Margin(16, 0).Children(func() {
					if h.tab == 0 {
						ui.TextInput(c.Key("resource-query"), &h.query).Grow(1).MinWidth(0).Placeholder(T("Keyword, magnet or HTTPS media URL")).Label(T("Search resources")).OnSubmit(func() { a.searchResources(lib, false) })
						ui.Button(c, T("Search")).Disabled(h.busy).OnClick(func() { a.searchResources(lib, false) })
					} else {
						ui.TextInput(c.Key("library-filter"), &h.filter).Grow(1).Placeholder(T("Search this page")).Label(T("Search this page"))
						ui.Button(c, T("Refresh")).Disabled(h.busy).OnClick(func() {
							action := "snapshot"
							if h.tab == 3 {
								action = "downloads"
							}
							a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: action}, 0)
						})
					}
				})
				if h.busy {
					ui.Spinner(c)
				}
				if h.err != "" {
					ui.Text(c, h.err).TextColor(a.pal.accent).MaxLines(4)
				}
				if h.snapshot.UndoAvailable {
					ui.Button(c, T("Undo removal")).Disabled(h.busy).OnClick(func() { a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "undo"}, 0) })
				}
				switch h.tab {
				case 0:
					a.resourceDiscover(c, lib)
				case 1:
					a.resourceFolders(c, lib)
				case 2:
					a.resourceTrackList(c, lib, h.snapshot.Favorites)
				case 3:
					for _, entry := range h.downloads {
						if resourceMatches(entry.Resource, h.filter) {
							a.resourceHubRow(c.Key(entry.Resource.ID), lib, entry.Resource)
							ui.Progress(c, entry.State.Progress)
							ui.Text(c, fmt.Sprintf("%s · %.1f%% · %s/s", resourceStatus(entry.State.State), entry.State.Progress*100, resourceSize(entry.State.DownloadRate))).FontSize(12).TextColor(a.pal.muted)
						}
					}
					if len(h.downloads) == 0 {
						a.empty(c, T("No downloads yet"))
					}
				case 4:
					a.resourceHistory(c, lib)
				}
				if h.selected != "" && width < 1180 {
					a.resourceHubDetails(c, lib)
				}
			})
		})
		if h.selected != "" && width >= 1180 {
			top, bottom := a.insets(c)
			ui.Scroll(c.Key("resource-detail")).Width(350).Shrink(0).Padding(top+pageGap, 16, bottom+32, 16).ScrollbarInsets(top, 0, bottom, 0).Children(func() { a.resourceHubDetails(c, lib) })
		}
	})
}

func (a *app) resourceDiscover(c *ui.Context, lib *library) {
	h := lib.resourceHub
	ui.Row(c).Gap(8).Children(func() {
		if i, changed := choice(c, "resource-kind", T("Media type"), []string{"All", "Music", "Video", "Mixed", "Other"}, h.media); changed {
			h.media = i
			a.searchResources(lib, false)
		}
		if i, changed := choice(c, "resource-sort", T("Sort"), []string{"Seeders", "Size", "Name"}, h.sort); changed {
			h.sort = i
			a.searchResources(lib, false)
		}
	})
	ui.Row(c).Gap(8).Margin(8, 0).Children(func() {
		sources := []string{"all"}
		if h.result != nil {
			for _, s := range h.result.ResourceSources {
				sources = append(sources, s.Name)
			}
		}
		if h.source == "" {
			h.source = "all"
		}
		if ui.Select(c.Key("search-source"), &h.source, sources).Label(T("Source")).Changed() {
			a.searchResources(lib, false)
		}
		if ui.Checkbox(c.Key("seeded-only"), &h.hideEmpty, T("Hide zero seeders")).Changed() {
			a.searchResources(lib, false)
		}
	})
	if h.result != nil {
		ui.Button(c, T("Back to discover")).OnClick(func() { h.result = nil })
		for _, warning := range h.result.Warnings {
			ui.Text(c, warning).FontSize(12).TextColor(a.pal.muted)
		}
		ui.Text(c, fmt.Sprintf("%d / %d", len(h.result.Tracks), h.result.Total)).FontSize(12).TextColor(a.pal.muted)
		a.resourceTrackList(c, lib, h.result.Tracks)
		if h.result.More {
			ui.Button(c, T("Load more")).Disabled(h.busy).OnClick(func() { a.searchResources(lib, true) })
		}
		return
	}
	a.section(c, T("Search history"))
	ui.Button(c, T("Clear search history")).Disabled(h.busy || len(h.snapshot.SearchHistory) == 0).OnClick(func() { a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "clearSearchHistory"}, 0) })
	for _, entry := range h.snapshot.SearchHistory {
		ui.Row(c.Key(entry.ID)).Gap(8).Padding(6).Children(func() {
			ui.Button(c, entry.Label).Grow(1).OnClick(func() { h.query = entry.Query; a.searchResources(lib, false) })
			ui.Button(c, T("Remove")).Disabled(h.busy).OnClick(func() {
				a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "removeSearchHistory", ID: entry.ID}, 0)
			})
		})
	}
	a.section(c, T("Folders"))
	for _, folder := range h.snapshot.Folders {
		ui.Button(c.Key(folder.ID), fmt.Sprintf("%s · %d", folder.Name, len(folder.Resources))).OnClick(func() { h.tab = 1; h.folderID = folder.ID; h.folderName = folder.Name })
	}
	a.section(c, T("Recently saved"))
	a.resourceTrackList(c, lib, h.snapshot.Favorites[:min(5, len(h.snapshot.Favorites))])
}

func resourceMatches(track music.Track, query string) bool {
	return strings.Contains(strings.ToLower(track.Name), strings.ToLower(query))
}
func (a *app) resourceTrackList(c *ui.Context, lib *library, tracks []music.Track) {
	count := 0
	for _, track := range tracks {
		if resourceMatches(track, lib.resourceHub.filter) {
			a.resourceHubRow(c.Key(track.ID), lib, track)
			count++
		}
	}
	if count == 0 {
		a.empty(c, T("No matching resources"))
	}
}

func (a *app) resourceHubRow(c *ui.Context, lib *library, track music.Track) {
	h := lib.resourceHub
	ui.Column(c).Padding(12).Gap(6).Radius(10).Background(a.pal.hover).Margin(4, 0).Children(func() {
		ui.Button(c, track.Name).AlignSelf(ui.Stretch).OnClick(func() { a.openResource(track) })
		parts := []string{track.ResourceType}
		if track.ResourceSize != nil {
			parts = append(parts, resourceSize(*track.ResourceSize))
		}
		if track.ResourceSeeders != nil {
			parts = append(parts, fmt.Sprintf("%s %d", T("Seeders"), *track.ResourceSeeders))
		}
		parts = append(parts, track.ResourceSources...)
		ui.Text(c, strings.Join(parts, " · ")).FontSize(12).TextColor(a.pal.muted).MaxLines(2)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			liked := false
			for _, saved := range h.snapshot.Favorites {
				if saved.ID == track.ID {
					liked = true
				}
			}
			label := T("Favorite")
			if liked {
				label = T("Unfavorite")
			}
			ui.Button(c, label).Disabled(h.busy).OnClick(func() { a.setLikeIn(lib, &track, !liked) })
			if track.ResourceTransport != "stream" {
				ui.Button(c, T("Download locally")).OnClick(func() { a.beginResourceDownload(lib, track) })
			}
			ui.Button(c, T("Save as folder")).OnClick(func() { h.folderName = track.Name; h.folderTarget = track.ID; h.folderID = ""; h.tab = 1 })
			if h.tab == 1 && h.folderID != "" {
				ui.Button(c, T("Remove from folder")).Disabled(h.busy).OnClick(func() {
					a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "removeFromFolder", ID: h.folderID, ResourceID: track.ID}, 0)
				})
			}
		})
	})
}

func (a *app) resourceFolders(c *ui.Context, lib *library) {
	h := lib.resourceHub
	ui.TextInput(c.Key("folder-name"), &h.folderName).Placeholder(T("Folder name")).Label(T("Folder name"))
	if h.folderID == "" {
		ui.TextInput(c.Key("folder-link"), &h.folderURL).Placeholder(T("Optional magnet or media URL")).Label(T("Optional magnet or media URL"))
		ui.Button(c, T("Create folder")).Disabled(h.busy || strings.TrimSpace(h.folderName) == "").OnClick(func() {
			a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "createFolder", Name: h.folderName, URL: h.folderURL, ResourceID: h.folderTarget}, 0)
			h.folderTarget = ""
		})
	} else {
		ui.Row(c).Gap(8).Children(func() {
			ui.Button(c, T("All folders")).OnClick(func() { h.folderID = ""; h.folderName = ""; h.folderTarget = "" })
			ui.Button(c, T("Rename")).Disabled(h.busy).OnClick(func() {
				a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "renameFolder", ID: h.folderID, Name: h.folderName}, 0)
			})
			ui.Button(c, T("Delete folder")).Disabled(h.busy).OnClick(func() {
				a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "removeFolder", ID: h.folderID}, 0)
				h.folderID = ""
			})
		})
	}
	for _, folder := range h.snapshot.Folders {
		if h.folderID != "" && folder.ID != h.folderID {
			continue
		}
		if h.folderID == "" {
			if strings.Contains(strings.ToLower(folder.Name), strings.ToLower(h.filter)) {
				ui.Button(c.Key(folder.ID), fmt.Sprintf("%s · %d", folder.Name, len(folder.Resources))).Margin(8, 0).OnClick(func() { h.folderID = folder.ID; h.folderName = folder.Name })
			}
		} else {
			a.resourceTrackList(c, lib, folder.Resources)
		}
	}
}

func (a *app) resourceHistory(c *ui.Context, lib *library) {
	h := lib.resourceHub
	if i, changed := choice(c, "history-kind", T("Media type"), []string{"All", "Music", "Video"}, min(h.media, 2)); changed {
		h.media = i
	}
	ui.Button(c, T("Clear watch history")).Disabled(h.busy || len(h.snapshot.PlaybackHistory) == 0).OnClick(func() { a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "clearPlaybackHistory"}, 0) })
	day := ""
	for _, entry := range h.snapshot.PlaybackHistory {
		if !resourceMatches(entry.Track, h.filter) || h.media == 1 && entry.MediaType != "music" || h.media == 2 && entry.MediaType != "video" {
			continue
		}
		date := time.UnixMilli(entry.UpdatedAt).Local().Format("2006-01-02")
		if date != day {
			a.section(c, date)
			day = date
		}
		ui.Row(c.Key(entry.ID)).Padding(10).Gap(8).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, entry.Track.Name).MaxLines(2)
				ui.Text(c, fmt.Sprintf("%s · %s / %s", entry.MediaType, (time.Duration(entry.Position)*time.Millisecond).Round(time.Second), (time.Duration(entry.Duration)*time.Millisecond).Round(time.Second))).FontSize(12).TextColor(a.pal.muted)
			})
			ui.Button(c, T("Continue watching")).Disabled(h.busy).OnClick(func() { a.playResourceFile(lib, entry.ResourceID, entry.FileIndex, entry.Position) })
			ui.Button(c, T("Remove")).Disabled(h.busy).OnClick(func() {
				a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "removePlaybackHistory", ID: entry.ID}, 0)
			})
		})
	}
	if day == "" {
		a.empty(c, T("No playback history"))
	}
}
