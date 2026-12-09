//go:build darwin && !mygo_noinspector

package desktopmcp

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Exercise Config.Start in a real subprocess: exec would keep the bootstrap's
// PID and invalidate the identity already registered with macOS system agents.
func TestRestartKeepsMacOSProcessIdentity(t *testing.T) {
	const fixtureEnv = "MB_MCP_RESTART_FIXTURE"
	type report struct {
		PID      int
		Active   bool
		Consumed bool
		Args     []string
	}
	if dir := os.Getenv(fixtureEnv); dir != "" {
		config := ForUserData(dir)
		restarted, err := config.Start()
		if err != nil {
			t.Fatal(err)
		}
		if restarted {
			os.Exit(0)
		}
		result := report{PID: os.Getpid(), Active: config.Consume(), Consumed: os.Getenv(automationEnv) == "", Args: os.Args[1:]}
		raw, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "report.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		os.Exit(0)
	}
	dir, err := os.MkdirTemp("", "mbrestart-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	config := ForUserData(dir)
	if err := config.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	args := []string{"-test.run=^TestRestartKeepsMacOSProcessIdentity$", "-test.count=1"}
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(item string) bool {
		return strings.HasPrefix(item, automationEnv+"=")
	}), fixtureEnv+"="+dir)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bootstrap failed: %v\n%s", err, output)
	}
	var result report
	for ctx.Err() == nil {
		if raw, err := os.ReadFile(filepath.Join(dir, "report.json")); err == nil && json.Unmarshal(raw, &result) == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if result.PID == 0 || result.PID == cmd.Process.Pid {
		t.Fatalf("MCP must register a new process identity: bootstrap=%d, GUI=%d", cmd.Process.Pid, result.PID)
	}
	if !result.Active || !result.Consumed || !slices.Equal(result.Args, args) {
		t.Fatalf("MCP socket, private environment or arguments lost: %+v", result)
	}
}

func TestLaunchURLsAreConsumedOnce(t *testing.T) {
	config := ForUserData(t.TempDir())
	if err := config.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	urls := []string{"mb://install-plugin?repo=owner/plugin", "mygo-music://install-plugin?repo=owner/other"}
	raw, err := json.Marshal(urls)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(launchURLsEnv, string(raw))
	if got := config.ConsumeLaunchURLs(); !slices.Equal(got, urls) {
		t.Fatalf("startup URLs lost: %v", got)
	}
	if _, found := os.LookupEnv(launchURLsEnv); found || len(config.ConsumeLaunchURLs()) != 0 {
		t.Fatal("startup URLs would replay on relaunch or leak into subprocesses")
	}
	for _, input := range []string{"not JSON", `{"urls":[]}`, `[42]`} {
		t.Setenv(launchURLsEnv, input)
		if got := config.ConsumeLaunchURLs(); len(got) != 0 {
			t.Fatalf("accepted invalid handoff %q: %v", input, got)
		}
	}
	if err := config.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	t.Setenv(launchURLsEnv, string(raw))
	if got := config.ConsumeLaunchURLs(); len(got) != 0 {
		t.Fatalf("disabled MCP accepted startup handoff: %v", got)
	}
}
