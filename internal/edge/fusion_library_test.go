package edge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"mygo-music/internal/fusion"
)

func TestFusionLibraryRebasesConcurrentTrackAndKeepsPlatformIdentity(t *testing.T) {
	doc := fusion.Empty()
	doc.Playlists = append(doc.Playlists, fusion.Playlist{ID: "mix", Title: "融合", Tracks: []fusion.Track{}})
	one := fusion.Track{Ref: fusion.Ref{Source: "source-a", ID: "shared"}, Title: "一"}
	two := fusion.Track{Ref: fusion.Ref{Source: "source-b", ID: "shared"}, Title: "二"}
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/data/app/fusion-library" {
			t.Error(r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", `"AAECAwQFBgcICQoLDA0ODw"`)
		if r.Method == http.MethodGet {
			sealed, err := sealData(testRecovery, "test-space", "app", fusionLibraryKey, 1, doc)
			if err != nil {
				t.Error(err)
				return
			}
			json.NewEncoder(w).Encode(sealed)
			return
		}
		if r.Header.Get("If-Match") == "" {
			t.Error("missing CAS revision")
		}
		attempts++
		if attempts == 1 {
			doc.Find("mix").Append([]fusion.Track{two})
			w.WriteHeader(412)
			return
		}
		var sealed Envelope
		if json.NewDecoder(r.Body).Decode(&sealed) != nil || openData(testRecovery, "test-space", "app", fusionLibraryKey, sealed, &doc) != nil {
			t.Error("invalid encrypted write")
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	s, err := OpenSync(newClient(server.URL), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.state.Grant = Grant{SpaceID: "test-space", Token: testRecovery, ExpiresAt: time.Now().Add(time.Hour).Unix()}
	s.state.Recovery = testRecovery
	got, err := s.FusionLibrary(context.Background(), func(doc *fusion.Library) error {
		doc.Find("mix").Append([]fusion.Track{one, one})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	items := got.Find("mix").Tracks
	if len(items) != 2 || items[0].Ref != two.Ref || items[1].Ref != one.Ref {
		t.Fatalf("conflict handling lost identity or ordering: %+v", items)
	}
}

func TestFusionOfflineEditPersistsAndPublishesAfterRestart(t *testing.T) {
	var offline bool
	doc := fusion.Empty()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", `"AAECAwQFBgcICQoLDA0ODw"`)
		if offline {
			w.WriteHeader(503)
			return
		}
		if r.Method == http.MethodGet {
			sealed, _ := sealData(testRecovery, "test-space", "app", fusionLibraryKey, 1, doc)
			json.NewEncoder(w).Encode(sealed)
			return
		}
		var sealed Envelope
		if json.NewDecoder(r.Body).Decode(&sealed) != nil || openData(testRecovery, "test-space", "app", fusionLibraryKey, sealed, &doc) != nil {
			t.Error("could not decode queued edit")
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	path := t.TempDir()
	open := func() *Sync {
		node, err := OpenSync(newClient(server.URL), path)
		if err != nil {
			t.Fatal(err)
		}
		node.state.Grant = Grant{SpaceID: "test-space", Token: testRecovery, DeviceID: "test-device", ExpiresAt: time.Now().Add(time.Hour).Unix()}
		node.state.Recovery = testRecovery
		return node
	}
	ctx := context.Background()
	app := open()
	if _, _, _, err := app.FusionCached(ctx, nil); err != nil {
		t.Fatal(err)
	}
	offline = true
	req := fusion.Mutation{Request: fusion.Request{Operation: "create", Playlist: "new", Title: "待同步"}}
	optimistic, pending, _, err := app.FusionCached(ctx, &req)
	if err != nil || !pending || optimistic.Find("new") == nil || doc.Find("new") != nil {
		t.Fatalf("did not retain offline change: %v %v", pending, err)
	}
	online := open()
	offline = false
	synced, pending, _, err := online.FusionCached(ctx, nil)
	if err != nil || pending || synced.Find("new") == nil || doc.Find("new") == nil {
		t.Fatalf("did not flush pending change after reopen: %v %v", pending, err)
	}
}
