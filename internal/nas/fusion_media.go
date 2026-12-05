package nas

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mygo-music/internal/edge"
	"mygo-music/internal/fusion"
	"mygo-music/internal/music"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (u *user) localDevice() string {
	if u.node != nil && u.node.Sync.Authorized() {
		return u.node.Sync.FusionDevice()
	}
	return u.deviceID
}
func (u *user) resolveFusionTracks(input []fusion.Track) ([]fusion.Track, error) {
	out := append([]fusion.Track(nil), input...)
	for i, tr := range out {
		if tr.Source != "local" {
			tr.Media = nil
			tr.Artwork = fusion.PublicArtwork(tr.Artwork)
			out[i] = tr
			continue
		}
		if tr.Device != "" && tr.Device != "nas" && tr.Device != u.deviceID && tr.Device != u.localDevice() {
			return nil, errors.New("only this device's indexed local media can be added")
		}
		actual, ok := u.local.TrackByID(tr.ID)
		if !ok {
			return nil, errors.New("local track is no longer indexed")
		}
		out[i] = fusion.Track{Ref: fusion.Ref{Source: "local", ID: actual.ID, Device: u.localDevice()}, Title: actual.Name, Artist: actual.ArtistNames(), Duration: actual.Duration, Kind: "audio"}
	}
	return out, nil
}
func (u *user) shareFusionMedia(ctx context.Context, tracks []fusion.Track) (fusion.Library, error) {
	if u.node == nil || !u.node.Sync.Authorized() || len(tracks) != 1 {
		return fusion.Library{}, errors.New("bind a node and select one indexed local track")
	}
	resolved, err := u.resolveFusionTracks(tracks)
	if err != nil {
		return fusion.Library{}, err
	}
	track := resolved[0]
	service := u.node.Sync
	doc, err := service.FusionLibrary(ctx, nil)
	if err != nil {
		return doc, err
	}
	found := false
	for _, list := range doc.Playlists {
		for _, tr := range list.Tracks {
			if tr.Ref == track.Ref {
				found = true
				if tr.Media != nil {
					return doc, nil
				}
			}
		}
	}
	if !found {
		return doc, fusion.ErrMissing
	}
	stream, err := u.local.Stream(track.ID, "")
	if err != nil {
		return doc, err
	}
	path, ok := music.PathOf(stream.URL)
	if !ok {
		return doc, fusion.ErrInvalid
	}
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	file, err := os.Open(path)
	if err != nil {
		return doc, err
	}
	defer file.Close()
	ref, err := service.UploadDeviceBackup(ctx, file, "desktop", 0)
	if err != nil {
		return doc, err
	}
	media := fusion.Media{Index: ref.Index, Platform: ref.Platform, Created: ref.Created, Bytes: ref.Bytes, SHA256: ref.SHA256, Extension: extension}
	clean := func() {
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = service.DeleteDeviceBackup(c, ref)
	}
	if !media.Valid() {
		clean()
		return doc, fusion.ErrInvalid
	}
	used := false
	doc, err = service.FusionLibrary(ctx, func(l *fusion.Library) error {
		has := false
		for i := range l.Playlists {
			for j := range l.Playlists[i].Tracks {
				tr := &l.Playlists[i].Tracks[j]
				if tr.Ref == track.Ref {
					has = true
					if tr.Media == nil {
						tr.Media = &media
						used = true
					}
				}
			}
		}
		if !has {
			return fusion.ErrMissing
		}
		return nil
	})
	if err != nil || !used {
		clean()
	}
	return doc, err
}
func (u *user) sharedFusionMedia(ctx context.Context, device, id string) (mediaGrant, error) {
	if u.node == nil || !u.node.Sync.Authorized() {
		return mediaGrant{}, errors.New("bind the matching node to read shared local media")
	}
	// A browser supplies identity only. Encryption metadata must come from the
	// authenticated node record, never from user-provided URLs/indexes/paths.
	doc, err := u.node.Sync.FusionLibrary(ctx, nil)
	if err != nil {
		return mediaGrant{}, err
	}
	var match *fusion.Media
	for _, list := range doc.Playlists {
		for _, tr := range list.Tracks {
			if tr.Source == "local" && tr.Device == device && tr.ID == id {
				match = tr.Media
				break
			}
		}
	}
	if match == nil || !match.Valid() {
		return mediaGrant{}, errors.New("this local file has not been explicitly shared by its owning device")
	}
	directory := filepath.Join(u.dir, "local", "shared")
	if err = os.MkdirAll(directory, 0700); err != nil {
		return mediaGrant{}, err
	}
	if err = requireDisk(directory, match.Bytes*2); err != nil {
		return mediaGrant{}, err
	}
	path := filepath.Join(directory, match.SHA256+"."+match.Extension)
	validCached := false
	if file, e := os.Open(path); e == nil {
		hash := sha256.New()
		n, err := io.Copy(hash, file)
		file.Close()
		validCached = err == nil && n == match.Bytes && hex.EncodeToString(hash.Sum(nil)) == match.SHA256
	}
	if !validCached {
		tmp, e := os.CreateTemp(directory, ".download-")
		if e != nil {
			return mediaGrant{}, e
		}
		defer os.Remove(tmp.Name())
		ref := edge.DeviceBackupReference{Index: match.Index, Platform: match.Platform, Created: match.Created, Bytes: match.Bytes, SHA256: match.SHA256}
		e = u.node.Sync.DownloadDeviceBackup(ctx, hex.EncodeToString([]byte(device)), ref, io.Writer(tmp))
		e = errors.Join(e, tmp.Close())
		if e != nil {
			return mediaGrant{}, e
		}
		if e = os.Rename(tmp.Name(), path); e != nil {
			return mediaGrant{}, e
		}
	}
	return mediaGrant{address: (&url.URL{Scheme: "file", Path: path}).String(), source: "local", kind: "audio"}, nil
}
