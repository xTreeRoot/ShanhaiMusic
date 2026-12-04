package app

import (
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
	"mygo-music/internal/vlc"
	"net/url"
	"strings"
	"time"
)

type universalVideoState struct {
	software                                        bool
	scrub                                           scrubState
	win                                             *mygo.Window
	view                                            *universalSurface
	engine                                          vlc.Engine
	position                                        float64
	rate, aspect, audio, subtitle, subtitleURL, err string
}

func (a *app) openUniversalVideo() {
	if a.win == nil || a.quitting {
		return
	}
	if a.universalVideo != nil && a.universalVideo.win != nil {
		a.universalVideo.win.Show()
		a.universalVideo.win.Focus()
		return
	}
	state := &universalVideoState{view: newUniversalSurface(), rate: "1×", aspect: "Auto"}
	a.universalVideo = state
	win := mygo.NewWindow(mygo.WindowOptions{Title: T("Video Playback"), Width: 1080, Height: 720, MinWidth: 640, MinHeight: 480, BackgroundColor: "#141416", Content: a.desktopView(a.universalVideoView)})
	state.win = win
	win.OnClosed(func() {
		if state.engine != nil && state.engine == a.pl.Universal() {
			state.engine.SetDrawable(0)
		}
		state.view.Close()
		if a.universalVideo == state {
			a.universalVideo = nil
		}
	})
	win.OnEnterFullScreen(a.redraw)
	win.OnLeaveFullScreen(a.redraw)
	a.syncUniversalVideo()
}
func (a *app) syncUniversalVideo() {
	state := a.universalVideo
	if state == nil {
		return
	}
	engine := a.pl.Universal()
	if engine != state.engine {
		if state.engine != nil && state.engine == a.pl.Universal() {
			state.engine.SetDrawable(0)
		}
		state.engine = engine
		if engine != nil {
			engine.SetDrawable(state.view.NativeView())
			state.rate = "1×"
			state.aspect = "Auto"
			state.audio = ""
			state.subtitle = ""
		}
	}
	if state.win != nil {
		state.win.Invalidate()
	}
}
func (a *app) universalVideoView(c *ui.Context) {
	s := a.universalVideo
	if s == nil {
		return
	}
	c.SetTheme(ui.DarkTheme())
	c.OnShortcut(0, ui.KeyEscape, func() { s.win.SetFullScreen(false) })
	c.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
	ui.Column(c).Fill().Background(ui.RGB(15, 15, 17)).Children(func() {
		ui.Row(c).Gap(12).Padding(12).AlignItems(ui.Center).Children(func() {
			title := T("Video Playback")
			if track := a.pl.Current(); track != nil {
				title = track.Name
			}
			ui.Text(c, title).Grow(1).MinWidth(0).MaxLines(2)
			ui.Button(c, T("Watch history")).OnClick(func() {
				if track := a.pl.Current(); track != nil {
					if lib := a.trackLib(track); lib != nil && lib.can("resourceLibrary") {
						lib.resourceHub.tab = 4
						a.open(route{page: pageHome, src: lib.id})
						a.resourceLibraryAction(lib, music.ResourceLibraryRequest{}, 0)
						a.showMain()
					}
				}
			})
			label := T("Full Screen MV")
			if s.win.IsFullScreen() {
				label = T("Exit full screen")
			}
			ui.Button(c, label).OnClick(s.win.ToggleFullScreen)
		})
		if s.engine != nil {
			ui.NativeView(c.Key("universal-picture"), s.view).Grow(1).AlignSelf(ui.Stretch)
		} else {
			ui.Box(c).Grow(1).Center().Children(func() { ui.Text(c, T("Loading…")) })
		}
		ui.Column(c).Padding(16).Gap(10).Children(func() {
			a.scrubber(c.Key("universal-seek"), &s.scrub, white.Alpha(0.2), white, 24, ui.Color{})
			ui.Row(c).Gap(8).Wrap().Children(func() {
				ui.Button(c, T("Previous")).OnClick(a.pl.Prev)
				label := T("Play")
				if a.pl.Playing() {
					label = T("Pause")
				}
				ui.Button(c, label).OnClick(a.pl.TogglePlay)
				ui.Button(c, T("Next")).OnClick(a.pl.Next)
				hwLabel := T("Use software decoding")
				if s.software {
					hwLabel = T("Use hardware decoding")
				}
				ui.Button(c, hwLabel).OnClick(func() { s.software = !s.software; a.pl.SetUniversalHardware(!s.software) })
				ui.Text(c, fmt.Sprintf("%s / %s", a.pl.Position().Round(time.Second), a.pl.Duration().Round(time.Second))).Grow(1)
				if ui.Select(c.Key("universal-rate"), &s.rate, []string{"0.5×", "0.75×", "1×", "1.25×", "1.5×", "2×"}).Label(T("Playback speed")).Changed() && s.engine != nil {
					var rate float32
					fmt.Sscanf(s.rate, "%f", &rate)
					if err := s.engine.Rate(rate); err != nil {
						s.err = err.Error()
					}
				}
				if ui.Select(c.Key("universal-aspect"), &s.aspect, []string{"Auto", "16:9", "4:3", "1:1", "21:9"}).Label(T("Aspect ratio")).Changed() && s.engine != nil {
					aspect := s.aspect
					if aspect == "Auto" {
						aspect = ""
					}
					s.engine.SetAspect(aspect)
				}
			})
			if s.engine != nil {
				ui.Row(c).Gap(8).Children(func() {
					for _, sub := range []bool{false, true} {
						labels := []string{}
						tracks := s.engine.Tracks(sub)
						for _, track := range tracks {
							labels = append(labels, fmt.Sprintf("%d · %s", track.ID, track.Name))
						}
						value, label := &s.audio, T("Audio track")
						if sub {
							value, label = &s.subtitle, T("Subtitles")
						}
						if len(labels) > 0 && ui.Select(c.Key(label), value, labels).Label(label).Changed() {
							var id int32
							fmt.Sscanf(*value, "%d", &id)
							s.engine.SelectTrack(sub, id)
						}
					}
				})
			}
			ui.Row(c).Gap(8).Children(func() {
				ui.Button(c, T("Choose subtitle file")).Disabled(s.engine == nil).OnClick(func() {
					window := s.win
					go func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: window, Title: T("Choose subtitle file"), Filters: []mygo.FileFilter{{Name: T("Subtitles"), Extensions: []string{"srt", "ass", "ssa", "vtt"}}}})
						a.post(func() {
							if a.universalVideo != s || s.engine == nil || s.engine != a.pl.Universal() {
								return
							}
							if err != nil {
								s.err = err.Error()
								return
							}
							if len(paths) > 0 {
								s.subtitleURL = (&url.URL{Scheme: "file", Path: paths[0]}).String()
								if err := s.engine.AddSubtitle(s.subtitleURL); err != nil {
									s.err = err.Error()
								}
							}
						})
					}()
				})
				ui.TextInput(c.Key("subtitle-url"), &s.subtitleURL).Placeholder(T("Subtitle file URL")).Grow(1)
				ui.Button(c, T("Load subtitles")).Disabled(s.engine == nil || strings.TrimSpace(s.subtitleURL) == "").OnClick(func() {
					if err := s.engine.AddSubtitle(s.subtitleURL); err != nil {
						s.err = err.Error()
					}
				})
			})
			if s.err != "" {
				ui.Text(c, s.err).TextColor(ui.RGB(255, 100, 115))
			}
			if a.pl.Err() != "" {
				ui.Text(c, a.pl.Err()).TextColor(ui.RGB(255, 100, 115))
			}
		})
	})
}
