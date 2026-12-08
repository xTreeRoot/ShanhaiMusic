package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
)

type cacheBatchState struct {
	cancel           context.CancelFunc
	done, total      int
	failures         int
	reading          bool
	dialog           bool
	tracks           []music.Track
	selected         map[string]bool
	selectionCancel  context.CancelFunc
	selectionJob     uint64
	selectionLoading bool
	selectionError   string
}

func collectCacheTracks(ctx context.Context, tracks []music.Track, next catalogNext) ([]music.Track, error) {
	seen := map[[2]string]bool{}
	all := newCatalogTracks(seen, tracks)
	for pages := 0; next != nil; pages++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if pages >= 10000 {
			return nil, errors.New("playlist pagination exceeded the supported range")
		}
		batch, more, err := next()
		if err != nil {
			return nil, err
		}
		all = append(all, newCatalogTracks(seen, batch)...)
		if !more {
			break
		}
	}
	return all, ctx.Err()
}

func (a *app) cacheTracks(tracks []music.Track) { a.cacheTracksPaged(tracks, nil) }

func (a *app) cacheTracksPaged(tracks []music.Track, next catalogNext) {
	if a.cacheBatch.cancel != nil || a.pl.Cache == nil {
		return
	}
	sources := map[string]music.Source{}
	for _, lib := range a.libs {
		if lib.src != nil && lib.id != "local" && lib.can("stream") && lib.src.Info().Playback == music.PlaybackStream {
			sources[lib.id] = lib.src
		}
	}
	sourceID := a.library.id
	ctx, cancel := context.WithCancel(context.Background())
	a.cacheBatch.cancel = cancel
	a.cacheBatch.done, a.cacheBatch.total, a.cacheBatch.failures = 0, 0, 0
	a.cacheBatch.reading = next != nil
	quality := a.settings.Quality
	go func() {
		defer cancel()
		all, err := collectCacheTracks(ctx, tracks, next)
		if err != nil {
			message := T("Could not read the complete playlist")
			if ctx.Err() != nil {
				message = T("Download cancelled")
			}
			a.post(func() { a.cacheBatch.cancel = nil; a.cacheBatch.reading = false; a.toast = message })
			return
		}
		var queue []music.Track
		for _, track := range all {
			if track.Source == "" {
				track.Source = sourceID
			}
			if sources[track.Source] != nil && track.ResourceURL == "" && !track.Unavailable {
				queue = append(queue, track)
			}
		}
		a.post(func() { a.cacheBatch.reading = false; a.cacheBatch.total = len(queue) })
		done, failures := 0, 0
		for _, track := range queue {
			if ctx.Err() != nil {
				break
			}
			err := a.pl.CacheSong(ctx, sources[track.Source], track, quality)
			if ctx.Err() != nil {
				break
			}
			done++
			if err != nil {
				failures++
			}
			completed, failed := done, failures
			a.post(func() { a.cacheBatch.done, a.cacheBatch.failures = completed, failed })
		}
		cancelled := ctx.Err() != nil
		a.post(func() {
			a.cacheBatch.cancel = nil
			if cancelled {
				a.toast = T("Download cancelled")
			} else if len(queue) == 0 {
				a.toast = T("No downloadable songs")
			} else {
				a.toast = Tf("Cached %d songs; %d failed", done-failures, failures)
			}
		})
	}()
}

func (a *app) cacheProgress(c *ui.Context) {
	if a.cacheBatch.cancel == nil {
		return
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, func() string {
			if a.cacheBatch.reading {
				return T("Reading the complete playlist…")
			}
			return Tf("Downloading %d / %d", a.cacheBatch.done, a.cacheBatch.total)
		}()).FontSize(12).TextColor(a.pal.muted)
		ui.Button(c, T("Cancel Download")).OnClick(a.cacheBatch.cancel)
	})
}

func (a *app) openBatchTracks(tracks []music.Track, next catalogNext) {
	s := &a.cacheBatch
	if s.selectionCancel != nil {
		s.selectionCancel()
	}
	s.dialog, s.tracks, s.selected = true, append([]music.Track(nil), tracks...), map[string]bool{}
	s.selectionError = ""
	s.selectionLoading = false
	s.selectionJob++
	if next == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.selectionCancel = cancel
	s.selectionLoading = true
	job := s.selectionJob
	go func() {
		defer cancel()
		all, err := collectCacheTracks(ctx, tracks, next)
		a.post(func() {
			if !s.dialog || s.selectionJob != job {
				return
			}
			s.selectionLoading, s.selectionCancel = false, nil
			if err != nil {
				s.selectionError = T("Could not read the complete playlist")
				return
			}
			s.tracks = all
		})
	}()
}

func (a *app) batchTrackDialog(c *ui.Context) {
	s := &a.cacheBatch
	if !s.dialog && s.selectionCancel != nil {
		s.selectionCancel()
		s.selectionCancel = nil
		s.selectionLoading = false
	}
	ui.DialogBase(c.Key("batch-tracks"), &s.dialog, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(480).MaxHeight(600).Padding(20).Gap(12).Radius(14).Background(a.pal.bg)
		ui.Text(c, T("Batch Actions")).FontSize(18).Bold()
		if s.selectionLoading {
			ui.Text(c, T("Reading the complete playlist…")).FontSize(12).TextColor(a.pal.muted)
		}
		if s.selectionError != "" {
			ui.Text(c, s.selectionError).TextColor(a.pal.muted)
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.Button(c, T("Select All")).Disabled(s.selectionLoading).OnClick(func() {
				for _, tr := range s.tracks {
					s.selected[tr.Source+"\x00"+tr.ID] = true
				}
			})
			ui.Button(c, T("Clear Selection")).OnClick(func() { clear(s.selected) })
		})
		ui.Scroll(c).MaxHeight(350).Children(func() {
			for _, tr := range s.tracks {
				key := tr.Source + "\x00" + tr.ID
				checked := s.selected[key]
				ui.Checkbox(c.Key(key), &checked, tr.Name).OnChange(func() { s.selected[key] = checked })
			}
		})
		var selected []music.Track
		for _, tr := range s.tracks {
			if s.selected[tr.Source+"\x00"+tr.ID] {
				selected = append(selected, tr)
			}
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.PrimaryButton(c, fmt.Sprintf("%s (%d)", T("Download"), len(selected))).Disabled(len(selected) == 0 || s.cancel != nil || s.selectionLoading).OnClick(func() { a.cacheTracks(selected); s.dialog = false })
			ui.Button(c, T("Add to Queue")).Disabled(len(selected) == 0).OnClick(func() { a.pl.Enqueue(selected); s.dialog = false })
			ui.Button(c, T("Done")).OnClick(func() { s.dialog = false })
		})
	})
}
