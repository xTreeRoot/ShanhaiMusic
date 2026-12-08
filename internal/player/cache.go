package player

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"mygo-music/internal/music"
)

// Cache keeps the songs played on disk, so that they play again at once,
// and without the network: each named for its source, its ID at the source
// and its quality, as <key>-<quality>.<type>, with what its stream was
// beside it in the same name's .json. Once they take more than the limit,
// those played longest ago go first.
type Cache struct {
	dir      string
	previous []string
	// Changed runs after persistent cache contents or the write limit change.
	Changed func()

	mu         sync.Mutex
	limit      int64 // disk budget in bytes
	enabled    bool
	generation uint64
}

// NewCache returns a cache in dir of limit bytes.
func NewCache(dir string, limit int64) *Cache {
	enabled := limit > 0
	if limit <= 0 {
		limit = 2 << 30
	}
	return &Cache{dir: dir, limit: limit, enabled: enabled}
}

// SetLimit changes how much the cache may take, and drops what is over.
func (c *Cache) SetLimit(limit int64) {
	if limit <= 0 {
		c.mu.Lock()
		c.enabled = false
		c.mu.Unlock()
		c.changed()
		return
	}
	c.Configure(limit, true)
}

// Configure separates automatic caching from the disk budget for manual downloads.
func (c *Cache) Configure(limit int64, enabled bool) {
	c.mu.Lock()
	c.limit = limit
	c.enabled = enabled
	c.mu.Unlock()
	if enabled {
		c.prune("")
	}
	c.changed()
}

func (c *Cache) changed() {
	if c.Changed != nil {
		c.Changed()
	}
}

// CacheIndex contains complete local audio, keyed without the quality suffix.
type CacheIndex map[string]bool

// Has reports whether a track has a complete cached rendition.
func (index CacheIndex) Has(source, id string) bool {
	return index[strings.TrimSuffix(cacheKey(source, id, ""), "-")]
}

// Index checks cache files off the UI thread before publishing their status.
func (c *Cache) Index() CacheIndex {
	index := CacheIndex{}
	for _, file := range c.songs() {
		key := strings.TrimSuffix(filepath.Base(file.path), filepath.Ext(file.path))
		base, quality, ok := strings.Cut(key, "-")
		if !ok || file.size <= 0 {
			continue
		}
		data, err := os.ReadFile(strings.TrimSuffix(file.path, filepath.Ext(file.path)) + ".json")
		var stream music.Stream
		if err == nil && json.Unmarshal(data, &stream) == nil && stream.Size == file.size &&
			keepable(quality, stream.Type) && filepath.Ext(file.path) == "."+stream.Type {
			index[base] = true
		}
	}
	return index
}

// cacheKey names a song's files, whatever the source's IDs look like: they
// are the source's, and may hold anything.
func cacheKey(source, id, quality string) string {
	sum := sha256.Sum256([]byte(source + "\x00" + id))
	return hex.EncodeToString(sum[:16]) + "-" + quality
}

// keepable reports whether a song of quality and type ext may be kept: they
// name its file, so only those known, which keep it in the cache's folder.
func keepable(quality, ext string) bool {
	return slices.Contains(music.Qualities, quality) && slices.Contains(songTypes, ext)
}

// lookup returns a song kept at quality or a better one, open to read, with
// its stream.
func (c *Cache) lookup(source, id, quality string) (*download, *music.Stream, bool) {
	f, st, ok := c.find(source, id, quality)
	if !ok {
		return nil, nil, false
	}
	// Played now: the last to go.
	now := time.Now()
	os.Chtimes(f.Name(), now, now)
	return opened(f, st.Size), st, true
}

// has reports whether a song is kept at quality or a better one.
func (c *Cache) has(source, id, quality string) bool {
	f, _, ok := c.find(source, id, quality)
	if ok {
		f.Close()
	}
	return ok
}

// find opens a song kept at quality or a better one, all of it there, with its
// stream.
func (c *Cache) find(source, id, quality string) (*os.File, *music.Stream, bool) {
	if c == nil {
		return nil, nil, false
	}
	at := max(slices.Index(music.Qualities, quality), 0)
	qualities := slices.Clone(music.Qualities[at:])
	for i := at - 1; i >= 0; i-- {
		qualities = append(qualities, music.Qualities[i])
	}
	for _, directory := range c.directories() {
		for _, q := range qualities {
			key := cacheKey(source, id, q)
			meta, err := os.ReadFile(filepath.Join(directory, key+".json"))
			if err != nil {
				continue
			}
			var st music.Stream
			if json.Unmarshal(meta, &st) != nil || !keepable(q, st.Type) {
				continue
			}
			f, err := os.Open(filepath.Join(directory, key+"."+st.Type))
			if err != nil {
				continue
			}
			if info, err := f.Stat(); err != nil || st.Size <= 0 || info.Size() != st.Size {
				f.Close()
				continue
			}
			return f, &st, true
		}
	}
	return nil, nil, false
}

