package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/fusion"
	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

type fusionPanel struct {
	entryChoices                []fusion.Track
	checkedTracks               map[fusion.Ref]bool
	pending                     bool
	doc                         *fusion.Library
	busy                        bool
	job                         uint64
	message                     string
	filter, kind                string
	detailRoute                 route
	dialog                      bool
	mode, title, target, source string
	choices                     []fusion.Link
	checked                     map[fusion.Ref]bool
	selected                    []fusion.Ref
	tracks                      []fusion.Track
	artwork                     map[fusion.Ref]string
}

func (a *app) refreshFusion() {
	if a.edge.service != nil {
		a.runFusion(fusion.Request{Operation: "list"}, func(fusion.Result) { a.refreshFusionArtwork() })
	}
}

func (a *app) fusionPage(c *ui.Context) {
	a.scrollPage(c, func() {
		s := &a.fusion
		if a.route.id != "" && s.doc != nil {
			if a.route.query != "" {
				for _, link := range s.doc.Links {
					if link.Source == a.route.query && link.ID == a.route.id {
						a.libraryBanner(c, link.Title, Tf("%d items", link.Count)+" · "+link.Source, link.Artwork, func() {
							a.libraryLinkMenu(c, link.Ref)
						})
						a.libraryItemHeading(c)
						a.empty(c, T("Source unavailable"))
						return
					}
				}
			}
			if list := s.doc.Find(a.route.id); list != nil {
				a.fusionDetail(c, list)
				return
			}
		}
		p := a.pal
		var localLists []music.Playlist
		if a.local != nil {
			localLists, _ = a.local.Playlists()
		}
		a.fusionShelf(c.Key("local"), T("Local Playlists"), "", nil, nil, func() {
			for _, list := range localLists {
				a.fusionCard(c.Key(list.ID), list.Name, list.ImageURL, i18n.Songs(list.TrackCount), func() {
					a.open(route{page: pagePlaylist, src: "local", id: list.ID, fromLibrary: true})
				})
			}
		})
		if s.message != "" {
			ui.Text(c.Key("message"), s.message).TextColor(p.muted)
		} else if s.pending {
			ui.Text(c.Key("pending"), T("Playlist changes pending sync")).TextColor(p.muted)
		}
		a.fusionShelf(c.Key("fusion"), T("Fusion Playlists"), T("New Fusion Playlist"), iconPlus, func() {
			a.openFusionName("create", "", "", nil)
		}, func() {
			if s.doc == nil {
				return
			}
			for _, list := range s.doc.Playlists {
				a.fusionCard(c.Key(list.ID), list.Title, list.Artwork, fusionCount(len(list.Tracks), fusionVideoCount(list.Tracks)), func() {
					a.open(route{page: pageFusion, id: list.ID})
				})
			}
		})
		a.fusionShelf(c.Key("platform"), T("Platform Playlists"), T("Add Platform Playlists"), iconPlug, a.openFusionPlatform, func() {
			if s.doc == nil {
				return
			}
			current := a.fusionPlatformFilter()
			for _, link := range s.doc.Links {
				if current != "" && current != link.Source {
					continue
				}
				_, name := a.fusionSourceName(link.Source)
				if link.Count > 0 {
					name += " · " + Tf("%d items", link.Count)
				}
				artwork := link.Artwork
				if current := s.artwork[link.Ref]; current != "" {
					artwork = current
				}
				a.fusionCard(c.Key(link.Source+"/"+link.ID), link.Title, artwork, name, func() {
					if a.libOf(link.Source) == nil {
						a.open(route{page: pageFusion, id: link.ID, query: link.Source})
						return
					}
					a.open(route{page: pagePlaylist, src: link.Source, id: link.ID, fromLibrary: true})
				}).ContextMenu(func(m *ui.Menu) {
					if m.Item(T("Remove from Library")).Chosen() {
						a.runFusion(fusion.Request{Operation: "unlink", Lists: []fusion.Ref{link.Ref}}, func(fusion.Result) {
							a.toast = T("Removed from Library")
						})
					}
				})
			}
		})
	})
}

