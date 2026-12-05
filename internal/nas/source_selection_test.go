package nas

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSourceSelectionExistingSettingsPersistenceAndUserIsolation(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	installResourceFixture(t, s, "alice")
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "settings", "settings": map[string]string{"theme": "dark"}}))
	u, _ := s.user("alice")
	before := u.snapshot()
	result := unpack[map[string]any](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "settings", "settings": map[string]string{"source": "resource-owned"}}))
	if result["settings"].(map[string]any)["source"] != "resource-owned" {
		t.Fatal(result)
	}
	after := u.snapshot()
	if !reflect.DeepEqual(before.Queue, after.Queue) || before.Position != after.Position || !reflect.DeepEqual(before.SourceContexts, after.SourceContexts) || after.Settings["theme"] != "dark" {
		t.Fatal("source preference changed playback/account generation or unrelated setting")
	}
	bob := unpack[map[string]any](t, request(t, s, "bob", "GET", "api/bootstrap", nil))
	if bob["state"].(map[string]any)["settings"].(map[string]any)["source"] != nil {
		t.Fatal("another subject inherited selection")
	}
	rawBefore, _ := json.Marshal(after.Settings)
	s.Close()
	s = testServer(t, dir)
	boot := unpack[map[string]any](t, request(t, s, "alice", "GET", "api/bootstrap", nil))
	state := boot["state"].(map[string]any)
	rawAfter, _ := json.Marshal(state["settings"])
	if string(rawBefore) != string(rawAfter) {
		t.Fatal("settings not restored", string(rawBefore), string(rawAfter))
	}
	t.Log("existing authenticated settings API persists source and theme across Server.Close/New, preserves queue/position/sourceContexts, and isolates another subject")
}
