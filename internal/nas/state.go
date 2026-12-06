package nas

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"mygo-music/internal/discoveryprefs"
	"mygo-music/internal/edge"
	"mygo-music/internal/fusion"
	"mygo-music/internal/local"
	"mygo-music/internal/music"
	"mygo-music/internal/plugin"
	"mygo-music/internal/pluginprefs"
)

type State struct {
	Version        int                 `json:"version"`
	Settings       map[string]string   `json:"settings"`
	Queue          []music.Track       `json:"queue"`
	Order          []int               `json:"order,omitempty"`
	Continuation   *queueContinuation  `json:"continuation,omitempty"`
	SourceContexts map[string]string   `json:"sourceContexts,omitempty"`
	PlaylistOrders map[string][]string `json:"playlistOrders,omitempty"`
	SessionWrite   *sessionLease       `json:"sessionWrite,omitempty"`
	Index          int                 `json:"index"`
	Position       float64             `json:"position"`
	Favorites      []music.Track       `json:"favorites"`
	History        []music.Track       `json:"history"`
	Fusion         fusion.Library      `json:"fusion"`
	Disabled       map[string]bool     `json:"disabled"`
}

type user struct {
	deviceID       string
	preparedEpoch  atomic.Uint64
	network        atomic.Pointer[appNetwork]
	networkMu      sync.Mutex
	lifecycle      sync.RWMutex
	transcodeStart sync.Mutex
	transcodeMu    sync.Mutex
	transcodes     map[string]*transcodeJob
	backups        map[string]*backupStage
	nodeMu         sync.Mutex
	nodes          *edge.Nodes
	node           *edge.Node
	discoveryPrefs *discoveryprefs.Store
	discoveryDoc   discoveryprefs.Document
	discoveryMu    sync.RWMutex
	pluginPrefs    *pluginprefs.Store
	preferences    pluginprefs.Document
	dir            string
	mu             sync.RWMutex
	local          *local.Source
	plugins        map[string]*plugin.Plugin
	stateMu        sync.Mutex
	state          State
	grantsMu       sync.Mutex
	grants         map[string]mediaGrant
	promptMu       sync.Mutex
	prompts        map[string]*signIn
	installMu      sync.Mutex
	pending        map[string]*plugin.Pending
}

func emptyState() State {
	return State{Version: 1, Settings: map[string]string{}, Queue: []music.Track{}, Index: -1, Favorites: []music.Track{}, History: []music.Track{}, Fusion: fusion.Empty(), Disabled: map[string]bool{}}
}

// A play order is a permutation of queue entry indices, not track identities:
// listeners may deliberately queue the same track more than once.
func validQueueOrder(order []int, length int) bool {
	if len(order) != length {
		return false
	}
	seen := make([]bool, length)
	for _, index := range order {
		if index < 0 || index >= length || seen[index] {
			return false
		}
		seen[index] = true
	}
	return true
}

func queueOrder(state State) []int {
	if validQueueOrder(state.Order, len(state.Queue)) {
		return state.Order
	}
	order := make([]int, len(state.Queue))
	for index := range order {
		order[index] = index
	}
	return order
}

func (s *Server) user(subject string) (*user, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errors.New("server closed")
	}
	if u := s.users[subject]; u != nil {
		return u, nil
	}
	if len(s.users) >= 64 {
		return nil, errors.New("user capacity reached")
	}
	sum := sha256.Sum256([]byte(subject))
	dir := filepath.Join(s.cfg.DataDir, "users", hex.EncodeToString(sum[:]))
	for _, name := range []string{"local", "uploads", "plugins", "plugin-data", "staging"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0700); err != nil {
			return nil, err
		}
	}
	u := &user{transcodes: map[string]*transcodeJob{}, dir: dir, state: emptyState(), plugins: map[string]*plugin.Plugin{}, grants: map[string]mediaGrant{}, prompts: map[string]*signIn{}, pending: map[string]*plugin.Pending{}, backups: map[string]*backupStage{}}
	identityPath := filepath.Join(dir, "device-id")
	identity, identityErr := os.ReadFile(identityPath)
	if os.IsNotExist(identityErr) {
		identity = []byte(randomID())
		identityErr = os.WriteFile(identityPath, identity, 0600)
	}
	if identityErr != nil {
		return nil, identityErr
	}
	if len(identity) != 64 {
		return nil, errors.New("invalid private device identity")
	}
	u.deviceID = string(identity)
	data, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err == nil {
		if err = json.Unmarshal(data, &u.state); err != nil {
			return nil, err
		}
		if u.state.Version != 1 || u.state.Settings == nil || u.state.Disabled == nil || u.state.Fusion.Validate() != nil {
			return nil, errors.New("invalid saved state")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if err := u.loadPreferences(); err != nil {
		return nil, err
	}
	if err := u.loadDiscoveryPreferences(); err != nil {
		return nil, err
	}
	if err := u.loadNetwork(); err != nil {
		return nil, err
	}
	if err := u.loadNode(); err != nil {
		return nil, err
	}
	u.local = local.New(filepath.Join(dir, "local"))
	u.local.AddFolders(filepath.Join(dir, "uploads"))
	for _, p := range plugin.Discover(filepath.Join(dir, "plugins"), filepath.Join(dir, "plugin-data")) {
		if p.Info().ID == local.ID {
			p.Close()
			continue
		}
		p.SetHTTPTransport(u.networkTransport())
		s.bindPlugin(u, p)
		u.plugins[p.Info().ID] = p
	}
	if err := u.ensureCatalogContexts(); err != nil {
		for _, p := range u.plugins {
			p.Close()
		}
		u.local.StopScanning()
		return nil, err
	}
	s.users[subject] = u
	return u, nil
}

func atomicJSON(name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".state-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), name)
}
func (u *user) snapshot() State {
	u.stateMu.Lock()
	defer u.stateMu.Unlock()
	b, _ := json.Marshal(u.state)
	var s State
	_ = json.Unmarshal(b, &s)
	return s
}
func (u *user) change(edit func(*State) error) error {
	u.stateMu.Lock()
	defer u.stateMu.Unlock()
	b, _ := json.Marshal(u.state)
	var next State
	_ = json.Unmarshal(b, &next)
	if err := edit(&next); err != nil {
		return err
	}
	if err := next.Fusion.Validate(); err != nil {
		return err
	}
	if err := atomicJSON(filepath.Join(u.dir, "state.json"), next); err != nil {
		return err
	}
	u.state = next
	return nil
}
func (u *user) source(id string) music.Source {
	if id == local.ID {
		return u.local
	}
	u.stateMu.Lock()
	disabled := u.state.Disabled[id]
	u.stateMu.Unlock()
	if disabled {
		return nil
	}
	p := u.plugins[id]
	if p == nil {
		return nil
	}
	return p
}
func (u *user) record(t music.Track) error {
	return u.change(func(s *State) error {
		s.History = slices.DeleteFunc(s.History, func(old music.Track) bool { return old.ID == t.ID && old.Source == t.Source })
		s.History = append([]music.Track{t}, s.History...)
		if len(s.History) > 200 {
			s.History = s.History[:200]
		}
		return nil
	})
}
