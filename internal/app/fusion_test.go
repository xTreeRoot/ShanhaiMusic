package app

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mygo-music/internal/edge"
	"mygo-music/internal/fusion"
	"mygo-music/internal/local"
	"mygo-music/internal/music"
)

func TestFusionSharesOnlyAnIndexedFileAndAnotherDeviceCanReadIt(t *testing.T) {
	const sender = "AAECAwQFBgcICQoLDA0ODw"
	const receiver = "EBESExQVFhcYGRobHB0eHw"
	const secret = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
	var mu sync.Mutex
	var library []byte
	objects := map[string][]byte{}
	joins := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", `"`+sender+`"`)
		if r.URL.Path == "/v1/join" {
			owner := sender
			if joins > 0 {
				owner = receiver
			}
			joins++
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]any{"device_id": owner, "space_id": "test-space", "token": secret,
				"recovery_key": secret, "catalog_public_key": secret, "expires_at": time.Now().Add(time.Hour).Unix()})
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+secret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v1/backups/") {
			switch r.Method {
			case "PUT":
				objects[r.URL.Path], _ = io.ReadAll(r.Body)
				w.WriteHeader(201)
			case "GET":
				w.Write(objects[r.URL.Path])
			}
			return
		}
		if r.URL.Path != "/v1/data/app/fusion-library" {
			t.Error(r.URL.Path)
			w.WriteHeader(404)
			return
		}
		if r.Method == "GET" {
			if library == nil {
				w.WriteHeader(404)
				w.Write([]byte(`{"error":"not_found"}`))
				return
			}
			w.Write(library)
		} else {
			status := 204
			if library == nil {
				status = 201
			}
			library, _ = io.ReadAll(r.Body)
			w.WriteHeader(status)
		}
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	old := http.DefaultTransport
	http.DefaultTransport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}
	defer func() { http.DefaultTransport = old }()
	join := func() *edge.Sync {
		t.Helper()
		node, err := edge.NewNodes(t.TempDir()).Join(t.Context(), nil, server.URL, "fixture", "")
		if err != nil {
			t.Fatal(err)
		}
		return node.Sync
	}
	device, mobile := join(), join()
	dir := t.TempDir()
	wav, _ := hex.DecodeString("524946462800000057415645666d74201000000001000100401f0000803e000002001000646174610400000000000001")
	if err := os.WriteFile(filepath.Join(dir, "Beach.wav"), wav, 0600); err != nil {
		t.Fatal(err)
	}
	source := local.New(t.TempDir())
	source.AddFolders(dir)
	deadline := time.Now().Add(4 * time.Second)
	for source.Scanning() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	match, err := source.Search("Beach", music.SearchTracks, 0)
	if err != nil || len(match.Tracks) != 1 {
		t.Fatalf("local fixture was not indexed: %+v %v", match, err)
	}
	backend := fusionBackend{service: device, local: source}
	item := fusion.Track{Ref: fusion.Ref{Source: "local", ID: match.Tracks[0].ID}}
	create, err := backend.run(t.Context(), fusion.Request{Operation: "create", Title: "Beach", Tracks: []fusion.Track{item}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = backend.run(t.Context(), fusion.Request{Operation: "share", Tracks: []fusion.Track{{Ref: fusion.Ref{ID: "arbitrary-file"}}}}); err == nil {
		t.Fatal("accepted an unindexed file")
	}
	if _, err = backend.run(t.Context(), fusion.Request{Operation: "share", Tracks: []fusion.Track{item}}); err != nil {
		t.Fatal(err)
	}
	doc, err := mobile.FusionLibrary(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	track := doc.Find(create.Playlist).Tracks[0]
	if track.Media == nil || track.Device != sender {
		t.Fatalf("shared reference missing: %+v", track)
	}
	ref := edge.DeviceBackupReference{Index: track.Media.Index, Platform: track.Media.Platform, Created: track.Media.Created,
		Bytes: track.Media.Bytes, SHA256: track.Media.SHA256}
	var download bytes.Buffer
	if err := mobile.DownloadDeviceBackup(t.Context(), hex.EncodeToString([]byte(sender)), ref, &download); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wav, download.Bytes()) {
		t.Fatal("download did not reproduce the original audio")
	}
}
