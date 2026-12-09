package desktopmcp

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

func restart(executable, socket string) error {
	var urls []string
	if contents := filepath.Dir(filepath.Dir(executable)); filepath.Base(contents) == "Contents" && strings.HasSuffix(filepath.Dir(contents), ".app") {
		// Launch Services delivers a cold launch's URLs to the original
		// process before applicationDidFinishLaunching. Accept those events
		// before retiring the bootstrap; no user windows or data are opened.
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
		mygo.App.OnOpenURL(func(url string) { urls = append(urls, url) })
		mygo.App.WhenReady(mygo.App.Quit)
		if err := mygo.App.Run(); err != nil {
			return err
		}
	}
	// exec changes the original PID's audit version after macOS has already
	// registered it. Dock and MenuBarAgent then reject its stale identity.
	// Give the GUI its own PID and hand over the accepted startup URLs.
	cmd := exec.Command(executable, os.Args[1:]...)
	cmd.Env = automationEnvironment(socket)
	if len(urls) > 0 {
		raw, err := json.Marshal(urls)
		if err != nil {
			return err
		}
		cmd.Env = append(cmd.Env, launchURLsEnv+"="+string(raw))
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
