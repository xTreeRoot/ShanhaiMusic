package plugin

import (
	"encoding/json"
	"errors"
	"path/filepath"

	"github.com/MoeForge/moejs"
	"mygo-music/internal/torrent"
)

// torrentRequest exposes the generic engine only to plugins declaring BT access.
func (p *Plugin) torrentRequest(v *vm) native {
	return func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if !p.manifest.Permissions.Torrent {
			return moejs.Undefined(), errors.New("The plugin has not declared BT download permission")
		}
		var request json.RawMessage
		if len(args) == 0 {
			return moejs.Undefined(), errors.New("Missing BT operation")
		}
		var value map[string]any
		if err := v.rt.ToGoInto(args[0], &value); err != nil {
			return moejs.Undefined(), err
		}
		action, _ := value["action"].(string)
		switch action {
		case "inspect", "status", "start", "pause", "resume", "remove", "list", "stream":
		default:
			return moejs.Undefined(), errors.New("Unsupported BT operation")
		}
		request, err := json.Marshal(value)
		if err != nil {
			return moejs.Undefined(), err
		}
		p.mu.Lock()
		if p.torrent == nil {
			p.torrent = torrent.New(filepath.Join(p.data, "torrent"))
		}
		client := p.torrent
		p.mu.Unlock()
		promise, settle := v.loop.NewPromise()
		go func() {
			var answer json.RawMessage
			var err error
			if action == "stream" {
				var stream struct {
					ID    string
					Index *int
				}
				if err = json.Unmarshal(request, &stream); err == nil {
					if stream.ID == "" || stream.Index == nil || *stream.Index < 0 {
						err = errors.New("Invalid BT stream file")
					} else {
						var address string
						address, err = client.OpenStream(stream.ID, *stream.Index)
						if err == nil {
							answer, err = json.Marshal(map[string]string{"url": address})
						}
					}
				}
			} else {
				answer, err = client.Request(request)
				if err == nil && action == "remove" {
					id, _ := value["id"].(string)
					client.RemoveStreams(id)
				}
			}
			settle(func(rt *moejs.Runtime) (moejs.Value, error) {
				if err != nil {
					return moejs.Undefined(), err
				}
				return rt.ParseJSON(answer)
			})
		}()
		return promise, nil
	}
}
