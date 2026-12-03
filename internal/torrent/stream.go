package torrent

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const StreamPrefix = "/_mbbt/"

type streamKey struct {
	ID    string `json:"id"`
	Index int    `json:"index"`
}

type streamFile struct {
	streamKey
	File string
	Size int64
}

type streamServer struct {
	mu     sync.Mutex
	closed bool
	server *http.Server
	host   string
	files  map[string]streamFile
	slots  chan struct{}
}

func (c *Client) nativeStreamRequest(action string, key streamKey, offset int64, result any) error {
	request, _ := json.Marshal(struct {
		streamKey
		Action string `json:"action"`
		Offset int64  `json:"offset"`
	}{key, action, offset})
	response, err := c.Request(request)
	if err != nil {
		return err
	}
	return json.Unmarshal(response, result)
}

// OpenStream resolves a file from libtorrent's own metadata and, if necessary,
// starts the same persisted download that the transfer page controls.
func (c *Client) OpenStream(id string, index int) (string, error) {
	file := streamFile{streamKey: streamKey{id, index}}
	info := struct {
		File  string
		Size  int64
		Start bool
	}{}
	if err := c.nativeStreamRequest("streamInfo", file.streamKey, 0, &info); err != nil {
		return "", err
	}
	if info.Size <= 0 || !filepath.IsLocal(info.File) || !strings.HasPrefix(info.File, id+string(filepath.Separator)) {
		return "", errors.New("invalid BT stream file")
	}
	file.File, file.Size = info.File, info.Size
	if info.Start {
		var ignored json.RawMessage
		if err := c.nativeStreamRequest("start", file.streamKey, 0, &ignored); err != nil {
			return "", err
		}
	}
	s := &c.stream
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", errors.New("BT session closed")
	}
	if s.server == nil {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return "", err
		}
		s.host = listener.Addr().String()
		s.files = make(map[string]streamFile)
		s.slots = make(chan struct{}, 8)
		server := &http.Server{ReadHeaderTimeout: 3 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192}
		server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { c.serveStream(w, r) })
		s.server = server
		go func() { _ = server.Serve(listener) }()
	}
	for key, current := range s.files {
		if current.streamKey == file.streamKey {
			return "http://" + s.host + key, nil
		}
	}
	if len(s.files) >= 128 {
		// This only drops a lookup key. Already established readers can finish.
		for key := range s.files {
			delete(s.files, key)
			break
		}
	}
	path := StreamPrefix + rand.Text() + "/media"
	if ext := filepath.Ext(file.File); len(ext) <= 9 && strings.IndexFunc(ext, func(r rune) bool {
		return !(r == '.' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}) == -1 {
		path += ext
	}
	s.files[path] = file
	return "http://" + s.host + path, nil
}

func (c *Client) OwnsStream(u *url.URL) bool {
	s := &c.stream
	s.mu.Lock()
	defer s.mu.Unlock()
	_, exists := s.files[u.Path]
	return exists && u.Scheme == "http" && u.Host == s.host && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

func (c *Client) RemoveStreams(id string) {
	c.stream.mu.Lock()
	defer c.stream.mu.Unlock()
	for path, file := range c.stream.files {
		if file.ID == id {
			delete(c.stream.files, path)
		}
	}
}

func (c *Client) serveStream(w http.ResponseWriter, r *http.Request) {
	s := &c.stream
	s.mu.Lock()
	file, found := s.files[r.URL.Path]
	host, slots := s.host, s.slots
	s.mu.Unlock()
	if !found || r.Host != host || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.Method == http.MethodGet {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
	}
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(file.File)))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	reader := &streamReader{client: c, context: r.Context(), file: file}
	defer func() {
		if reader.local != nil {
			_ = reader.local.Close()
		}
	}()
	http.ServeContent(w, r, filepath.Base(file.File), time.Time{}, reader)
}

type streamReader struct {
	client   *Client
	context  context.Context
	file     streamFile
	offset   int64
	readyEnd int64
	local    *os.File
}

func (r *streamReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += r.offset
	case io.SeekEnd:
		offset += r.file.Size
	default:
		return r.offset, errors.New("invalid seek")
	}
	if offset < 0 {
		return r.offset, errors.New("invalid BT offset")
	}
	r.offset = offset
	r.readyEnd = offset
	return offset, nil
}

func (r *streamReader) Read(p []byte) (int, error) {
	if r.offset >= r.file.Size {
		return 0, io.EOF
	}
	if r.local != nil && r.offset < r.readyEnd {
		n, err := r.local.ReadAt(p[:min(int64(len(p)), r.readyEnd-r.offset)], r.offset)
		r.offset += int64(n)
		return n, err
	}
	ctx, cancel := context.WithTimeout(r.context, 25*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		var span struct{ Length int64 }
		if err := r.client.nativeStreamRequest("streamRange", r.file.streamKey, r.offset, &span); err != nil {
			return 0, err
		}
		if span.Length > 0 {
			if r.local == nil {
				root, err := os.OpenRoot(filepath.Join(r.client.directory, "downloads"))
				if err != nil {
					return 0, err
				}
				r.local, err = root.Open(r.file.File)
				root.Close()
				if err != nil {
					return 0, err
				}
				if info, err := r.local.Stat(); err != nil || !info.Mode().IsRegular() {
					return 0, errors.New("invalid BT payload")
				}
			}
			r.readyEnd = r.offset + span.Length
			n, err := r.local.ReadAt(p[:min(int64(len(p)), span.Length)], r.offset)
			r.offset += int64(n)
			return n, err
		}
		select {
		case <-time.After(120 * time.Millisecond):
		case <-ctx.Done():
		}
	}
	return 0, ctx.Err()
}
