package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/i18n"
	"mygo-music/internal/player"
)

func TestCacheSwitchUpdatesSavedPreference(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsPage = "cache"
	tt := ui.NewTester(a.settingsView, 780, 640)
	settled(tt)
	for _, enabled := range []bool{true, false} {
		clickSettingRole(t, tt, ui.RoleSwitch, "Cache While Playing")
		settled(tt)
		if a.settings.CacheEnabled != enabled {
			t.Fatalf("switch did not update caching: %d", a.settings.CacheMB)
		}
		if enabled != tt.HasText("Cache Limit") {
			t.Fatal("capacity control did not follow switch")
		}
	}
}

func seedCachedTrack(t *testing.T, a *app, source, id string) {
	t.Helper()
	dir := t.TempDir()
	sum := sha256.Sum256([]byte(source + "\x00" + id))
	key := hex.EncodeToString(sum[:16]) + "-high"
	if err := os.WriteFile(filepath.Join(dir, key+".mp3"), []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, key+".json"), []byte(`{"type":"mp3","quality":"high","size":5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.pl.Cache = player.NewCache(dir, 0)
	a.cacheIndex = a.pl.Cache.Index()
}

func TestCachedTrackBadgeFollowsCacheRemoval(t *testing.T) {
	a := newTestApp()
	tracks := framesTracks(a)
	seedCachedTrack(t, a, tracks[0].Source, tracks[0].ID)
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.trackRows(c, tracks, true, func(*ui.Context) {}) }, 920, 640)
	settled(tt)
	if !tt.HasText("Cached") {
		t.Fatal("cached track has no status")
	}
	a.pl.Cache.Clear()
	a.cacheIndex = a.pl.Cache.Index()
	settled(tt)
	if tt.HasText("Cached") {
		t.Fatal("cleared track still marked cached")
	}
}

func TestCachedTrackFrames(t *testing.T) {
	dir := framesDir(t)
	before := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(before)
	a := newTestApp()
	tracks := framesTracks(a)
	tracks[0].Name = "很长的歌曲标题，已缓存状态不能挤掉歌曲名称或把整行撑高"
	seedCachedTrack(t, a, tracks[0].Source, tracks[0].ID)
	for _, width := range []int{1180, 880} {
		tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.trackRows(c, tracks, true, func(*ui.Context) {}) }, width, 640)
		settled(tt)
		saveFrame(t, dir, fmt.Sprintf("cached-list-%d.png", width), tt.Image())
	}
}

func TestCacheSettingsFrames(t *testing.T) {
	dir := framesDir(t)
	before := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(before)
	a := newTestApp()
	a.settingsPage = "cache"
	tt := ui.NewTester(a.settingsView, 780, 640)
	settled(tt)
	saveFrame(t, dir, "cache-settings-off.png", tt.Image())
	clickSettingRole(t, tt, ui.RoleSwitch, "边放边下载")
	settled(tt)
	saveFrame(t, dir, "cache-settings-on.png", tt.Image())
}
