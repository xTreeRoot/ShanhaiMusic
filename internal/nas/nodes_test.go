package nas

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"mygo-music/internal/fusion"
	"mygo-music/internal/music"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNodeTLSBindingEncryptedPreferenceAndFusionSyncAcrossUsersAndRestart(t *testing.T) {
	var mu sync.Mutex
	records := map[string][]byte{}
	tags := map[string]string{}
	serial := uint64(0)
	joins := uint64(0)
	key := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/join" {
			var req map[string]string
			json.NewDecoder(r.Body).Decode(&req)
			if req["password"] != "fixture-only-password" || r.Header.Get("Authorization") != "" {
				t.Error("bad join contract")
			}
			joins++
			id := make([]byte, 16)
			binary.BigEndian.PutUint64(id, joins)
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(map[string]any{"device_id": base64.RawURLEncoding.EncodeToString(id), "space_id": "fixture-space", "token": key, "recovery_key": key, "catalog_public_key": key, "expires_at": int64(4102444800)})
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(401)
			fmt.Fprint(w, `{"error":"unauthorized"}`)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v1/backups/") {
			switch r.Method {
			case "PUT":
				body, _ := io.ReadAll(r.Body)
				if bytes.Contains(body, wavBytes()) {
					t.Error("plaintext media reached node")
				}
				records[r.URL.Path] = body
				w.WriteHeader(201)
			case "GET":
				if body, ok := records[r.URL.Path]; ok {
					w.Write(body)
				} else {
					w.WriteHeader(404)
					fmt.Fprint(w, `{"error":"not_found"}`)
				}
			case "DELETE":
				delete(records, r.URL.Path)
				w.WriteHeader(204)
			}
			return
		}
		if r.Method == "GET" {
			body, ok := records[r.URL.Path]
			if !ok {
				w.WriteHeader(404)
				fmt.Fprint(w, `{"error":"not_found"}`)
				return
			}
			w.Header().Set("ETag", tags[r.URL.Path])
			w.Write(body)
			return
		}
		if r.Method == "PUT" {
			old, exists := records[r.URL.Path]
			_ = old
			if exists && r.Header.Get("If-Match") != tags[r.URL.Path] || !exists && r.Header.Get("If-None-Match") != "*" {
				w.WriteHeader(412)
				return
			}
			body, _ := io.ReadAll(r.Body)
			if bytes.Contains(body, []byte("private-fixture-title")) {
				t.Error("plaintext fusion title reached node")
			}
			var envelope map[string]any
			if json.Unmarshal(body, &envelope) != nil || envelope["ciphertext"] == nil || envelope["nonce"] == nil {
				t.Error("not encrypted envelope")
			}
			serial++
			etag := make([]byte, 16)
			binary.BigEndian.PutUint64(etag, serial)
			tags[r.URL.Path] = `"` + base64.RawURLEncoding.EncodeToString(etag) + `"`
			records[r.URL.Path] = body
			w.Header().Set("ETag", tags[r.URL.Path])
			if exists {
				w.WriteHeader(204)
			} else {
				w.WriteHeader(201)
			}
			return
		}
		w.WriteHeader(405)
	}))
	defer server.Close()
	old := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = old })
	dir := t.TempDir()
	s := testServer(t, dir)
	installDiscoveryFixture(t, s, "1.0.0", false)
	installFusionListFixture(t, s)
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "name", "id": "discovery-contract-fixture", "name": "shared-alias"}))
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "fusion", "fusion": map[string]any{"operation": "create", "title": "private-fixture-title"}}))
	for _, who := range []string{"alice", "bob"} {
		unpack[map[string]any](t, request(t, s, who, "POST", "api/node", map[string]any{"operation": "join", "address": server.URL, "password": "fixture-only-password"}))
		state := request(t, s, who, "GET", "api/node", nil)
		if bytes.Contains(state.Body.Bytes(), []byte(key)) {
			t.Fatal("node credential leaked")
		}
	}
	for _, who := range []string{"alice", "bob"} {
		unpack[map[string]any](t, request(t, s, who, "POST", "api/node", map[string]any{"operation": "sync"}))
	}
	bob := unpack[State](t, request(t, s, "bob", "GET", "api/state", nil))
	if len(bob.Fusion.Playlists) != 1 || bob.Fusion.Playlists[0].Title != "private-fixture-title" {
		t.Fatal("library did not cross devices")
	}
	u, _ := s.user("bob")
	if u.preferences.Names["discovery-contract-fixture"].Value != "shared-alias" {
		t.Fatal("preference did not merge")
	}
	unpack[map[string]any](t, request(t, s, "bob", "POST", "api/state", map[string]any{"operation": "fusion", "fusion": fusion.Request{Operation: "rename", Playlist: bob.Fusion.Playlists[0].ID, Title: "renamed-on-second-device"}}))
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/node", map[string]any{"operation": "sync"}))
	a := unpack[State](t, request(t, s, "alice", "GET", "api/state", nil))
	if a.Fusion.Playlists[0].Title != "renamed-on-second-device" {
		t.Fatal("bound edits bypassed cloud CAS")
	}
	unpack[map[string]any](t, upload(t, s, "alice", "api/upload", "Owned.wav", wavBytes()))
	var owned music.Track
	for i := 0; i < 100; i++ {
		page := unpack[music.Page](t, rpc(t, s, "alice", map[string]any{"source": "local", "method": "search", "query": "Owned", "kind": "tracks"}))
		if len(page.Tracks) > 0 {
			owned = page.Tracks[0]
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if owned.ID == "" {
		t.Fatal("owned media not indexed")
	}
	alice, _ := s.user("alice")
	sender := alice.localDevice()
	unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "fusion", "fusion": fusion.Request{Operation: "create", Title: "encrypted-authored-media", Tracks: []fusion.Track{{Ref: fusion.Ref{Source: "local", ID: owned.ID, Device: "nas"}, Title: owned.Name}}}}))
	unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "fusion", "fusion": fusion.Request{Operation: "share", Tracks: []fusion.Track{{Ref: fusion.Ref{Source: "local", ID: owned.ID}}}}}))
	unpack[map[string]any](t, request(t, s, "bob", "POST", "api/node", map[string]any{"operation": "sync"}))
	synced := unpack[State](t, request(t, s, "bob", "GET", "api/state", nil))
	var shared fusion.Track
	for _, list := range synced.Fusion.Playlists {
		for _, tr := range list.Tracks {
			if tr.ID == owned.ID {
				shared = tr
			}
		}
	}
	if shared.Device != sender || shared.Media == nil {
		t.Fatal("owner identity/shared media lost")
	}
	play := unpack[map[string]string](t, request(t, s, "bob", "POST", "api/play", map[string]any{"source": "local", "id": owned.ID, "device": sender}))
	result := request(t, s, "bob", "GET", strings.TrimPrefix(play["url"], "./"), nil)
	if result.Code != 200 || !bytes.Equal(result.Body.Bytes(), wavBytes()) {
		t.Fatal("second device cannot decrypt/play shared file", result.Code, result.Body.String())
	}
	if w := request(t, s, "charlie", "POST", "api/play", map[string]any{"source": "local", "id": owned.ID, "device": sender}); w.Code != 400 {
		t.Fatal("unbound user read shared media")
	}
	listRef := fusion.Ref{Source: "fusion-list-fixture", ID: "list"}
	unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "fusion", "fusion": fusion.Request{Operation: "link", Lists: []fusion.Ref{listRef}}}))
	unpack[State](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "fusion", "fusion": fusion.Request{Operation: "merge", Title: "Resolved encrypted platform list", Lists: []fusion.Ref{listRef}}}))
	unpack[map[string]any](t, request(t, s, "bob", "POST", "api/node", map[string]any{"operation": "sync"}))
	linked := unpack[State](t, request(t, s, "bob", "GET", "api/state", nil))
	if len(linked.Fusion.Links) != 1 || linked.Fusion.Links[0].Title != "Resolved playlist" {
		t.Fatal("resolved link metadata did not cross encrypted CAS", linked.Fusion.Links)
	}
	var mergedCount int
	for _, list := range linked.Fusion.Playlists {
		if list.Title == "Resolved encrypted platform list" {
			mergedCount = len(list.Tracks)
		}
	}
	if mergedCount != 2 {
		t.Fatal("all source playlist pages did not cross encrypted CAS", mergedCount)
	}
	s.Close()
	s = testServer(t, dir)
	binding := unpack[map[string]any](t, request(t, s, "alice", "GET", "api/node", nil))
	if binding["bound"] != true {
		t.Fatal("binding lost on restart")
	}
	if w := request(t, s, "alice", "POST", "api/node", map[string]any{"operation": "publishAccount", "source": "discovery-contract-fixture"}); w.Code != 400 {
		t.Fatal("unverified account migrator accepted")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/node", map[string]any{"operation": "unbind"}))
	if w := request(t, s, "alice", "POST", "api/node", map[string]any{"operation": "sync"}); w.Code != 400 {
		t.Fatal("sync after unbind")
	}
	t.Log("actual TLS contract fixture, encrypted CAS envelopes, cross-device preferences/fusion, edits, binding restart and signed-catalog account guard passed; not a production-node claim")
}