func (a *app) fusionShelf(c *ui.Context, title, label string, symbol *ui.SVG, action func(), cards func()) {
	ui.Column(c).Gap(8).Margin(0, 0, 24, 0).Children(func() {
		ui.Row(c).MinHeight(32).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(19).Bold().Grow(1)
			if action != nil {
				iconButton(c.Key("action"), symbol, 17, a.pal.text, label).
					Border(1, a.pal.hairline).Tooltip(label).OnClick(action)
			}
		})
		if title == T("Platform Playlists") {
			if a.fusion.doc == nil || len(a.fusion.doc.Links) == 0 {
				ui.Text(c, T("No platform playlists")).FontSize(12).TextColor(a.pal.muted)
				return
			}
			a.fusionFilter(c)
		}
		ui.Grid(c).Columns(a.columns(c, 175)).GapX(12).GapY(12).Children(cards)
	})
}

func (a *app) fusionFilter(c *ui.Context) {
	seen := map[string]bool{}
	ui.Row(c).Gap(6).Wrap().Children(func() {
		current := a.fusionPlatformFilter()
		a.libraryFilter(c.Key("all"), T("All"), current == "", func() { a.fusion.filter = "" })
		for _, link := range a.fusion.doc.Links {
			if seen[link.Source] {
				continue
			}
			seen[link.Source] = true
			_, name := a.fusionSourceName(link.Source)
			a.libraryFilter(c.Key(link.Source), name, current == link.Source, func() { a.fusion.filter = link.Source })
		}
	})
}

func (a *app) fusionPlatformFilter() string {
	for _, link := range a.fusion.doc.Links {
		if link.Source == a.fusion.filter {
			return link.Source
		}
	}
	return ""
}

func (a *app) libraryFilter(c *ui.Context, label string, selected bool, pick func()) {
	p := a.pal
	button := ui.ButtonBase(c).Label(label).Radius(999).MinHeight(28).Padding(2, 10)
	color := p.muted
	if selected {
		button.Background(p.accent.Alpha(0.12))
		color = p.accent
	} else if button.Hovered() {
		button.Background(p.hover)
	}
	button.Children(func() { ui.Text(c, label).TextColor(color).FontSize(12).FontWeight(600) })
	button.OnClick(pick)
}

func (a *app) fusionCard(c *ui.Context, title, cover, subtitle string, open func()) ui.Element {
	p := a.pal
	button := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Justify(ui.Start).Radius(10).Border(1, p.hairline).Clip().Label(title)
	if button.Hovered() {
		button.Background(p.hover)
	}
	button.Children(func() {
		ui.Box(c).AspectRatio(2.06).Background(p.hover.Over(p.bg)).Children(func() {
			if cover != "" {
				a.coverFill(c, cover, 400, 0)
			} else {
				ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Children(func() {
					ui.Icon(c, iconPlaylist).Size(25, 25).TextColor(p.muted)
				})
			}
		})
		ui.Column(c).Padding(8, 10, 9, 10).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(14).Bold().SingleLine()
			ui.Text(c, subtitle).FontSize(12).TextColor(p.muted).SingleLine()
		})
	})
	button.OnClick(open)
	return button
}

func (a *app) fusionSourceName(id string) (*library, string) {
	if lib := a.libOf(id); lib != nil {
		return lib, lib.name()
	}
	return nil, id
}

func fusionVideoCount(tracks []fusion.Track) int {
	count := 0
	for _, track := range tracks {
		if track.Kind == "video" {
			count++
		}
	}
	return count
}

func fusionCount(total, videos int) string {
	if videos == 0 {
		return i18n.Songs(total)
	}
	if videos == total {
		return Tf("%d videos", videos)
	}
	return i18n.Songs(total-videos) + " · " + Tf("%d videos", videos)
}

func libraryCoverButton(c *ui.Context, symbol *ui.SVG, label string, primary bool) ui.Element {
	button := ui.ButtonBase(c).Size(38, 38).Radius(999).Center().Label(label).Tooltip(label)
	fill, ink := white.Alpha(0.15), white
	if primary {
		fill, ink = ui.Hex("#fff8ef"), ui.Hex("#342329")
	}
	if button.Hovered() {
		fill = white.Alpha(0.28)
		if primary {
			fill = white
		}
	}
	button.Background(fill).Children(func() {
		ui.Icon(c, symbol).Size(17, 17).TextColor(ink)
	})
	return button
}

