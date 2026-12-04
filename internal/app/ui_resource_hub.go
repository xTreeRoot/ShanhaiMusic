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

				ui.Row(c).Gap(22).AlignItems(ui.Center).Margin(0, 0, 14, 0).Border(1, a.pal.hairline).BorderWidth(0, 0, 1, 0).Children(func() {
					for i, title := range []string{"Discover", "Folders", "Favorites", "Downloads"} {
						label := T(title)
						b := ui.ButtonBase(c.Key(title)).Padding(0, 0, 12, 0).Label(label)
						color := a.pal.muted
						if h.tab == i {
							color = a.pal.accent
							b.Border(2, color).BorderWidth(0, 0, 2, 0)
						}
						b.Children(func() { ui.Text(c, label).FontSize(14).FontWeight(600).TextColor(color) })
						b.OnClick(func() { a.resourceTab(lib, i) })
					}
					ui.Box(c).Grow(1)
					iconButton(c.Key("watch-history"), iconCalendar, 18, a.pal.muted, T("Watch history")).OnClick(func() { a.resourceTab(lib, 4) })
					iconButton(c.Key("new-folder"), iconPlus, 18, a.pal.muted, T("Create folder")).OnClick(func() { a.resourceFolderEditor(lib, nil, nil) })
				})
				if h.tab != 1 && h.tab != 3 {
					a.resourceSearchBar(c, lib)
				}
				if h.busy {
					ui.Spinner(c)
				}
				if h.err != "" {
					ui.Text(c, h.err).TextColor(a.pal.accent).MaxLines(4)
				}
				switch h.tab {
				case 0:
					a.resourceDiscover(c, lib)
				case 1:
					a.resourceFolders(c, lib)
				case 2:
					a.resourceTrackList(c, lib, h.snapshot.Favorites)
				case 3:
					a.resourceDownloads(c, lib)
				case 4:
					a.resourceHistory(c, lib)
				}
			})
		})
		if h.selected != "" && width >= 1180 {
			top, bottom := a.insets(c)
			ui.Scroll(c.Key("resource-detail")).Width(350).Shrink(0).Border(1, a.pal.hairline).BorderWidth(0, 0, 0, 1).Padding(top+pageGap, 20, bottom+32, 20).ScrollbarInsets(top, 0, bottom, 0).Children(func() { a.resourceHubDetails(c, lib) })
		}
	})
	if width < 1180 {
		open := h.selected != ""
		ui.DialogBase(c.Key("resource-detail-dialog"), &open, func(backdrop, panel ui.Element) {
			backdrop.Background(ui.RGBA(0, 0, 0, .3))
			panel.Width(min(float32(520), width-40)).MaxHeight(650).Padding(22).Radius(18).Background(a.pal.bg)
			ui.Scroll(c).Children(func() { a.resourceHubDetails(c, lib) })
		})
		if !open {
			h.selected = ""
		}
	}
	a.resourceDialogs(c, lib)
	a.resourceRemoveDialog(c, lib)
}

func (a *app) resourceTab(lib *library, tab int) {
	h := lib.resourceHub
	h.tab, h.filter, h.media, h.selected = tab, "", 0, ""
	if tab == 0 {
		h.result = nil
	}
	action := "snapshot"
	if tab == 3 {
		action = "downloads"
	}
	a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: action}, 0)
}

