// Package desktopmcp connects an explicitly enabled desktop profile to local MCP clients.
package desktopmcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const automationEnv = "MYGO_AUTOMATION"
const launchURLsEnv = "MB_MCP_LAUNCH_URLS"

// Config keeps the enable switch and automation socket in the user's profile.
type Config struct {
	dir string
}

func New(appName string) (Config, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return Config{}, err
	}
	profile := "MB"
	if strings.HasSuffix(appName, " Dev") {
		profile += " Dev"
	}
	return ForUserData(filepath.Join(root, profile)), nil
}

func ForUserData(path string) Config { return Config{dir: filepath.Join(path, "mcp")} }

func (c Config) socket() string { return filepath.Join(c.dir, "desktop.sock") }
func (c Config) marker() string { return filepath.Join(c.dir, "enabled") }

func (c Config) Enabled() bool {
	if c.dir == "" {
		return false
	}
	info, err := os.Lstat(c.marker())
	return err == nil && info.Mode().IsRegular()
}

// Consume prevents the managed socket setting from leaking into subprocesses or relaunches.
func (c Config) Consume() bool {
	if !Available || c.dir == "" || os.Getenv(automationEnv) != c.socket() {
		return false
	}
	_ = os.Unsetenv(automationEnv)
	info, err := os.Lstat(c.socket())
	return err == nil && info.Mode().Type() == os.ModeSocket && privateMode(info)
}

// ConsumeLaunchURLs hands off the bootstrap's native launch events once, without
// leaking those events into later relaunches or plugin subprocesses.
func (c Config) ConsumeLaunchURLs() []string {
	raw := os.Getenv(launchURLsEnv)
	_ = os.Unsetenv(launchURLsEnv)
	var urls []string
	if !Available || !c.Enabled() || json.Unmarshal([]byte(raw), &urls) != nil {
		return nil
	}
	return urls
}

func (c Config) Configurable() bool { return Available && c.dir != "" }

func (c Config) SetEnabled(enabled bool) error {
	if !c.Configurable() {
		return errors.New("this build does not include desktop MCP")
	}
	if !enabled {
		err := os.Remove(c.marker())
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	if err := c.checkDirectory(); err != nil {
		return err
	}
	file, err := os.OpenFile(c.marker(), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) && c.Enabled() {
		return nil
	}
	if err != nil {
		return err
	}
	return file.Close()
}

func automationEnvironment(socket string) []string {
	env := os.Environ()
	env = slices.DeleteFunc(env, func(item string) bool { return strings.HasPrefix(item, automationEnv+"=") })
	return append(env, automationEnv+"="+socket)
}

func (c Config) checkDirectory() error {
	info, err := os.Lstat(c.dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || !privateMode(info) {
		return errors.New("the MCP directory must be private to this account")
	}
	return nil
}

// Start activates the bundled MyGo driver before the GUI is created. The
// upstream driver reads its socket setting during package initialization.
func (c Config) Start() (restarted bool, err error) {
	if !Available || !c.Enabled() || os.Getenv(automationEnv) != "" {
		return false, nil
	}
	if err := c.checkDirectory(); err != nil {
		return false, err
	}
	if len(c.socket()) >= 104 {
		return false, errors.New("the private MCP socket path is too long")
	}
	executable, err := os.Executable()
	if err != nil {
		return false, err
	}
	if err := restart(executable, c.socket()); err != nil {
		// The macOS bootstrap may already have finished its application
		// lifecycle; it cannot fall through and run the GUI a second time.
		return true, fmt.Errorf("start bundled desktop automation: %w", err)
	}
	return true, nil
}

// ClientConfiguration is a ready-to-paste conventional MCP client entry.
func ClientConfiguration() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	config := map[string]any{"mcpServers": map[string]any{"shanhai": map[string]any{
		"command": executable,
		"args":    []string{"--mcp"},
	}}}
	payload, err := json.MarshalIndent(config, "", "  ")
	return string(payload), err
}