func (a *app) libraryBanner(c *ui.Context, title, subtitle, artwork string, actions func()) {
	const radius = 13
	ui.Box(c).Height(232).Radius(radius).Clip().Background(ui.Hex("#3c2b31")).Children(func() {
		if artwork != "" {
			a.coverFill(c.Key("artwork"), artwork, 600, radius)
		}
		from, to := ui.Hex("#35212e"), ui.Hex("#a16968")
		if artwork != "" {
			from, to = ui.Hex("#2d2328"), ui.RGBA(51, 38, 37, 0.12)
		}
		ui.Box(c.Key("shade")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).PassThrough().
			LinearGradient(ui.LinearGradient{Angle: 90, From: from, To: to})
		ui.Column(c.Key("info")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Justify(ui.End).AlignItems(ui.Start).Padding(22, 26).Gap(6).Children(func() {
			ui.Text(c, title).FontSize(40).FontWeight(800).LetterSpacing(-0.7).MaxLines(2).TextColor(white)
			ui.Text(c, subtitle).FontSize(13).TextColor(white.Alpha(0.84))
			if actions != nil {
				ui.Row(c).Gap(8).Margin(9, 0, 0, 0).AlignItems(ui.Center).Children(actions)
			}
		})
	})
}

func (a *app) libraryItemHeading(c *ui.Context) string {
	if a.fusion.detailRoute != a.route {
		a.fusion.detailRoute, a.fusion.kind = a.route, ""
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(16, 0, 6, 0).Children(func() {
		ui.Text(c, T("Playlist Items")).FontSize(18).Bold().Grow(1)
		for _, option := range []struct{ kind, label string }{{"", "All"}, {"audio", "Songs"}, {"video", "Videos"}} {
			a.libraryFilter(c.Key(option.kind), T(option.label), a.fusion.kind == option.kind, func() {
				a.fusion.kind = option.kind
				a.trackList = ui.ListState{}
			})
		}
	})
	return a.fusion.kind
}

func (a *app) librarySourceHeader(c *ui.Context, list *music.Playlist) {
	lib, p := a.library, a.pal
	note := lib.name()
	local := lib.id == "local"
	if local {
		note = T("Local Files")
	}
	videos := 0
	for _, track := range list.Tracks {
		if track.ResourceType == "video" {
			videos++
		}
	}
	a.libraryBanner(c, list.Name, fusionCount(max(list.TrackCount, len(list.Tracks)), videos)+" · "+note, list.ImageURL, func() {
		if local {
			a.playButtons(c, list.Tracks)
			if mine := a.editable(list.ID); mine != nil {
				libraryCoverButton(c.Key("list-actions"), iconMore, T("More"), false).Menu(func(m *ui.Menu) {
					a.playlistMenu(m, mine)
				})
			}
		} else {
			a.playButtons(c, list.Tracks)
			a.libraryLinkMenu(c, fusion.Ref{Source: lib.id, ID: list.ID})
		}
	})
	a.libraryItemHeading(c)
	if len(list.Tracks) == 0 && !list.More {
		ui.Text(c, T("No playlist items")).FontSize(13).TextColor(p.muted).Padding(12, 0)
	}
}

func (a *app) libraryLinkMenu(c *ui.Context, ref fusion.Ref) {
	libraryCoverButton(c.Key("list-actions"), iconMore, T("More"), false).Menu(func(m *ui.Menu) {
		if m.Item(T("Remove from Library")).Chosen() {
			opened := a.route
			a.runFusion(fusion.Request{Operation: "unlink", Lists: []fusion.Ref{ref}}, func(fusion.Result) {
				a.toast = T("Removed from Library")
				if a.route == opened {
					a.back()
				}
			})
		}
	})
}

func (a *app) fusionDetail(c *ui.Context, list *fusion.Playlist) {
	p := a.pal
	a.libraryBanner(c, list.Title, fusionCount(len(list.Tracks), fusionVideoCount(list.Tracks))+" · "+T("Fusion Playlist"), list.Artwork, func() {
		libraryCoverButton(c.Key("append"), iconPlus, T("Add Tracks"), true).OnClick(func() {
			s := &a.fusion
			a.openFusionPlatform()
			s.target = list.ID
		})
		libraryCoverButton(c.Key("actions"), iconMore, T("More"), false).Menu(func(m *ui.Menu) {
			if m.Item(T("Rename")).Chosen() {
				a.openFusionName("rename", list.ID, list.Title, nil)
			}
		})
	})
	kind := a.libraryItemHeading(c)
	if a.fusion.message != "" {
		ui.Text(c, a.fusion.message).TextColor(p.muted)
	}
	device := ""
	if a.edge.service != nil {
		device = a.edge.service.FusionDevice()
	}
	entries := make([]fusion.Track, 0, len(list.Tracks))
	tracks := make([]music.Track, 0, len(list.Tracks))
	for _, track := range list.Tracks {
		if kind != "" && (track.Kind == "video") != (kind == "video") {
			continue
		}
		lib, _ := a.fusionSourceName(track.Source)
		actual := music.Track{Source: track.Source, ID: track.ID, Name: track.Title, Duration: track.Duration,
			Artists: []music.Artist{{Name: track.Artist}}, Album: music.Album{ImageURL: track.Artwork}, Unavailable: lib == nil}
		if track.Kind == "video" {
			actual.ResourceType = "video"
		}
		if track.Device != "" {
			actual.Unavailable = true
			if track.Device == device && a.local != nil {
				if resolved, found := a.local.TrackByID(track.ID); found {
					actual = resolved
				}
			}
		}
		entries = append(entries, track)
		tracks = append(tracks, actual)
	}
	ui.Row(c.Key("song-actions")).Gap(10).Margin(0, 0, 8, 0).Children(func() { a.playButtons(c, tracks) })
	a.cacheProgress(c)
	if len(entries) == 0 {
		a.empty(c, T("No playlist items"))
		return
	}
	ui.Row(c.Key("item-columns")).Gap(10).AlignItems(ui.Center).MinHeight(29).
		BorderWidth(0, 0, 1, 0).BorderColor(p.hairline).Children(func() {
		ui.Text(c, T("Title")).Grow(1).FontSize(11).TextColor(p.muted)
		ui.Text(c, T("Source")).Width(105).FontSize(11).TextColor(p.muted)
		ui.Text(c, T("Playback Status")).Width(125).FontSize(11).TextColor(p.muted)
		ui.Box(c).Width(32)
	})
	for i, track := range entries {
		actual := tracks[i]
		lib, source := a.fusionSourceName(track.Source)
		status := T("Available through plugin")
		switch {
		case track.Device != "" && track.Device != device:
			status = T("Source device file")
		case actual.Unavailable:
			status = T("Source unavailable")
		case track.Device != "":
			status = T("Local Files")
		case lib != nil && lib.needsSignIn && lib.signedOut():
			status = T("Sign In")
		}
		ui.Row(c.Key(track.Source+"/"+track.Device+"/"+track.ID)).AlignItems(ui.Center).Gap(10).MinHeight(52).
			BorderWidth(0, 0, 1, 0).BorderColor(p.hairline).Children(func() {
			button := ui.ButtonBase(c.Key("play")).Label(track.Title).Grow(1).Shrink(1).MinWidth(0).
				Justify(ui.Start).Gap(10).AlignItems(ui.Center).Disabled(actual.Unavailable).Radius(7)
			if button.Hovered() && !actual.Unavailable {
				button.Background(p.hover)
			}
			button.Children(func() {
				ui.Box(c).Size(38, 38).Shrink(0).Radius(6).Background(p.hover.Over(p.bg)).Children(func() {
					if track.Artwork == "" {
						ui.Row(c).Fill().Center().Children(func() { ui.Icon(c, iconPlaylist).Size(16, 16).TextColor(p.muted) })
					} else {
						a.coverFill(c, track.Artwork, 96, 6)
					}
				})
				ui.Column(c).MinWidth(0).Shrink(1).Gap(2).Children(func() {
					ui.Text(c, track.Title).FontSize(13).FontWeight(600).SingleLine()
					if track.Artist != "" {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, track.Artist).FontSize(11).TextColor(p.muted).SingleLine().Shrink(1)
							if a.cacheIndex.Has(actual.Source, actual.ID) {
								ui.Text(c, T("Cached")).FontSize(10).TextColor(p.accent).Shrink(0)
							}
						})
					}
				})
			})
			button.OnClick(func() {
				if track.Kind == "video" && lib != nil {
					a.choosePlaybackMode(playbackVideo)
				} else {
					a.choosePlaybackMode(playbackMusic)
				}
				a.pl.PlayTrack(tracks, i)
			})
			ui.Text(c, source).Width(105).FontSize(12).TextColor(p.muted).SingleLine()
			statusColor := p.muted
			if !p.dark {
				statusColor = ui.Hex("#28624d")
				if actual.Unavailable || status == T("Sign In") {
					statusColor = ui.Hex("#855a1f")
				}
			}
			ui.Text(c, status).Width(125).FontSize(12).TextColor(statusColor).SingleLine()
			label := Tf("Actions for %s", track.Title)
			iconButton(c.Key("item-actions"), iconMore, 16, p.muted, label).
				Tooltip(label).Menu(func(m *ui.Menu) {
				if track.Device != "" && track.Device == device && !actual.Unavailable {
					label := T("Sync File to Service")
					if track.Media != nil {
						label = T("Service File")
					}
					if m.Item(label).Disabled(a.fusion.busy || a.fusion.pending || track.Media != nil).Chosen() {
						a.runFusion(fusion.Request{Operation: "share", Tracks: []fusion.Track{track}}, func(fusion.Result) {
							a.toast = T("File Synced to Service")
						})
					}
				}
				if m.Item(T("Remove")).Chosen() {
					a.runFusion(fusion.Request{Operation: "remove", Playlist: list.ID, Tracks: []fusion.Track{track}}, func(fusion.Result) {
						a.toast = T("Removed from Playlist")
					})
				}
			})
		})
	}
}

