package app

import (
	"path/filepath"

	"github.com/egoist/mygo"

	"mygo-music/internal/player"
)

// newSongCache returns the cache of songs played, in the app's cache
// directory, or nil without one.
func newSongCache(mb int) *player.Cache {
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return nil
	}
	return player.NewCache(filepath.Join(dir, "songs"), int64(mb)<<20)
}

// applyCacheLimit gives the cache the limit the settings say.
func (a *app) applyCacheLimit() {
	if cache := a.pl.Cache; cache != nil {
		limit := int64(a.settings.CacheMB) << 20
		enabled := a.settings.CacheEnabled
		go func() {
			cache.Configure(limit, enabled)
			a.post(a.measureCache)
		}()
	}
}

// measureCache finds how much the cache takes, on a goroutine, for the
// settings to show.
func (a *app) measureCache() {
	cache := a.pl.Cache
	if cache == nil {
		return
	}
	a.cacheRevision++
	revision := a.cacheRevision
	go func() {
		n := cache.Size()
		index := cache.Index()
		a.post(func() {
			if revision != a.cacheRevision {
				return
			}
			a.cacheUsed = n
			a.cacheIndex = index
			if a.settingsWin != nil {
				a.settingsWin.Invalidate()
			}
		})
	}()
}

func (a *app) clearCache() {
	if cache := a.pl.Cache; cache != nil {
		a.cacheUsed = 0
		go func() {
			cache.Clear()
			a.post(a.measureCache)
		}()
	}
}

// cacheUsage says how much the cache takes, once measured.
func (a *app) cacheUsage() string {
	switch n := a.cacheUsed; {
	case n < 0:
		return T("Measuring the space used…")
	case n >= 1<<30:
		return Tf("%.1f GB used", float64(n)/(1<<30))
	default:
		return Tf("%d MB used", n>>20)
	}
}

func (a *app) chooseAudioDirectory() {
	if a.cacheBatch.cancel != nil {
		a.cacheBatch.cancel()
	}
	parent := a.settingsWin
	if parent == nil {
		parent = a.win
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: T("Download Location"), Directory: true, CreateDirectories: true})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() { a.changeAudioDirectory(filepath.Join(paths[0], "Shanhai Audio")) })
	}()
}

func (a *app) changeAudioDirectory(path string) {
	cache := a.pl.Cache
	if cache == nil {
		return
	}
	previous := append([]string(nil), a.settings.CachePreviousDirectories...)
	old := a.settings.CacheDirectory
	if old == "" {
		if root, err := mygo.App.Path(mygo.PathCache); err == nil {
			old = filepath.Join(root, "songs")
		}
	}
	if old != "" && old != path {
		previous = append(previous, old)
	}
	go func() {
		err := cache.SetDirectories(path, previous)
		a.post(func() {
			if err != nil {
				a.toast = T("Download folder unavailable")
				return
			}
			a.settings.CacheDirectory = path
			a.settings.CachePreviousDirectories = previous
			a.changed()
			a.measureCache()
		})
	}()
}