func (a *app) resourceSearchBar(c *ui.Context, lib *library) {
	h := lib.resourceHub
	ui.Row(c).Padding(8).Gap(10).Radius(10).Background(ui.Transparent).Border(1, a.pal.hairline).AlignItems(ui.Center).Margin(0, 0, 10, 0).Children(func() {
		ui.Icon(c, iconSearch).Size(18, 18).TextColor(a.pal.muted)
		if h.tab == 0 {
			ui.TextInput(c.Key("resource-query"), &h.query).BorderWidth(0).Background(ui.Transparent).Grow(1).MinWidth(0).Placeholder(T("Keyword, magnet or HTTPS media URL")).Label(T("Search resources")).OnSubmit(func() { a.searchResources(lib, false) })
			if h.query != "" {
				iconButton(c.Key("clear-search"), iconX, 16, a.pal.muted, T("Clear search")).OnClick(func() { a.clearResourceSearch(lib) })
			}
			ui.PrimaryButton(c, T("Search")).Disabled(h.busy).OnClick(func() { a.searchResources(lib, false) })
		} else {
			scope := []string{"", "Search folder files", "Search favorites", "Search downloads", "Search watch history"}[h.tab]
			ui.TextInput(c.Key("library-filter"), &h.filter).BorderWidth(0).Background(ui.Transparent).Grow(1).MinWidth(0).Placeholder(T(scope)).Label(T(scope))
			if h.filter != "" {
				iconButton(c.Key("clear-filter"), iconX, 16, a.pal.muted, T("Clear filter")).OnClick(func() { a.clearResourceSearch(lib) })
			}
			iconButton(c, iconRepeat, 18, a.pal.muted, T("Refresh")).Disabled(h.busy).OnClick(func() {
				if h.tab == 1 {
					for _, f := range h.snapshot.Folders {
						if f.ID == h.folderID {
							a.openResourceFolder(lib, f)
							return
						}
					}
				}
				action := "snapshot"
				if h.tab == 3 {
					action = "downloads"
				}
				a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: action}, 0)
			})
		}
	})
}

func (a *app) resourceTypeFilters(c *ui.Context, lib *library, search bool) {
	h := lib.resourceHub
	ui.Row(c).Gap(6).Wrap().Margin(8, 0).Children(func() {
		labels := []string{"All", "Music", "Video", "Mixed", "Other"}
		if h.tab == 4 {
			labels = labels[:3]
		}
		if h.tab == 1 {
			labels[3] = "Image"
		}
		for i, label := range labels {
			bg, fg := ui.Transparent, a.pal.muted
			if h.media == i {
				bg, fg = ui.Transparent, a.pal.accent
			}
			pillButton(c.Key(label), nil, T(label), bg, fg).Border(1, a.pal.hairline).OnClick(func() {
				h.media = i
				if search {
					a.searchResources(lib, false)
				}
			})
		}
	})
}

