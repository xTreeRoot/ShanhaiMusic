package plugin

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"mygo-music/internal/music"
	"mygo-music/internal/torrent"
)

func (p *Plugin) ResourceLibrary(request music.ResourceLibraryRequest) (*music.ResourceLibrary, error) {
	var result music.ResourceLibrary
	if err := p.call("resourceLibrary", request, &result); err != nil {
		return nil, err
	}
	p.stamp(result.Favorites)
	p.stamp(result.Queue)
	for i := range result.Downloads {
		p.stampOne(&result.Downloads[i].Resource)
	}
	for i := range result.Folders {
		p.stamp(result.Folders[i].Resources)
	}
	for i := range result.PlaybackHistory {
		p.stampOne(&result.PlaybackHistory[i].Track)
	}
	if result.Playable != nil {
		p.stampOne(result.Playable)
	}
	if result.SearchResult != nil {
		p.stamp(result.SearchResult.Tracks)
	}
	return &result, nil
}

func (p *Plugin) stampOne(track *music.Track) {
	tracks := []music.Track{*track}
	p.stamp(tracks)
	*track = tracks[0]
}

// ResourcePreviewPath resolves a downloaded file before handing it to the OS.
func (p *Plugin) ResourcePreviewPath(path string) (string, error) {
	if !p.manifest.Permissions.Torrent || !filepath.IsAbs(path) {
		return "", errors.New("Invalid resource preview path")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return resolved, p.authorizeResourceStream((&url.URL{Scheme: "file", Path: resolved}).String())
}

// A plugin may play only files in its own torrent download directory. Normal
// network streams keep the existing source contract and request-header handling.
func (p *Plugin) authorizeResourceStream(address string) error {
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	if isTorrentStream(u) {
		p.mu.Lock()
		client := p.torrent
		p.mu.Unlock()
		if !p.manifest.Permissions.Torrent || client == nil || !client.OwnsStream(u) {
			return errors.New("Invalid BT playback URL")
		}
		return nil
	}
	if u.Scheme != "file" {
		if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return errors.New("Invalid media URL")
		}
		return nil
	}
	if u.Host != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("The plugin cannot play this local resource")
	}
	actual, err := filepath.EvalSymlinks(u.Path)
	if err != nil {
		return err
	}
	info, err := os.Stat(actual)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("Resource is not a regular file")
	}
	// Existing plugins can play media assets included in their own package.
	if p.dir != "" {
		if root, err := filepath.EvalSymlinks(p.dir); err == nil {
			relative, err := filepath.Rel(root, actual)
			if err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative) {
				return nil
			}
		}
	}
	if !p.manifest.Permissions.Torrent {
		return errors.New("The plugin cannot play this local resource")
	}
	root, err := filepath.EvalSymlinks(filepath.Join(p.data, "torrent", "downloads"))
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(root, actual)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return errors.New("Resource file outside plugin download directory")
	}
	return nil
}

func isTorrentStream(u *url.URL) bool {
	return u.Hostname() == "127.0.0.1" && strings.HasPrefix(u.Path, torrent.StreamPrefix)
}