func (a *app) openFusionName(mode, target, title string, tracks []fusion.Track) {
	if a.edge.service == nil {
		a.openEdgeSettings()
		return
	}
	s := &a.fusion
	s.mode, s.target, s.title, s.tracks, s.selected, s.dialog = mode, target, title, tracks, nil, true
}

func (a *app) openFusionPlatform() {
	if a.edge.service == nil {
		a.openEdgeSettings()
		return
	}
	s := &a.fusion
	s.mode, s.source, s.choices, s.checked, s.selected, s.dialog, s.target = "platform", "", nil, map[fusion.Ref]bool{}, nil, true, ""
}

func (a *app) fusionAddTrack(track music.Track) {
	if a.edge.service == nil {
		a.openEdgeSettings()
		return
	}
	if track.Source == "" {
		track.Source = a.library.id
	}
	s := &a.fusion
	s.mode, s.tracks, s.dialog = "target", []fusion.Track{portableTrack(track.Source, "", track)}, true
	if s.doc == nil {
		a.refreshFusion()
	}
}

func (a *app) fusionDialog(c *ui.Context) {
	s, p := &a.fusion, a.pal
	ui.DialogBase(c.Key("fusion-dialog"), &s.dialog, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(480).Padding(20).Radius(14).Gap(12).Background(p.bg).Border(1, p.hairline)
		switch s.mode {
		case "platform":
			a.fusionPlatformPicker(c)
		case "items":
			a.fusionItemPicker(c)
		case "target":
			ui.Text(c, T("Add to Fusion Playlist")).Bold().FontSize(17)
			if s.doc != nil {
				ui.Scroll(c.Key("targets")).MaxHeight(330).Gap(4).Children(func() {
					for _, list := range s.doc.Playlists {
						ui.Button(c.Key(list.ID), list.Title).Disabled(s.busy).OnClick(func() {
							a.fusionSubmit(fusion.Request{Operation: "append", Playlist: list.ID, Tracks: s.tracks})
						})
					}
				})
			}
			ui.Button(c.Key("new"), T("New Fusion Playlist")).Disabled(s.busy).OnClick(func() {
				a.openFusionName("create", "", "", s.tracks)
			})
		default:
			title := T("New Fusion Playlist")
			if s.mode == "rename" {
				title = T("Rename Playlist")
			}
			if s.mode == "merge" {
				title = T("Merge Platform Playlists")
			}
			ui.Text(c, title).Bold().FontSize(17)
			ui.TextInput(c.Key("title"), &s.title).Label(T("Playlist Name")).Placeholder(T("Playlist Name")).AutoFocus()
			ui.PrimaryButton(c.Key("save"), T("Save")).Disabled(s.busy || strings.TrimSpace(s.title) == "").OnClick(func() {
				a.fusionSubmit(fusion.Request{Operation: s.mode, Title: s.title, Playlist: s.target, Lists: s.selected, Tracks: s.tracks})
			})
		}
		if s.message != "" {
			ui.Text(c, s.message).TextColor(p.muted)
		}
		ui.Button(c.Key("cancel"), T("Cancel")).Disabled(s.busy).OnClick(func() { s.dialog = false })
	})
}

