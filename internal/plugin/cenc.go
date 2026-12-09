package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mygo-music/internal/cenc"
	"mygo-music/internal/music"
)

type audioEncryption struct {
	Scheme string `json:"scheme"`
	Key    string `json:"key"`
}

const cencAudioLimit = 16 << 20

// Only the source interprets its grant; preparation accepts standard CENC AAC.
// Keys stay in memory and never enter Stream, cache metadata or diagnostics.
func (p *Plugin) prepareCENCAudio(s *music.Stream, encryption *audioEncryption) error {
	key, err := hex.DecodeString(encryption.Key)
	if encryption.Scheme != "cenc" || s.Type != "m4a" || err != nil || len(key) != 16 || s.Size > cencAudioLimit {
		return errors.New("unsupported encrypted audio container or key")
	}
	check := func(target *url.URL) error {
		if target.Scheme != "https" || target.Hostname() == "" || target.User != nil || !p.manifest.Permissions.reaches(target.Hostname()) {
			return errors.New("encrypted audio URL is outside the plugin's HTTPS permissions")
		}
		return nil
	}
	origin, err := url.Parse(s.URL)
	if err != nil {
		return errors.New("invalid encrypted audio URL")
	}
	if err = check(origin); err != nil {
		return err
	}
	p.mediaMu.Lock()
	defer p.mediaMu.Unlock()
	if p.retired.Load() {
		return errors.New("plugin runtime was replaced")
	}
	identity, _ := json.Marshal([]any{s.URL, s.Headers, encryption.Key})
	digest := sha256.Sum256(identity)
	// This is a bounded, recreatable cache within the plugin's own partition.
	directory := filepath.Join(p.data, "cache", "cenc-audio")
	path := filepath.Join(directory, hex.EncodeToString(digest[:])+".m4a")
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= cencAudioLimit {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
		s.URL, s.Headers, s.Size = (&url.URL{Scheme: "file", Path: path}).String(), nil, info.Size()
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	req.Header.Set("User-Agent", music.Agent)
	for name, value := range s.Headers {
		req.Header.Set(name, value)
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Del("Range")
	req.Header.Del("If-Range")
	client := *music.HeadersStay(http.DefaultClient, origin.Hostname(), s.Headers)
	redirect := client.CheckRedirect
	client.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many audio redirects")
		}
		if err := check(request.URL); err != nil {
			return err
		}
		if redirect != nil {
			return redirect(request, via)
		}
		return nil
	}
	response, err := client.Do(req)
	if err != nil {
		// URL-bearing network errors may contain signed grants. Report only
		// their category without logging the signed URL.
		var requestError *url.Error
		if errors.As(err, &requestError) {
			return fmt.Errorf("could not fetch authorized encrypted audio (%T)", requestError.Err)
		}
		return errors.New("could not fetch authorized encrypted audio")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength > cencAudioLimit {
		return errors.New("authorized encrypted audio response is unavailable or too large")
	}
	bytes, err := io.ReadAll(io.LimitReader(response.Body, cencAudioLimit+1))
	if err != nil || len(bytes) > cencAudioLimit {
		return errors.New("authorized encrypted audio was interrupted or too large")
	}
	clear, err := cenc.Decode(bytes, key)
	if err != nil {
		return err
	}
	p.dataWrite.Lock()
	defer p.dataWrite.Unlock()
	if p.retired.Load() {
		return errors.New("plugin runtime was replaced")
	}
	if err = os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, ".audio-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(clear)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(file.Name(), path)
	}
	if err != nil {
		return err
	}
	s.URL, s.Headers, s.Size = (&url.URL{Scheme: "file", Path: path}).String(), nil, int64(len(clear))
	pruneCENCAudio(directory, path)
	return nil
}

func pruneCENCAudio(directory, current string) {
	entries, _ := os.ReadDir(directory)
	type row struct {
		name string
		info os.FileInfo
	}
	var files []row
	var total int64
	for _, entry := range entries {
		name := entry.Name()
		if len(name) != 68 || !strings.HasSuffix(name, ".m4a") {
			continue
		}
		if _, err := hex.DecodeString(name[:64]); err != nil {
			continue
		}
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			files = append(files, row{name, info})
			total += info.Size()
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].info.ModTime().Before(files[j].info.ModTime()) })
	for _, file := range files {
		path := filepath.Join(directory, file.name)
		if total <= 256<<20 {
			break
		}
		if path != current && time.Since(file.info.ModTime()) > time.Hour && os.Remove(path) == nil {
			total -= file.info.Size()
		}
	}
}
