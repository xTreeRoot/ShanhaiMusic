package nas

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mygo-music/internal/cenc"
	"mygo-music/internal/music"
	"mygo-music/internal/plugin"
)

const preparedAudioScheme = "shanhai-prepared-audio"
const preparedAudioCapacity = 8 // At most128MiB, process memory only; never DATA/backup.

// preparedEpochKey binds authorization before plugin JS resolves its stream.
type preparedEpochKey struct{}

type preparedAudio struct {
	owner    *user
	plugin   *plugin.Plugin
	source   string
	identity [32]byte
	data     []byte
	expires  time.Time
	touched  time.Time
}

func (s *Server) bindPlugin(u *user, p *plugin.Plugin) {
	s.bindWebSignIn(u, p)
	p.OnCENCAudio(func(ctx context.Context, stream *music.Stream) (*music.Stream, error) {
		return s.prepareCENC(ctx, u, p, stream)
	})
}

// preparedBytes checks a host-created, source/user/instance-bound memory handle.
// A plugin cannot supply this scheme itself; its raw Stream validation rejects it.
func (s *Server) preparedBytes(u *user, g mediaGrant) ([]byte, bool) {
	address, err := url.Parse(g.address)
	if err != nil || address.Scheme != preparedAudioScheme || len(address.Host) != 64 || address.Path != "" || address.User != nil || address.RawQuery != "" || address.Fragment != "" {
		return nil, false
	}
	s.preparedMu.Lock()
	defer s.preparedMu.Unlock()
	entry, ok := s.prepared[address.Host]
	if !ok || entry.owner != u || entry.source != g.source || u.plugins[g.source] != entry.plugin || time.Now().After(entry.expires) {
		return nil, false
	}
	entry.touched = time.Now()
	s.prepared[address.Host] = entry
	return entry.data, true
}

func (s *Server) forgetPrepared(u *user, source string) {
	s.preparedMu.Lock()
	u.preparedEpoch.Add(1)
	defer s.preparedMu.Unlock()
	for id, entry := range s.prepared {
		if entry.owner == u && (source == "" || entry.source == source) {
			delete(s.prepared, id)
		}
	}
}

// fetchCENC validates every hop before sending it, uses the same header scoping
// as other media, never logs URLs/keys/headers, and never reads beyond16MiB.
func fetchCENC(ctx context.Context, input *music.Stream, client *http.Client, validate func(string) error) ([]byte, error) {
	if input.Encryption == nil || input.Encryption.Scheme != "cenc" || input.Type != "m4a" {
		return nil, cenc.ErrInvalid
	}
	key, err := cenc.Key(input.Encryption.Key)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	check := func(raw string) error {
		address, err := url.Parse(raw)
		if err != nil || address.Scheme != "https" || address.Host == "" || address.User != nil || address.Fragment != "" {
			return errors.New("authorized encrypted audio requires a permitted HTTPS origin")
		}
		return validate(raw)
	}
	if err := check(input.URL); err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, "GET", input.URL, nil)
	if err != nil {
		return nil, errors.New("invalid authorized audio request")
	}
	request.Header.Set("User-Agent", music.Agent)
	for name, value := range input.Headers {
		switch strings.ToLower(name) {
		case "host", "content-length", "connection", "transfer-encoding", "upgrade", "proxy-authorization", "proxy-authenticate", "trailer", "te", "range", "if-range", "accept-encoding":
			continue
		}
		request.Header.Set(name, value)
	}
	request.Header.Set("Accept-Encoding", "identity")
	origin, _ := url.Parse(input.URL)
	client = music.HeadersStay(client, origin.Hostname(), input.Headers)
	copy := *client
	prior := copy.CheckRedirect
	copy.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 8 {
			return errors.New("authorized audio redirect limit reached")
		}
		if err := check(next.URL.String()); err != nil {
			return err
		}
		if prior != nil {
			return prior(next, via)
		}
		return nil
	}
	response, err := copy.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("authorized audio fetch or redirect failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength > cenc.MaxBytes || response.Header.Get("Content-Encoding") != "" && response.Header.Get("Content-Encoding") != "identity" {
		return nil, errors.New("authorized audio response is unavailable or exceeds16MiB")
	}
	inputBytes, err := io.ReadAll(io.LimitReader(response.Body, cenc.MaxBytes+1))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || len(inputBytes) > cenc.MaxBytes {
		return nil, errors.New("authorized audio body failed or exceeds16MiB")
	}
	return cenc.Decode(ctx, inputBytes, key)
}

