package app

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/desktopmcp"
	"mygo-music/internal/i18n"
)

func TestMCPSettingsAndSidebarShortcuts(t *testing.T) {
	if !desktopmcp.Available {
		t.Skip("desktop automation is excluded from this build")
	}
	before := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(before)
	a := newTestApp()
	a.mcpConfig = desktopmcp.ForUserData(t.TempDir())
	main := ui.NewTester(a.view, 980, 640)
	settled(main)
	settings, foundSettings := main.Find(T("Settings"))
	service, foundService := main.Find(T("Service"))
	plugins, foundPlugins := main.Find(T("Plugins"))
	if !foundSettings || !foundService || !foundPlugins || settings.Y != service.Y || service.Y != plugins.Y ||
		settings.X >= service.X || service.X >= plugins.X {
		t.Fatalf("bottom shortcuts are not in a single ordered row: %v %v %v", settings, service, plugins)
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "desktop-sidebar-mcp.png", main.Image())
	}
	if err := main.Click(T("Plugins")); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pagePlugins {
		t.Fatal("the sidebar plugin shortcut did not open its page")
	}

	page := ui.NewTester(a.settingsView, 780, 640)
	settled(page)
	if err := page.Click("MCP"); err != nil {
		t.Fatal(err)
	}
	if a.settingsPage != "mcp" {
		t.Fatal("the MCP settings entry did not open its own page")
	}
	clickSettingRole(t, page, ui.RoleSwitch, T("Allow MCP clients to control Shanhai"))
	settled(page)
	if !a.mcpConfig.Enabled() || !slices.Contains(page.Texts(), T("Restart Shanhai to apply this change")) {
		t.Fatal("enabling MCP did not persist or show the pending restart")
	}
	var copied string
	previousCopy := copyText
	copyText = func(text string) error { copied = text; return nil }
	defer func() { copyText = previousCopy }()
	if err := page.Click(T("Copy MCP configuration")); err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Servers map[string]struct {
			Command string
			Args    []string
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(copied), &payload); err != nil {
		t.Fatal(err)
	}
	entry := payload.Servers["shanhai"]
	if entry.Command == "" || !slices.Equal(entry.Args, []string{"--mcp"}) {
		t.Fatalf("invalid client configuration: %s", copied)
	}
	settled(page)
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "desktop-settings-mcp.png", page.Image())
	}
	clickSettingRole(t, page, ui.RoleSwitch, T("Allow MCP clients to control Shanhai"))
	settled(page)
	if a.mcpConfig.Enabled() {
		t.Fatal("disabling MCP left its activation in the profile")
	}
}
