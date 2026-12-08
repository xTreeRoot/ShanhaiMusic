package app

import (
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mygo-music/internal/music"
)

// mvProxy keeps request headers in Go and supports the media framework's range
// requests. Each video gets a private loopback URL that dies with its player.
type mvProxy struct {
	server      *http.Server
	url         string
	refreshable atomic.Bool
	mu          sync.Mutex
	selected    int
}

func videoRangeMatches(requestRange string, response *http.Response) bool {
	if !strings.HasPrefix(requestRange, "bytes=") {
		return false
	}
	wanted := strings.Split(strings.TrimPrefix(requestRange, "bytes="), "-")
	parts := strings.Fields(response.Header.Get("Content-Range"))
	if len(wanted) != 2 || len(parts) != 2 || parts[0] != "bytes" {
		return false
	}
	span, length, ok := strings.Cut(parts[1], "/")
	first, last, split := strings.Cut(span, "-")
	start, firstErr := strconv.ParseInt(first, 10, 64)
	end, lastErr := strconv.ParseInt(last, 10, 64)
	size, sizeErr := strconv.ParseInt(length, 10, 64)
	encoding := response.Header.Get("Content-Encoding")
	if !ok || !split || firstErr != nil || lastErr != nil || sizeErr != nil || start < 0 || end < start || end >= size ||
		response.ContentLength >= 0 && response.ContentLength != end-start+1 || encoding != "" && encoding != "identity" {
		return false
	}
	if wanted[0] == "" {
		suffix, err := strconv.ParseInt(wanted[1], 10, 64)
		return err == nil && suffix > 0 && start == max(0, size-suffix) && end == size-1
	}
	wantedStart, err := strconv.ParseInt(wanted[0], 10, 64)
	if err != nil || wantedStart != start {
		return false
	}
	if wanted[1] == "" {
		return end == size-1
	}
	wantedEnd, err := strconv.ParseInt(wanted[1], 10, 64)
	return err == nil && end == min(wantedEnd, size-1)
}

func newMVProxy(stream *music.VideoStream) (*mvProxy, error) {
	if stream == nil {
		return nil, errors.New("mv: no video stream")
	}
	u, err := url.Parse(stream.URL)
	if err != nil || u.Host == "" || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
		return nil, errors.New("mv: invalid video URL")
	}
	addresses := []string{stream.URL}
	for _, address := range stream.BackupURLs {
		backup, err := url.Parse(address)
		if err != nil || backup.Host == "" || backup.User != nil ||
			backup.Scheme != u.Scheme && !(u.Scheme == "http" && backup.Scheme == "https") {
			return nil, errors.New("mv: invalid backup video URL")
		}
		if !slices.Contains(addresses, address) {
			addresses = append(addresses, address)
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	path := "/" + rand.Text() + "/video.mp4"
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second}
	p := &mvProxy{server: server, url: "http://" + listener.Addr().String() + path, selected: -1}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		// Pick a working address before exposing bytes, then pin every range
		// to that address so renditions from different CDNs are never mixed.
		p.mu.Lock()
		var res *http.Response
		var err error
		chosen, accepted := -1, false
		for i, address := range addresses {
			if p.selected >= 0 && i != p.selected {
				continue
			}
			var req *http.Request
			req, err = http.NewRequestWithContext(r.Context(), r.Method, address, nil)
			if err != nil {
				break
			}
			req.Header.Set("User-Agent", music.Agent)
			headers := map[string]string{}
			for key, value := range stream.Headers {
				if req.URL.Host == u.Host || strings.EqualFold(key, "User-Agent") || strings.EqualFold(key, "Referer") {
					headers[key] = value
					req.Header.Set(key, value)
				}
			}
			req.Header.Set("Accept-Encoding", "identity")
			for _, key := range []string{"Range", "If-Range"} {
				if value := r.Header.Get(key); value != "" {
					req.Header.Set(key, value)
				}
			}
			res, err = music.HeadersStay(http.DefaultClient, req.URL.Hostname(), headers).Do(req)
			failed := err != nil
			if res != nil {
				failed = res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 404 || res.StatusCode == 410 || res.StatusCode >= 500 ||
					strings.Contains(strings.ToLower(res.Header.Get("Content-Type")), "text/html") ||
					(res.StatusCode == http.StatusPartialContent || res.Header.Get("Content-Range") != "") && !videoRangeMatches(r.Header.Get("Range"), res)
			}
			chosen, accepted = i, !failed && res != nil && (res.StatusCode == 200 || res.StatusCode == 206)
			if !failed || p.selected >= 0 || i == len(addresses)-1 || r.Context().Err() != nil {
				break
			}
			if res != nil {
				res.Body.Close()
				res = nil
			}
		}
		if accepted && r.Method == http.MethodGet {
			p.selected = chosen
		}
		p.mu.Unlock()
		if err != nil {
			if r.Context().Err() == nil {
				p.refreshable.Store(true)
			}
			http.Error(w, "Could not load video", http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		if res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 410 || res.StatusCode >= 500 {
			p.refreshable.Store(true)
		}
		if (res.StatusCode == 206 || res.Header.Get("Content-Range") != "") && !videoRangeMatches(r.Header.Get("Range"), res) ||
			strings.Contains(strings.ToLower(res.Header.Get("Content-Type")), "text/html") {
			p.refreshable.Store(true)
			http.Error(w, "Invalid media range", http.StatusBadGateway)
			return
		}
		for _, key := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
			if value := res.Header.Get(key); value != "" {
				w.Header().Set(key, value)
			}
		}
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", "video/mp4")
		}
		w.Header().Set("Cache-Control", "no-store")
		status := res.StatusCode
		if status == http.StatusOK && res.Header.Get("Content-Range") != "" && videoRangeMatches(r.Header.Get("Range"), res) {
			status = http.StatusPartialContent
		}
		w.WriteHeader(status)
		if r.Method == http.MethodGet {
			if _, err := io.Copy(w, res.Body); err != nil && r.Context().Err() == nil {
				p.refreshable.Store(true)
			}
		}
	})
	go server.Serve(listener)
	return p, nil
}

func (p *mvProxy) Close() {
	if p != nil {
		_ = p.server.Close()
	}
}
