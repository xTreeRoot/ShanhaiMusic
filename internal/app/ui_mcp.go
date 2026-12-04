package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/desktopmcp"
)

func (a *app) desktopView(draw func(*ui.Context)) *ui.Content {
	return ui.View(func(c *ui.Context) {
		if a.mcpActive {
			// Menus in the window remain visible and actionable in its accessibility tree.
			c.SetMenuPresentation(ui.PopoverMenus)
		}
		draw(c)
	})
}

func (a *app) mcpSettings(c *ui.Context, row settingsRow, block settingsBlock, p palette) {
	const setting = "Allow MCP clients to control Shanhai"
	available := a.mcpConfig.Configurable()
	status := T("MCP is off")
	switch {
	case !available:
		status = T("This build does not include MCP")
	case a.mcpEnabled != a.mcpActive:
		status = T("Restart Shanhai to apply this change")
	case a.mcpActive:
		status = T("Ready for local MCP clients")
	}
	row(T(setting), T("Local clients can read the app's pages and use its controls with your account."), func() {
		ui.Switch(c.Key("mcp-enabled"), &a.mcpEnabled).Label(T(setting)).Disabled(!available).OnChange(func() {
			if err := a.mcpConfig.SetEnabled(a.mcpEnabled); err != nil {
				a.mcpEnabled = a.mcpConfig.Enabled()
				a.mcpFeedback = err.Error()
				return
			}
			a.mcpFeedback = ""
		})
	})
	row(T("MCP connection"), status, func() {
		if a.mcpEnabled != a.mcpActive {
			ui.Button(c.Key("mcp-restart"), T("Restart Shanhai")).OnClick(func() { mygo.App.Relaunch() })
		}
	})
	row(T("Client configuration"), T("Use the copied configuration in an MCP client such as Codex or Claude Desktop."), func() {
		ui.Button(c.Key("mcp-copy-config"), T("Copy MCP configuration")).Disabled(!available).OnClick(func() {
			config, err := desktopmcp.ClientConfiguration()
			if err == nil {
				err = copyText(config)
			}
			if err != nil {
				a.mcpFeedback = err.Error()
			} else {
				a.mcpFeedback = T("MCP configuration copied")
			}
		})
	})
	if a.mcpFeedback != "" {
		block(a.mcpFeedback, func() {
			ui.Text(c, a.mcpFeedback).Padding(12, 16).FontSize(12).TextColor(p.muted).Role(ui.RoleStatus)
		})
	}
}
