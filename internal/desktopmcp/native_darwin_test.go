//go:build darwin && !mygo_noinspector

package desktopmcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMain(m *testing.M) {
	if os.Getenv("MB_MCP_NATIVE_FIXTURE") == "" {
		os.Exit(m.Run())
	}
	mygo.App.SetPath(mygo.PathUserData, os.Getenv("MB_MCP_NATIVE_FIXTURE"))
	mygo.App.WhenReady(func() {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
		value := "Nothing selected"
		mygo.NewWindow(mygo.WindowOptions{
			Title: "Shanhai MCP fixture", Width: 360, Height: 270, Hidden: true,
			Content: ui.View(func(c *ui.Context) {
				c.SetMenuPresentation(ui.PopoverMenus)
				ui.Column(c).Fill().Padding(12).Gap(5).Children(func() {
					ui.Text(c.Key("result"), value)
					ui.Button(c.Key("results"), "Results").Menu(func(menu *ui.Menu) {
						if menu.Item("Download this file").Chosen() {
							value = "One file downloading"
						}
					})
				})
			}),
		})
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestNativeMCPPicksAFileFromAnInWindowMenu(t *testing.T) {
	if os.Getenv("MB_MCP_NATIVE_TEST") != "1" {
		t.Skip("requires the local window server for a hidden fixture")
	}
	dir, err := os.MkdirTemp("", "mbnative-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	config := ForUserData(dir)
	if err := config.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	fixture := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	fixture.Env = append(automationEnvironment(config.socket()), "MB_MCP_NATIVE_FIXTURE="+dir)
	fixture.Stderr = os.Stderr
	if err := fixture.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		_ = fixture.Wait()
	}()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	server, err := config.server("test").Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	call := func(tool string, arguments map[string]any) (json.RawMessage, error) {
		result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: arguments})
		if err != nil {
			return nil, err
		}
		if result.IsError {
			return nil, fmt.Errorf("%s: %v", tool, result.Content)
		}
		out, err := json.Marshal(result.StructuredContent)
		return out, err
	}
	var window int
	for ctx.Err() == nil {
		if response, err := call("shanhai_windows", nil); err == nil {
			var view struct{ Windows []windowInfo }
			if json.Unmarshal(response, &view) == nil && len(view.Windows) == 1 {
				window = view.Windows[0].ID
				break
			}
		}
		time.Sleep(75 * time.Millisecond)
	}
	if window == 0 {
		t.Fatal("the installed automation driver never listed the hidden window")
	}
	_, err = call("shanhai_action", map[string]any{"window": window, "key": "results", "action": "press"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := call("shanhai_page", map[string]any{"window": window, "query": "Download this file"})
	var view struct{ Nodes []struct{ ID string } }
	if err != nil || json.Unmarshal(response, &view) != nil || len(view.Nodes) != 1 {
		t.Fatalf("opened menu = %s, %v", response, err)
	}
	if _, err := call("shanhai_action", map[string]any{"window": window, "id": view.Nodes[0].ID, "action": "press"}); err != nil {
		t.Fatal(err)
	}
	response, err = call("shanhai_page", map[string]any{"window": window})
	if err != nil || !strings.Contains(string(response), "One file downloading") {
		t.Fatalf("page after menu action = %s, %v", response, err)
	}
}
