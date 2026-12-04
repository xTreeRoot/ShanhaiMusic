package desktopmcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"mygo-music/internal/fusion"
)

type fusionHandler func(context.Context, fusion.Request) (fusion.Result, error)

type fusionReply struct {
	Result fusion.Result `json:"result"`
	Error  string        `json:"error,omitempty"`
}

func (c Config) fusionSocket() string { return filepath.Join(c.dir, "fusion.sock") }

// StartFusion serves the running app's library through its private MCP profile.
func (c Config) StartFusion(ctx context.Context, handler fusionHandler) error {
	if !c.Enabled() {
		return nil
	}
	if err := c.checkDirectory(); err != nil {
		return err
	}
	path := c.fusionSocket()
	if info, err := os.Lstat(path); err == nil {
		if info.Mode().Type() != os.ModeSocket || !privateMode(info) {
			return errors.New("invalid Shanhai library socket")
		}
		existing, err := net.DialTimeout("unix", path, time.Second)
		if err == nil {
			existing.Close()
			return errors.New("Shanhai library socket is already running")
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		listener.Close()
		return err
	}
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	go func() {
		defer stop()
		slots := make(chan struct{}, 8)
		for {
			conn, err := listener.AcceptUnix()
			if err != nil {
				return
			}
			select {
			case slots <- struct{}{}:
				go func() {
					defer func() { <-slots }()
					c.serveFusion(ctx, conn, handler)
				}()
			default:
				conn.Close()
			}
		}
	}()
	return nil
}

func (c Config) serveFusion(parent context.Context, conn *net.UnixConn, handler fusionHandler) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var req fusion.Request
	decoder := json.NewDecoder(io.LimitReader(conn, 256<<10))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&req)
	timeout := 60 * time.Second
	if req.Operation == "share" {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	_ = conn.SetWriteDeadline(time.Now().Add(timeout + time.Second))
	var result fusion.Result
	if err == nil {
		if c.Enabled() {
			result, err = handler(ctx, req)
		} else {
			err = errors.New("Shanhai MCP is disabled")
		}
	}
	reply := fusionReply{Result: result}
	if err != nil {
		reply.Error = err.Error()
	}
	_ = json.NewEncoder(conn).Encode(reply)
}

func (c Config) callFusion(ctx context.Context, req fusion.Request) (fusion.Result, error) {
	if !c.Enabled() {
		return fusion.Result{}, errors.New("enable MCP in Shanhai Settings and restart Shanhai")
	}
	if err := c.checkDirectory(); err != nil {
		return fusion.Result{}, err
	}
	path := c.fusionSocket()
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Type() != os.ModeSocket || !privateMode(info) {
		return fusion.Result{}, errors.New("open the updated Shanhai app with MCP enabled")
	}
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", path)
	if err != nil {
		return fusion.Result{}, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	timeout := 62 * time.Second
	if req.Operation == "share" {
		timeout = 30*time.Minute + 2*time.Second
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return fusion.Result{}, err
	}
	var reply fusionReply
	if err := json.NewDecoder(io.LimitReader(conn, 2<<20)).Decode(&reply); err != nil {
		return fusion.Result{}, err
	}
	if reply.Error != "" {
		return fusion.Result{}, errors.New(reply.Error)
	}
	return reply.Result, nil
}

type listInput struct {
	Lists []fusion.Ref `json:"lists" jsonschema:"Platform playlist references, in the desired order"`
}

type mergeInput struct {
	Title string       `json:"title" jsonschema:"Name of the new fusion playlist"`
	Lists []fusion.Ref `json:"lists" jsonschema:"At least two platform playlist references"`
}

type createInput struct {
	Title  string         `json:"title" jsonschema:"Name of the new fusion playlist"`
	Tracks []fusion.Track `json:"tracks,omitempty" jsonschema:"Optional starting tracks with source and source track ID"`
}

type trackInput struct {
	Playlist string         `json:"playlist" jsonschema:"Fusion playlist ID"`
	Tracks   []fusion.Track `json:"tracks" jsonschema:"Tracks with source and source track ID. Use source local for an indexed local track."`
}

type renameInput struct {
	Playlist string `json:"playlist" jsonschema:"Fusion playlist ID"`
	Title    string `json:"title" jsonschema:"New playlist name"`
}

type sourceInput struct {
	Source string `json:"source" jsonschema:"Enabled plugin ID"`
}

func registerFusion[In any](c Config, server *mcp.Server, name, description string, readOnly, destructive bool, request func(In) fusion.Request) {
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{
		ReadOnlyHint: readOnly, DestructiveHint: &destructive,
	}}, func(ctx context.Context, _ *mcp.CallToolRequest, input In) (*mcp.CallToolResult, fusion.Result, error) {
		result, err := c.callFusion(ctx, request(input))
		return nil, result, err
	})
}

