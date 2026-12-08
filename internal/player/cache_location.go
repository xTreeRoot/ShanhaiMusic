package player

import (
	"os"
	"path/filepath"
	"slices"
)

// SetDirectories changes new writes while keeping older cached audio readable.
func (c *Cache) SetDirectories(directory string, previous []string) error {
	directory = filepath.Clean(directory)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	probe, err := os.CreateTemp(directory, ".write-check-*")
	if err != nil {
		return err
	}
	probe.Close()
	os.Remove(probe.Name())
	c.mu.Lock()
	c.dir = directory
	c.previous = nil
	for _, path := range previous {
		path = filepath.Clean(path)
		if path != directory && !slices.Contains(c.previous, path) {
			c.previous = append(c.previous, path)
		}
	}
	c.generation++
	c.mu.Unlock()
	c.changed()
	return nil
}

func (c *Cache) directories() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string{c.dir}, c.previous...)
}

func (c *Cache) directory() string { c.mu.Lock(); defer c.mu.Unlock(); return c.dir }
