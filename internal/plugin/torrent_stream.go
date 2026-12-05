package plugin

import "net/url"

// OwnsTorrentStream checks this instance's unguessable stream capability, not a
// host/port prefix. Another user or arbitrary local HTTP service never matches.
func (p *Plugin) OwnsTorrentStream(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !p.manifest.Permissions.Torrent {
		return false
	}
	p.mu.Lock()
	client := p.torrent
	p.mu.Unlock()
	return client != nil && client.OwnsStream(u)
}
