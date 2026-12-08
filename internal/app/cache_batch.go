package app

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
)

type cacheBatchState struct {
	cancel      context.CancelFunc
	done, total int
	failures    int
	dialog      bool
	tracks      []music.Track
	selected    map[string]bool
}

func (a *app) cacheTracks(tracks []music.Track) {
	if a.cacheBatch.cancel != nil || a.pl.Cache == nil {
		return
	}
	type item struct {
		track  music.Track
		source music.Source
	}
	var queue []item
	seen := map[string]bool{}
	for _, track := range tracks {
		key := track.Source + "\x00" + track.ID
		if seen[key] || a.cacheIndex.Has(track.Source, track.ID) || !a.canDownload(&track) {
			continue
		}
		seen[key] = true
		queue = append(queue, item{track, a.trackLib(&track).src})
	}
	if len(queue) == 0 {
		a.toast = T("All available songs are already cached")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cacheBatch.cancel = cancel
	a.cacheBatch.done, a.cacheBatch.total, a.cacheBatch.failures = 0, len(queue), 0
	quality := a.settings.Quality
	go func() {
		for _, item := range queue {
			if ctx.Err() != nil {
				break
			}
			err := a.pl.CacheSong(ctx, item.source, item.track, quality)
			if ctx.Err() != nil {
				break
			}
			a.post(func() {
				a.cacheBatch.done++
				if err != nil {
					a.cacheBatch.failures++
				}
			})
		}
		a.post(func() {
			a.cacheBatch.cancel = nil
			if ctx.Err() != nil {
				a.toast = T("Download cancelled")
			} else {
				a.toast = Tf("Cached %d songs; %d failed", a.cacheBatch.done-a.cacheBatch.failures, a.cacheBatch.failures)
			}
		})
		cancel()
	}()
}

func (a *app) cacheProgress(c *ui.Context) {
	if a.cacheBatch.cancel == nil {
		return
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, Tf("Downloading %d / %d", a.cacheBatch.done, a.cacheBatch.total)).FontSize(12).TextColor(a.pal.muted)
		ui.Button(c, T("Cancel Download")).OnClick(a.cacheBatch.cancel)
	})
}

func (a *app) batchTrackDialog(c *ui.Context) {
	s := &a.cacheBatch
	ui.DialogBase(c.Key("batch-tracks"), &s.dialog, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(480).MaxHeight(600).Padding(20).Gap(12).Radius(14).Background(a.pal.bg)
		ui.Text(c, T("Batch Actions")).FontSize(18).Bold()
		ui.Row(c).Gap(8).Children(func() {
			ui.Button(c, T("Select All")).OnClick(func() {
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
			ui.PrimaryButton(c, fmt.Sprintf("%s (%d)", T("Download"), len(selected))).Disabled(len(selected) == 0 || s.cancel != nil).OnClick(func() { a.cacheTracks(selected); s.dialog = false })
			ui.Button(c, T("Add to Queue")).Disabled(len(selected) == 0).OnClick(func() { a.pl.Enqueue(selected); s.dialog = false })
			ui.Button(c, T("Done")).OnClick(func() { s.dialog = false })
		})
	})
}