func (a *app) fusionPlatformPicker(c *ui.Context) {
	s := &a.fusion
	title := T("Add Platform Playlists")
	if s.target != "" {
		title = T("Add Tracks")
	}
	ui.Text(c, title).Bold().FontSize(17)
	ui.Row(c).Gap(6).Wrap().Children(func() {
		for _, lib := range a.libs {
			if lib.src == a.local || !lib.can("playlists") {
				continue
			}
			ui.Button(c.Key(lib.id), lib.name()).Disabled(s.busy).OnClick(func() {
				s.source, s.choices = lib.id, nil
				a.runFusion(fusion.Request{Operation: "choices", Source: lib.id}, func(reply fusion.Result) { s.choices = reply.Choices })
			})
		}
	})
	ui.Scroll(c.Key("platform-options")).MaxHeight(330).Gap(4).Children(func() {
		for _, item := range s.choices {
			checked := s.checked[item.Ref]
			ui.Checkbox(c.Key(item.ID), &checked, item.Title).OnChange(func() {
				s.checked[item.Ref] = checked
				if checked {
					s.selected = append(s.selected, item.Ref)
				} else {
					for i, ref := range s.selected {
						if ref == item.Ref {
							s.selected = append(s.selected[:i], s.selected[i+1:]...)
							break
						}
					}
				}
			})
		}
	})
	ui.Row(c).Gap(8).Children(func() {
		if s.target != "" {
			ui.PrimaryButton(c.Key("append-selected"), T("Add Tracks")).Disabled(len(s.selected) == 0 || s.busy).OnClick(func() {
				a.fusionSubmit(fusion.Request{Operation: "append", Playlist: s.target, Lists: s.selected})
			})
			return
		}
		ui.Button(c.Key("link"), T("Add Separately")).Disabled(len(s.selected) == 0 || s.busy).OnClick(func() {
			a.fusionSubmit(fusion.Request{Operation: "link", Lists: s.selected})
		})
		ui.PrimaryButton(c.Key("merge"), T("Merge into One Playlist")).Disabled(len(s.selected) < 2 || s.busy).OnClick(func() {
			s.mode, s.title, s.tracks = "merge", "", nil
		})
	})
}