// download fetches the song of the stream st, asked for at quality, into a
// file, to keep once it has all come in; or into memory, if the cache would
// not keep it.
func (c *Cache) download(source, id, quality string, st *music.Stream) *download {
	var generation uint64
	if c != nil {
		c.mu.Lock()
		generation = c.generation
		c.mu.Unlock()
	}
	part := c.part(st)
	indexed := st.Type == "m4a" || st.Type == "mp4" || st.Type == "flac"
	if part == nil {
		return startMediaDownload(st.URL, st.Size, st.Headers, nil, nil, indexed, 0)
	}
	c.mu.Lock()
	budget := c.limit / 4
	c.mu.Unlock()
	return startMediaDownload(st.URL, st.Size, st.Headers, part, func(path string, n int64) (string, bool) {
		return c.keepAudio(source, id, quality, st, path, n, false, generation)
	}, indexed, budget)
}

// part makes a file for a song of the stream st to come into, or returns
// nil if the cache would not keep it. Each has a name of its own: the same
// song played again while it still comes in has another.
func (c *Cache) part(st *music.Stream) *os.File {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	limit := c.limit
	enabled := c.enabled
	directory := c.dir
	c.mu.Unlock()
	// A song of more than a quarter of it would push out too many.
	if !enabled || limit <= 0 || st.Size > limit/4 {
		return nil
	}
	if os.MkdirAll(directory, 0o700) != nil {
		return nil
	}
	f, err := os.CreateTemp(directory, "*.part")
	if err != nil {
		return nil
	}
	return f
}

// keep keeps the song of the stream st, n bytes, from the file part, which
// is closed, and drops what is over the limit then. It's kept at the quality
// the source says it is, or else the one asked for. It returns where the song
// is: kept, or still at part.
func (c *Cache) keep(source, id, quality string, st *music.Stream, part string, n int64) (string, bool) {
	return c.keepAudio(source, id, quality, st, part, n, false)
}

func (c *Cache) keepAudio(source, id, quality string, st *music.Stream, part string, n int64, manual bool, generation ...uint64) (savedPath string, saved bool) {
	c.mu.Lock()
	defer func() {
		c.mu.Unlock()
		if saved {
			c.changed()
		}
	}()
	limit := c.limit
	enabled := c.enabled
	if len(generation) > 0 && generation[0] != c.generation {
		return part, false
	}
	if !manual && (!enabled || n > limit/4) || n <= 0 || n > limit {
		return part, false
	}
	kept := *st
	if kept.Type == "" {
		kept.Type = "mp3"
	}
	kept.Size = n
	// The URL and its headers are of no use once it's here, and a source may
	// sign them.
	kept.URL, kept.Headers = "", nil
	if slices.Contains(music.Qualities, kept.Quality) {
		quality = kept.Quality
	}
	if !keepable(quality, kept.Type) {
		return part, false
	}
	key := cacheKey(source, id, quality)
	meta, _ := json.Marshal(kept)
	path := filepath.Join(c.dir, key+"."+kept.Type)
	if os.Rename(part, path) != nil {
		return part, false
	}
	if err := os.WriteFile(filepath.Join(c.dir, key+".json"), meta, 0o600); err != nil {
		os.Remove(path)
		return part, false
	}
	c.pruneLocked(path)
	return path, true
}

// Size returns how many bytes the songs kept take.
func (c *Cache) Size() int64 {
	var n int64
	for _, f := range c.songs() {
		n += f.size
	}
	return n
}

// Clear drops every song kept.
func (c *Cache) Clear() {
	c.mu.Lock()
	c.generation++
	for _, f := range cacheSongs(append([]string{c.dir}, c.previous...)) {
		c.remove(f.path)
	}
	c.mu.Unlock()
	c.changed()
}

type cachedSong struct {
	path string
	size int64
	used time.Time
}

func (c *Cache) songs() []cachedSong {
	c.mu.Lock()
	directories := append([]string{c.dir}, c.previous...)
	c.mu.Unlock()
	return cacheSongs(directories)
}

func cacheSongs(directories []string) []cachedSong {
	var out []cachedSong
	for _, directory := range directories {
		entries, _ := os.ReadDir(directory)
		for _, e := range entries {
			ext := filepath.Ext(e.Name())
			base, quality, valid := strings.Cut(strings.TrimSuffix(e.Name(), ext), "-")
			hash, err := hex.DecodeString(base)
			if ext == "" || !valid || err != nil || len(hash) != 16 || !keepable(quality, ext[1:]) {
				continue
			}
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			out = append(out, cachedSong{filepath.Join(directory, e.Name()), info.Size(), info.ModTime()})
		}
	}
	return out
}

func (c *Cache) remove(path string) {
	os.Remove(path)
	os.Remove(strings.TrimSuffix(path, filepath.Ext(path)) + ".json")
}

// prune drops the songs played longest ago until the rest fit the limit,
// but keep, the song just kept.
func (c *Cache) prune(keep string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pruneLocked(keep)
}

func (c *Cache) pruneLocked(keep string) {
	c.dropParts()
	songs := cacheSongs(append([]string{c.dir}, c.previous...))
	slices.SortFunc(songs, func(a, b cachedSong) int { return a.used.Compare(b.used) })
	var total int64
	for _, f := range songs {
		total += f.size
	}
	for _, f := range songs {
		if total <= c.limit {
			return
		}
		if f.path != keep {
			c.remove(f.path)
			total -= f.size
		}
	}
}

// dropParts removes the files of songs that never all came in, left by an
// app that quit as they came: one coming in is written to every moment.
func (c *Cache) dropParts() {
	parts, _ := filepath.Glob(filepath.Join(c.dir, "*.part"))
	for _, path := range parts {
		if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) > time.Hour {
			os.Remove(path)
		}
	}
}
