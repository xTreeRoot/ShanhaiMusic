package nas

import (
	"reflect"
	"testing"
)

func TestAppearanceExistingSettingsPersistenceAndIsolation(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	for _, mode := range []string{"dark", "light", "system"} {
		u, err := s.user("alice")
		if err != nil {
			t.Fatal(err)
		}
		before := u.snapshot()
		out := unpack[map[string]any](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "settings", "settings": map[string]string{"appearance": mode}}))
		if out["settings"].(map[string]any)["appearance"] != mode {
			t.Fatal("appearance not saved", out)
		}
		after := u.snapshot()
		before.Settings["appearance"] = mode
		if !reflect.DeepEqual(before, after) {
			t.Fatal("appearance save changed another state field")
		}
		s.Close()
		s = testServer(t, dir)
		boot := unpack[map[string]any](t, request(t, s, "alice", "GET", "api/bootstrap", nil))
		if boot["state"].(map[string]any)["settings"].(map[string]any)["appearance"] != mode {
			t.Fatal("appearance lost across server restart")
		}
	}
	bob := unpack[map[string]any](t, request(t, s, "bob", "GET", "api/bootstrap", nil))
	if bob["state"].(map[string]any)["settings"].(map[string]any)["appearance"] != nil {
		t.Fatal("appearance leaked across subjects")
	}
	t.Log("dark/light/system persisted across Server.Close/New; no playback or other state changes; another subject unchanged")
}