func (a *app) fusionItemPicker(c *ui.Context) {
	s := &a.fusion
	ui.Text(c, T("Add Tracks")).Bold().FontSize(17)
	ui.Scroll(c.Key("source-playlists")).MaxHeight(160).Gap(4).Children(func() {
		open := func(ref fusion.Ref, title string) {
			ui.Button(c.Key(ref.Source+"/"+ref.ID), title).Disabled(s.busy).OnClick(func() {
				a.runFusion(fusion.Request{Operation: "items", Lists: []fusion.Ref{ref}}, func(reply fusion.Result) {
					s.entryChoices = reply.Tracks
				})
			})
		}
		if a.local != nil {
			local, _ := a.local.Playlists()
			for _, list := range local {
				open(fusion.Ref{ID: list.ID, Source: "local"}, list.Name)
			}
		}
		if s.doc != nil {
			for _, list := range s.doc.Links {
				open(list.Ref, list.Title)
			}
		}
	})
	ui.Scroll(c.Key("item-choices")).MaxHeight(280).Gap(4).Children(func() {
		drawn := map[fusion.Ref]bool{}
		for _, item := range s.entryChoices {
			if drawn[item.Ref] {
				continue
			}
			drawn[item.Ref] = true
			marked := s.checkedTracks[item.Ref]
			ui.Checkbox(c.Key(item.Source+"/"+item.ID), &marked, item.Title).OnChange(func() {
				s.checkedTracks[item.Ref] = marked
				if marked {
					s.tracks = append(s.tracks, item)
				} else {
					for i, track := range s.tracks {
						if track.Ref == item.Ref {
							s.tracks = append(s.tracks[:i], s.tracks[i+1:]...)
							break
						}
					}
				}
			})
		}
	})
	ui.PrimaryButton(c.Key("add-items"), T("Add Tracks")).Disabled(s.busy || len(s.tracks) == 0).OnClick(func() {
		a.fusionSubmit(fusion.Request{Operation: "append", Playlist: s.target, Tracks: s.tracks})
	})
}

func (a *app) fusionSubmit(req fusion.Request) {
	a.runFusion(req, func(result fusion.Result) {
		a.fusion.dialog = false
		a.refreshFusionArtwork()
		switch req.Operation {
		case "create", "merge":
			a.open(route{page: pageFusion, id: result.Playlist})
			a.toast = T("Playlist Saved")
		case "append":
			if result.Added == 0 {
				a.toast = T("Already in Playlist")
			} else {
				a.toast = Tf("Added %d items", result.Added)
			}
		case "link":
			a.toast = T("Added to Library")
		default:
			a.toast = T("Playlist Saved")
		}
		if result.Pending {
			a.toast = T("Playlist changes pending sync")
		}
	})
}
