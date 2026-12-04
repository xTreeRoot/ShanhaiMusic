//go:build unix && !mygo_noinspector

package desktopmcp

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"mygo-music/internal/fusion"
)

func TestDesktopMCPDrivesLivePageAndRevokesAccess(t *testing.T) {
	base, err := os.MkdirTemp("", "mbmcp-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	config := ForUserData(base)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	clientSide, serverSide := mcp.NewInMemoryTransports()
	serverConn, err := config.server("test").Connect(ctx, serverSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverConn.Close()
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	list, err := client.ListTools(ctx, nil)
	if err != nil || len(list.Tools) < 7 {
		t.Fatalf("tools/list = %+v, %v", list, err)
	}
	call := func(name string, args map[string]any, failure bool) *mcp.CallToolResult {
		t.Helper()
		result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError != failure {
			t.Fatalf("%s = %+v, %v; failure expected: %v", name, result, err, failure)
		}
		return result
	}
	call("shanhai_windows", nil, true)
	if err := config.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", config.socket())
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := os.Chmod(config.socket(), 0o600); err != nil {
		t.Fatal(err)
	}
	var presses atomic.Int64
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			func() {
				defer conn.Close()
				var request struct {
					ID     int
					Method string
					Params struct {
						Window     int
						ID, Action string
					}
				}
				if json.NewDecoder(conn).Decode(&request) != nil {
					return
				}
				var result any
				switch request.Method {
				case "windows":
					result = map[string]any{"windows": []map[string]any{{"id": 1, "title": "Plugin fixture", "kind": "content"}, {"id": 2, "title": "Sign in", "kind": "page", "url": "https://example.invalid/private"}}}
				case "tree":
					result = map[string]any{"nodes": []map[string]any{
						{"id": "42", "label": "Start", "actions": []string{"press"}},
						{"id": "43", "label": "Password", "states": []string{"password"}, "value": "fixture-secret"},
						{"id": "44", "label": "Download count", "value": presses.Load()},
					}}
				case "act":
					if request.Params.Window == 1 && request.Params.ID == "42" && request.Params.Action == "press" {
						presses.Add(1)
					}
					result = map[string]any{}
				case "capture":
					result = map[string]any{"png": []byte{1, 2, 3}}
				}
				_ = json.NewEncoder(conn).Encode(map[string]any{"id": request.ID, "result": result})
			}()
		}
	}()
	windows, _ := json.Marshal(call("shanhai_windows", nil, false).StructuredContent)
	if strings.Contains(string(windows), "example.invalid") || !strings.Contains(string(windows), "Plugin fixture") {
		t.Fatalf("unexpected window listing: %s", windows)
	}
	page := call("shanhai_page", map[string]any{"window": 1, "limit": 1}, false)
	raw, _ := json.Marshal(page.StructuredContent)
	if !strings.Contains(string(raw), `"nextOffset":1`) || !strings.Contains(string(raw), `"id":"42"`) {
		t.Fatalf("first page = %s", raw)
	}
	call("shanhai_action", map[string]any{"window": 2, "id": "42", "action": "press"}, true)
	call("shanhai_action", map[string]any{"window": 1, "id": "42", "action": "press"}, false)
	page = call("shanhai_page", map[string]any{"window": 1, "offset": 1}, false)
	raw, _ = json.Marshal(page.StructuredContent)
	if presses.Load() != 1 || !strings.Contains(string(raw), `"value":1`) || strings.Contains(string(raw), "fixture-secret") {
		t.Fatalf("page after action = %s", raw)
	}
	screenshot := call("shanhai_screenshot", map[string]any{"window": 1}, false)
	if pic, ok := screenshot.Content[0].(*mcp.ImageContent); !ok || pic.MIMEType != "image/png" {
		t.Fatalf("screenshot = %#v", screenshot.Content)
	}
	if err := config.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	call("shanhai_action", map[string]any{"window": 1, "id": "42", "action": "press"}, true)
	if presses.Load() != 1 {
		t.Fatal("a revoked client reached the driver")
	}
}

func TestEnableRejectsSharedOrSymlinkedSocketDirectory(t *testing.T) {
	root := t.TempDir()
	config := ForUserData(root)
	outside := filepath.Join(root, "outside")
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, config.dir); err != nil {
		t.Fatal(err)
	}
	if err := config.SetEnabled(true); err == nil || config.Enabled() {
		t.Fatal("accepted a symlinked MCP directory")
	}
}

func TestMCPFusionToolsOperateOnLiveLibrary(t *testing.T) {
	base, err := os.MkdirTemp("", "mbmcp-library-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	c := ForUserData(base)
	if err := c.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	doc := fusion.Empty()
	doc.Playlists = append(doc.Playlists, fusion.Playlist{ID: "road", Title: "沿海公路", Tracks: []fusion.Track{}})
	if err := c.StartFusion(ctx, func(_ context.Context, req fusion.Request) (fusion.Result, error) {
		if req.Operation != "list" {
			_, edit, err := fusion.Edit(req, nil, req.Tracks)
			if err != nil {
				return fusion.Result{}, err
			}
			if err := edit(&doc); err != nil {
				return fusion.Result{}, err
			}
		}
		return fusion.Result{Library: &doc}, nil
	}); err != nil {
		t.Fatal(err)
	}
	clientSide, serverSide := mcp.NewInMemoryTransports()
	server, err := c.server("test").Connect(ctx, serverSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	call := func(tool string, args map[string]any, failure bool) *mcp.CallToolResult {
		t.Helper()
		got, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || got.IsError != failure {
			t.Fatalf("%s failed: %+v %v", tool, got, err)
		}
		return got
	}
	call("shanhai_add_playlist_tracks", map[string]any{"playlist": "road", "tracks": []map[string]string{
		{"source": "plugin", "id": "1", "title": "海边"},
		{"source": "plugin", "id": "1", "title": "海边"},
	}}, false)
	out := call("shanhai_library", nil, false)
	raw, err := json.Marshal(out.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var result fusion.Result
	if err := json.Unmarshal(raw, &result); err != nil || result.Library == nil || len(result.Library.Playlists[0].Tracks) != 1 {
		t.Fatalf("wrong library payload: %s %v", raw, err)
	}
	if err := c.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	call("shanhai_library", nil, true)
}
