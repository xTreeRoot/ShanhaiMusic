package plugin

import (
	"mygo-music/internal/music"
	"path/filepath"
	"strings"
)

// ResourceAction rejects file paths outside this plugin's download directory.
func (p *Plugin) ResourceAction(id, action string) (*music.ResourceState, error) {
	var state music.ResourceState
	if err := p.call("resourceAction", map[string]string{"id": id, "action": action}, &state); err != nil {
		return nil, err
	}
	root, _ := filepath.EvalSymlinks(filepath.Join(p.data, "torrent", "downloads"))
	safe := func(path string) string {
		if path == "" || root == "" {
			return ""
		}
		actual, err := filepath.EvalSymlinks(path)
		if err != nil {
			return ""
		}
		relative, err := filepath.Rel(root, actual)
		if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
			return ""
		}
		return actual
	}
	state.SavePath = safe(state.SavePath)
	for i := range state.Files {
		state.Files[i].Path = safe(state.Files[i].Path)
	}
	return &state, nil
}