func (a *app) resourceDiscover(c *ui.Context, lib *library) {
	h := lib.resourceHub
	if h.result != nil {
		a.resourceTypeFilters(c, lib, true)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if i, changed := choice(c, "resource-sort", T("Sort"), []string{"Seeders", "Size", "Name"}, h.sort); changed {
				h.sort = i
				a.searchResources(lib, false)
			}
			sources := []string{"all"}
			for _, s := range h.result.ResourceSources {
				sources = append(sources, s.Name)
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
		for _, warning := range h.result.Warnings {
			ui.Text(c, warning).FontSize(12).TextColor(a.pal.muted).MaxLines(3)
		}
		ui.Text(c, fmt.Sprintf("%d / %d", len(h.result.Tracks), h.result.Total)).FontSize(12).TextColor(a.pal.muted).Margin(10, 0)
		a.resourceTrackList(c, lib, h.result.Tracks)
		if h.result.More && !h.busy && len(h.result.Tracks) > 0 {
			count := len(h.result.Tracks)
			if a.pageScroll.Y > 0 && a.pageScroll.MaxY-a.pageScroll.Y <= 100 {
				if h.nextPageOffset != count {
					h.nextPageOffset = count
					a.searchResources(lib, true)
				}
			} else if h.nextPageOffset == count {
				h.nextPageOffset = 0
			}
		}
		return
	}
	ui.Row(c).Gap(8).Wrap().Margin(0, 0, 16, 0).Children(func() {
		ui.Text(c, T("Search history")).FontSize(12).TextColor(a.pal.muted)
		for _, entry := range h.snapshot.SearchHistory[:min(3, len(h.snapshot.SearchHistory))] {
			label := entry.Label
			if len([]rune(label)) > 24 {
				label = string([]rune(label)[:24]) + "…"
			}
			pillButton(c.Key(entry.ID), nil, label, ui.Transparent, a.pal.muted).OnClick(func() { h.query = entry.Query; a.searchResources(lib, false) })
		}
		iconButton(c, iconMore, 18, a.pal.muted, T("Manage search history")).OnClick(func() { h.historyEditor = true })
	})
	if len(h.snapshot.PlaybackHistory) > 0 {
		a.resourceSection(c, T("Continue watching"), T("Watch history"), func() { a.resourceTab(lib, 4) })
		a.resourceHistoryRow(c, lib, h.snapshot.PlaybackHistory[0], false)
	}
	a.resourceSection(c, T("My folders"), T("All folders"), func() { a.resourceTab(lib, 1); h.folderID = "" })
	a.resourceFolderTiles(c, lib, h.snapshot.Folders[:min(3, len(h.snapshot.Folders))])
	a.resourceSection(c, T("Recently saved"), T("All favorites"), func() { a.resourceTab(lib, 2) })
	a.resourceTrackList(c, lib, h.snapshot.Favorites[:min(2, len(h.snapshot.Favorites))])
}

func (a *app) resourceSection(c *ui.Context, title, action string, click func()) {
	ui.Row(c).AlignItems(ui.Center).Margin(20, 0, 10, 0).Children(func() {
		ui.Text(c, title).FontSize(15).FontWeight(650).Grow(1)
		ui.ButtonBase(c).Label(action).OnClick(click).Children(func() { ui.Text(c, action).FontSize(12).TextColor(a.pal.muted) })
	})
}

func resourceMatches(track music.Track, query string) bool {
	return strings.Contains(strings.ToLower(track.Name), strings.ToLower(strings.TrimSpace(query)))
}
func resourceTypeMatches(kind string, media int) bool {
	return media == 0 || kind == []string{"", "music", "video", "mixed", "other"}[media]
}
func (a *app) resourceTrackList(c *ui.Context, lib *library, tracks []music.Track) {
	h, count := lib.resourceHub, 0
	for _, track := range tracks {
		if data := lib.resources[track.ID]; data != nil {
			track = resourceMetadataTrack(track, data.state)
		}
		if resourceMatches(track, h.filter) && resourceTypeMatches(track.ResourceType, h.media) {
			a.resourceHubRow(c.Key(track.ID), lib, track)
			count++
		}
	}
	if count == 0 {
		a.empty(c, T("No matching resources"))
		if h.tab == 2 && strings.TrimSpace(h.filter) != "" {
			ui.Button(c, T("Search this on the web")).OnClick(func() { h.query = h.filter; h.filter = ""; h.media = 0; h.tab = 0; a.searchResources(lib, false) })
		}
	}
}

func resourceIcon(kind string) *ui.SVG {
	switch kind {
	case "music":
		return iconNote
	case "video":
		return iconMV
	case "image":
		return iconAlbum
	default:
		return iconFolder
	}
}
func resourceKind(kind string) string {
	switch kind {
	case "music":
		return T("Music")
	case "video":
		return T("Video")
	case "mixed":
		return T("Mixed")
	case "image":
		return T("Image")
	case "book":
		return T("Books")
	case "text":
		return T("Text file")
	default:
		return T("Other")
	}
}
func (a *app) resourceHubRow(c *ui.Context, lib *library, track music.Track) {
	h := lib.resourceHub
	ui.Row(c).Padding(12, 0).Gap(12).AlignItems(ui.Center).Border(1, a.pal.hairline).BorderWidth(0, 0, 1, 0).Children(func() {
		ui.ButtonBase(c.Key("open")).Grow(1).MinWidth(0).Label(track.Name).OnClick(func() { a.openResource(track) }).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Grow(1).Children(func() {
				ui.Box(c).Size(36, 40).Center().Children(func() { ui.Icon(c, resourceIcon(track.ResourceType)).Size(21, 21).TextColor(a.pal.muted) })
				ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
					ui.Text(c, track.Name).FontSize(14).FontWeight(600).MaxLines(2)
					parts := []string{resourceKind(track.ResourceType)}
					if track.ResourceSize != nil {
						parts = append(parts, resourceSize(*track.ResourceSize))
					}
					if track.ResourceSeeders != nil {
						parts = append(parts, fmt.Sprintf("%s %d", T("Seeders"), *track.ResourceSeeders))
					}
					parts = append(parts, track.ResourceSources...)
					ui.Text(c, strings.Join(parts, " · ")).FontSize(11).TextColor(a.pal.muted).MaxLines(2)
					if track.Description != "" {
						ui.Text(c, track.Description).FontSize(11).TextColor(a.pal.muted).MaxLines(2)
					}
				})
			})
		})
		liked := false
		for _, saved := range h.snapshot.Favorites {
			if saved.ID == track.ID {
				liked = true
			}
		}
		icon, label, color := iconHeart, T("Favorite"), a.pal.muted
		if liked {
			icon, label, color = iconHeartFill, T("Unfavorite"), a.pal.accent
		}
		iconButton(c.Key("favorite"), icon, 18, color, label).Disabled(h.busy).OnClick(func() { a.setLikeIn(lib, &track, !liked) })
		if track.ResourceParentID != "" {
			pillButton(c, resourceIcon(track.ResourceType), T("View file"), ui.Transparent, a.pal.accent).OnClick(func() { a.openResource(track) })
		} else if track.ResourceTransport == "stream" {
			pillButton(c, iconPlay, T("Play"), ui.Transparent, a.pal.accent).Disabled(h.busy).OnClick(func() { a.playResourceFile(lib, track.ID, 0, 0) })
		} else {
			pillButton(c, iconDown, T("Download locally"), ui.Transparent, a.pal.accent).OnClick(func() { a.beginResourceDownload(lib, track) })
		}
	})
}

