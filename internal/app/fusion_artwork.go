package app

import "mygo-music/internal/fusion"

// refreshFusionArtwork keeps current plugin artwork local, including signed
// image URLs that must not be written to the shared library document.
func (a *app) refreshFusionArtwork() {
	if a.fusion.doc == nil {
		return
	}
	links := append([]fusion.Link(nil), a.fusion.doc.Links...)
	backend := a.fusionBackend()
	document := a.fusion.doc
	sources := backend.sources
	needed := map[string]bool{}
	for _, link := range links {
		needed[link.Source] = true
	}
	go func() {
		images := map[fusion.Ref]string{}
		for source, provider := range sources {
			if !needed[source] || !provider.playlists {
				continue
			}
			lists, err := provider.source.Playlists()
			if err != nil {
				continue
			}
			for _, list := range lists {
				if list.ImageURL != "" {
					images[fusion.Ref{Source: source, ID: list.ID}] = list.ImageURL
				}
			}
		}
		for _, link := range links {
			if images[link.Ref] != "" || link.Artwork != "" {
				continue
			}
			provider, ok := sources[link.Source]
			if !ok {
				continue
			}
			page, err := provider.source.Playlist(link.ID)
			if err != nil || page == nil {
				continue
			}
			images[link.Ref] = page.ImageURL
			if images[link.Ref] == "" {
				for _, track := range page.Tracks {
					if track.Album.ImageURL != "" {
						images[link.Ref] = track.Album.ImageURL
						break
					}
				}
			}
		}
		a.post(func() {
			if a.fusion.doc != document || a.edge.service != backend.service {
				return
			}
			current := a.fusionBackend().sources
			for id := range needed {
				if current[id].source != sources[id].source {
					return
				}
			}
			a.fusion.artwork = images
		})
	}()
}
