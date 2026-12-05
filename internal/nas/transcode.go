package nas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type transcodeJob struct {
	root   string
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

func (j *transcodeJob) close() { j.once.Do(j.cancel); <-j.done; os.RemoveAll(j.root) }

// startTranscode keeps libVLC behind a capability relay, so decoder requests
// retain the same plugin permissions, proxy policy and redirect/header checks.
func (s *Server) startTranscode(u *user, g mediaGrant) (mediaGrant, error) {
	if s.cfg.VLCLibrary == "" {
		return mediaGrant{}, errors.New("this build has no packaged VLC runtime")
	}
	u.transcodeStart.Lock()
	defer u.transcodeStart.Unlock()
	u.transcodeMu.Lock()
	oldJobs := []*transcodeJob{}
	for id, job := range u.transcodes {
		if strings.HasSuffix(id, "-"+g.kind) {
			oldJobs = append(oldJobs, job)
			delete(u.transcodes, id)
		}
	}
	u.transcodeMu.Unlock()
	for _, job := range oldJobs {
		job.close()
	}
	select {
	case s.transcodeSlots <- struct{}{}:
	default:
		return mediaGrant{}, errors.New("two VLC conversions are already active")
	}
	owned := true
	defer func() {
		if owned {
			<-s.transcodeSlots
		}
	}()
	if err := requireDisk(u.dir, 512<<20); err != nil {
		return mediaGrant{}, err
	}
	root, err := os.MkdirTemp(filepath.Join(u.dir, "staging"), "vlc-")
	if err != nil {
		return mediaGrant{}, err
	}
	ctx, cancel := context.WithTimeout(s.jobContext, 2*time.Hour)
	job := &transcodeJob{root: root, cancel: cancel, done: make(chan struct{})}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		cancel()
		os.RemoveAll(root)
		return mediaGrant{}, err
	}
	relayKey := randomID()
	u.mu.RLock()
	grantURL, err := s.grant(u, g)
	u.mu.RUnlock()
	if err != nil {
		listener.Close()
		cancel()
		os.RemoveAll(root)
		return mediaGrant{}, err
	}
	relay := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != listener.Addr().String() || !strings.HasPrefix(r.URL.Path, "/"+relayKey+"/media/") || r.URL.RawQuery != "" || (r.Method != "GET" && r.Method != "HEAD") {
			http.NotFound(w, r)
			return
		}
		s.media(w, r, u, strings.TrimPrefix(r.URL.Path, "/"+relayKey+"/media/"))
	})}
	go func() { _ = relay.Serve(listener) }()
	executable, err := os.Executable()
	if err != nil {
		relay.Close()
		cancel()
		os.RemoveAll(root)
		return mediaGrant{}, err
	}
	command := exec.CommandContext(ctx, executable, "--vlc-worker")
	configureLoginProcess(command)
	payload, _ := json.Marshal(map[string]string{"Library": s.cfg.VLCLibrary, "Input": "http://" + listener.Addr().String() + "/" + relayKey + "/media/" + strings.TrimPrefix(grantURL, "./media/"), "Output": root})
	command.Stdin = bytes.NewReader(payload)
	command.Stdout = io.Discard
	command.Stderr = io.Discard
	if err = command.Start(); err != nil {
		relay.Close()
		cancel()
		os.RemoveAll(root)
		return mediaGrant{}, errors.New("cannot start VLC conversion worker")
	}
	owned = false
	go func() {
		defer close(job.done)
		defer func() { <-s.transcodeSlots }()
		defer relay.Close()
		_ = command.Wait()
	}()
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-job.done:
				return
			case <-ctx.Done():
				return
			case <-tick.C:
				var size int64
				_ = filepath.WalkDir(root, func(_ string, entry os.DirEntry, e error) error {
					if e == nil && !entry.IsDir() {
						if info, e := entry.Info(); e == nil {
							size += info.Size()
						}
					}
					return nil
				})
				free, e := availableDisk(root)
				if size > 512<<20 || e != nil || free < 512<<20 {
					cancel()
					return
				}
			}
		}
	}()
	id := randomID() + "-" + g.kind
	u.transcodeMu.Lock()
	u.transcodes[id] = job
	u.transcodeMu.Unlock()
	remove := func() { job.close(); u.transcodeMu.Lock(); delete(u.transcodes, id); u.transcodeMu.Unlock() }
	ready := time.NewTicker(50 * time.Millisecond)
	defer ready.Stop()
	timeout := time.NewTimer(45 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-ctx.Done():
			remove()
			return mediaGrant{}, errors.New("VLC conversion canceled")
		case <-ready.C:
			if stat, e := os.Stat(filepath.Join(root, "index.m3u8")); e == nil && stat.Size() > 0 {
				return mediaGrant{address: (&url.URL{Scheme: "file", Path: filepath.Join(root, "index.m3u8")}).String(), source: g.source, kind: g.kind, transcode: id}, nil
			}
		case <-job.done:
			if stat, e := os.Stat(filepath.Join(root, "index.m3u8")); e == nil && stat.Size() > 0 {
				return mediaGrant{address: (&url.URL{Scheme: "file", Path: filepath.Join(root, "index.m3u8")}).String(), source: g.source, kind: g.kind, transcode: id}, nil
			}
			remove()
			return mediaGrant{}, errors.New("VLC could not convert this media")
		case <-timeout.C:
			remove()
			return mediaGrant{}, errors.New("VLC did not produce a playable segment within 45 seconds")
		}
	}
}
func (u *user) transcodeRoot(g mediaGrant) string {
	if g.transcode == "" {
		return ""
	}
	u.transcodeMu.Lock()
	defer u.transcodeMu.Unlock()
	j := u.transcodes[g.transcode]
	if j == nil {
		return ""
	}
	address, e := url.Parse(g.address)
	if e != nil || address.Scheme != "file" || address.Host != "" || address.RawQuery != "" || address.Fragment != "" {
		return ""
	}
	_, e = withinRoot(j.root, address.Path)
	if e != nil {
		return ""
	}
	return j.root
}

func (u *user) transcodeFile(g mediaGrant) bool { return u.transcodeRoot(g) != "" }