func (a *app) resourceHistory(c *ui.Context, lib *library) {
	h := lib.resourceHub
	ui.Row(c).Gap(8).Margin(8, 0).Children(func() {
		ui.Button(c, T("Clear watch history")).Disabled(h.busy || len(h.snapshot.PlaybackHistory) == 0).OnClick(func() { a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "clearPlaybackHistory"}, 0) })
	})
	a.resourceTypeFilters(c, lib, false)
	day := ""
	for _, entry := range h.snapshot.PlaybackHistory {
		if !resourceMatches(entry.Track, h.filter) || !resourceTypeMatches(entry.MediaType, h.media) {
			continue
		}
		date := time.UnixMilli(entry.UpdatedAt).Local().Format("2006-01-02")
		if date != day {
			a.section(c, date)
			day = date
		}
		a.resourceHistoryRow(c.Key(entry.ID), lib, entry, true)
	}
	if day == "" {
		a.empty(c, T("No playback history"))
	}
}

func (a *app) resourceHistoryRow(c *ui.Context, lib *library, entry music.ResourcePlayback, remove bool) {
	ui.Row(c).Padding(12, 0).Gap(12).Border(1, a.pal.hairline).BorderWidth(1, 0, 1, 0).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, resourceIcon(entry.MediaType)).Size(24, 24).TextColor(a.pal.accent)
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			ui.Text(c, entry.Track.Name).FontSize(14).FontWeight(600).MaxLines(2)
			ui.Text(c, resourceKind(entry.MediaType)+" · "+clock(time.Duration(entry.Position)*time.Millisecond)+" / "+clock(time.Duration(entry.Duration)*time.Millisecond)).FontSize(11).TextColor(a.pal.muted)
			if entry.Duration > 0 {
				ui.Progress(c, min(1, float64(entry.Position)/float64(entry.Duration))).Height(3)
			}
		})
		label := T("Continue watching")
		if resourceResume(entry) == 0 {
			label = T("Play again")
		}
		pillButton(c, iconPlay, label, a.pal.bg, a.pal.text).Border(1, a.pal.hairline).Disabled(lib.resourceHub.busy).OnClick(func() { a.playResourceFile(lib, entry.ResourceID, entry.FileIndex, resourceResume(entry)) })
		if remove {
			iconButton(c, iconX, 16, a.pal.muted, T("Remove")).Disabled(lib.resourceHub.busy).OnClick(func() {
				a.resourceLibraryAction(lib, music.ResourceLibraryRequest{Action: "removePlaybackHistory", ID: entry.ID}, 0)
			})
		}
	})
}