func (c Config) addFusionTools(server *mcp.Server) {
	registerFusion(c, server, "shanhai_library", "Read synchronized fusion playlists and linked platform playlists.", true, false, func(struct{}) fusion.Request {
		return fusion.Request{Operation: "list"}
	})
	registerFusion(c, server, "shanhai_local_playlists", "List the current desktop library's local playlists.", true, false, func(struct{}) fusion.Request {
		return fusion.Request{Operation: "local"}
	})
	registerFusion(c, server, "shanhai_platform_playlists", "List playlists from one installed plugin using the current account.", true, false, func(in sourceInput) fusion.Request {
		return fusion.Request{Operation: "choices", Source: in.Source}
	})
	registerFusion(c, server, "shanhai_playlist_items", "Read all tracks in a local or platform playlist, with stable track IDs for fusion operations.", true, false,
		func(in struct {
			Source string `json:"source" jsonschema:"Plugin ID or local"`
			ID     string `json:"id" jsonschema:"Playlist ID"`
		}) fusion.Request {
			return fusion.Request{Operation: "items", Lists: []fusion.Ref{{Source: in.Source, ID: in.ID}}}
		})
	registerFusion(c, server, "shanhai_link_playlists", "Add original platform playlists to the synchronized library as individual references.", false, false, func(in listInput) fusion.Request {
		return fusion.Request{Operation: "link", Lists: in.Lists}
	})
	registerFusion(c, server, "shanhai_unlink_playlists", "Remove platform playlist references from the Shanhai library.", false, true, func(in listInput) fusion.Request {
		return fusion.Request{Operation: "unlink", Lists: in.Lists}
	})
	registerFusion(c, server, "shanhai_merge_playlists", "Read every page and combine two or more platform playlists into a new deduplicated fusion playlist.", false, false, func(in mergeInput) fusion.Request {
		return fusion.Request{Operation: "merge", Lists: in.Lists, Title: in.Title}
	})
	registerFusion(c, server, "shanhai_create_playlist", "Create a fusion playlist with optional tracks from different sources.", false, false, func(in createInput) fusion.Request {
		return fusion.Request{Operation: "create", Title: in.Title, Tracks: in.Tracks}
	})
	registerFusion(c, server, "shanhai_add_playlist_tracks", "Add tracks to an existing fusion playlist without duplicates.", false, false, func(in trackInput) fusion.Request {
		return fusion.Request{Operation: "append", Playlist: in.Playlist, Tracks: in.Tracks}
	})
	registerFusion(c, server, "shanhai_remove_playlist_tracks", "Remove only the selected references from a fusion playlist.", false, true, func(in trackInput) fusion.Request {
		return fusion.Request{Operation: "remove", Playlist: in.Playlist, Tracks: in.Tracks}
	})
	registerFusion(c, server, "shanhai_share_local_track", "Upload an indexed local track already in a fusion playlist to the bound Shanhai Service. Use only when the user requests this transfer.", false, false,
		func(in struct {
			ID string `json:"id" jsonschema:"Indexed desktop track ID from a fusion playlist"`
		}) fusion.Request {
			return fusion.Request{Operation: "share", Tracks: []fusion.Track{{Ref: fusion.Ref{ID: in.ID, Source: "local"}}}}
		})
	registerFusion(c, server, "shanhai_rename_playlist", "Rename a fusion playlist in the synchronized Shanhai library.", false, false, func(in renameInput) fusion.Request {
		return fusion.Request{Operation: "rename", Playlist: in.Playlist, Title: in.Title}
	})
}