func (s *Server) prepareCENC(ctx context.Context, u *user, p *plugin.Plugin, input *music.Stream) (*music.Stream, error) {
	g := mediaGrant{source: p.Info().ID, address: input.URL, kind: "audio"}
	transport := s.transport(u, g)
	defer transport.CloseIdleConnections()
	return s.prepareCENCUsing(ctx, u, p, input, &http.Client{Transport: transport})
}

func (s *Server) prepareCENCUsing(ctx context.Context, u *user, p *plugin.Plugin, input *music.Stream, client *http.Client) (*music.Stream, error) {
	epoch, bound := ctx.Value(preparedEpochKey{}).(uint64)
	if !bound {
		epoch = u.preparedEpoch.Load()
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	stop := context.AfterFunc(s.jobContext, cancel)
	defer stop()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if epoch != u.preparedEpoch.Load() {
		return nil, errors.New("audio authorization changed; resolve playback again")
	}
	// Only a digest is retained. The key, source URL and headers never enter the
	// prepared cache or a state/backup/log file.
	identityJSON, _ := json.Marshal(input)
	identity := sha256.Sum256(identityJSON)
	clear(identityJSON)
	resolved := func(id string, size int) *music.Stream {
		return &music.Stream{URL: preparedAudioScheme + "://" + id, Type: "m4a", Quality: input.Quality, BitRate: input.BitRate, Size: int64(size), Peak: input.Peak, Gain: input.Gain}
	}
	s.preparedMu.Lock()
	for id, entry := range s.prepared {
		if time.Now().After(entry.expires) {
			delete(s.prepared, id)
		} else if entry.owner == u && entry.plugin == p && entry.identity == identity {
			if s.jobContext.Err() != nil || ctx.Err() != nil || epoch != u.preparedEpoch.Load() {
				s.preparedMu.Unlock()
				return nil, context.Canceled
			}
			entry.touched = time.Now()
			s.prepared[id] = entry
			s.preparedMu.Unlock()
			return resolved(id, len(entry.data)), nil
		}
	}
	s.preparedMu.Unlock()
	select {
	case s.cencSlots <- struct{}{}:
		defer func() { <-s.cencSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
		return nil, errors.New("two authorized audio preparations are already active")
	}
	g := mediaGrant{source: p.Info().ID, address: input.URL, kind: "audio"}
	data, err := fetchCENC(ctx, input, client, func(raw string) error {
		candidate := g
		candidate.address = raw
		if s.authorize(u, candidate) != nil {
			return errors.New("authorized audio origin is outside the plugin permission")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.preparedMu.Lock()
	defer s.preparedMu.Unlock()
	if s.jobContext.Err() != nil || ctx.Err() != nil || epoch != u.preparedEpoch.Load() {
		return nil, context.Canceled
	}
	if len(s.prepared) >= preparedAudioCapacity {
		oldest := ""
		for id, entry := range s.prepared {
			if oldest == "" || entry.touched.Before(s.prepared[oldest].touched) {
				oldest = id
			}
		}
		delete(s.prepared, oldest)
	}
	id := randomID()
	s.prepared[id] = preparedAudio{owner: u, plugin: p, source: p.Info().ID, identity: identity, data: data, expires: time.Now().Add(6 * time.Hour), touched: time.Now()}
	return resolved(id, len(data)), nil
}
