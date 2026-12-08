package player

import (
	"context"
	"errors"
	"io"
	"os"

	"mygo-music/internal/music"
)

// CacheSong downloads complete audio without starting playback or enabling auto caching.
func (p *Player) CacheSong(ctx context.Context, src music.Source, track music.Track, quality string) error {
	c := p.Cache
	if c == nil {
		return errors.New("audio cache is unavailable")
	}
	c.mu.Lock()
	generation := c.generation
	c.mu.Unlock()
	if c.has(track.Source, track.ID, quality) {
		return nil
	}
	song, err := p.FindSong(src, track, quality)
	if err != nil {
		return err
	}
	defer song.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(c.directory(), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(c.directory(), "*.part")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	c.mu.Lock()
	limit := c.limit
	c.mu.Unlock()
	writer := &cacheWriter{Writer: file, remaining: limit}
	err = song.copyContext(ctx, writer)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	info := music.Stream{Type: song.Type, Quality: quality}
	if song.st != nil {
		info = *song.st
	}
	_, kept := c.keepAudio(track.Source, track.ID, quality, &info, file.Name(), limit-writer.remaining, true, generation)
	if !kept {
		return errors.New("audio exceeds the cache limit or is incomplete")
	}
	return nil
}

type cacheWriter struct {
	io.Writer
	remaining int64
}

func (w *cacheWriter) Write(data []byte) (int, error) {
	if int64(len(data)) > w.remaining {
		return 0, errors.New("audio exceeds the cache limit")
	}
	n, err := w.Writer.Write(data)
	w.remaining -= int64(n)
	return n, err
}
