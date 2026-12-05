package nas

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func namedFixture(t *testing.T, id, version string) []byte {
	t.Helper()
	raw := fixturePlugin(t, version, `{"network":[]}`)
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	for _, file := range reader.File {
		r, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if file.Name == "plugin.json" {
			var manifest map[string]any
			if err := json.Unmarshal(b, &manifest); err != nil {
				t.Fatal(err)
			}
			manifest["id"] = id
			manifest["name"] = "Original " + id
			b, _ = json.Marshal(manifest)
		}
		w, err := writer.Create(file.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestPluginNamesAndOrderUseDesktopPreferencesAndSurviveLifecycle(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	install := func(id, version string) {
		t.Helper()
		p := unpack[map[string]any](t, upload(t, s, "alice", "api/plugins/upload", "p.zip", namedFixture(t, id, version)))
		unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": p["ticket"], "permissionsSHA256": p["permissionsSHA256"]}))
	}
	install("zeta", "1.0.0")
	install("alpha", "1.0.0")
	edit := func(input map[string]any) {
		t.Helper()
		unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", input))
	}
	edit(map[string]any{"operation": "name", "id": "zeta", "name": "  我的信息源  "})
	edit(map[string]any{"operation": "move", "id": "zeta", "target": "alpha"})
	check := func() {
		t.Helper()
		v := unpack[struct {
			Sources []struct {
				Info         struct{ ID, Name string }
				OriginalName string `json:"originalName"`
			}
		}](t, request(t, s, "alice", "GET", "api/bootstrap", nil))
		if len(v.Sources) != 3 || v.Sources[1].Info.ID != "zeta" || v.Sources[1].Info.Name != "我的信息源" || v.Sources[1].OriginalName != "Original zeta" {
			t.Fatalf("lost plugin presentation: %+v", v)
		}
	}
	check()
	install("zeta", "1.0.1")
	check()
	s.Close()
	s = testServer(t, dir)
	check()
	edit(map[string]any{"operation": "remove", "id": "zeta"})
	install("zeta", "1.0.2")
	check()
	if w := request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "name", "id": "zeta", "name": strings.Repeat("长", 61)}); w.Code == 200 {
		t.Fatal("invalid name accepted")
	}
	check()
	if w := request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "move", "id": "zeta", "target": "local"}); w.Code == 200 {
		t.Fatal("local moved into plugin order")
	}
	bob := unpack[struct{ Sources []any }](t, request(t, s, "bob", "GET", "api/bootstrap", nil))
	if len(bob.Sources) != 1 {
		t.Fatal("plugin preferences leaked to other user")
	}
	edit(map[string]any{"operation": "name", "id": "zeta", "name": ""})
	v := unpack[struct {
		Sources []struct{ Info struct{ ID, Name string } }
	}](t, request(t, s, "alice", "GET", "api/bootstrap", nil))
	if v.Sources[1].Info.Name != "Original zeta" {
		t.Fatal("empty alias did not restore original name")
	}
	t.Log("desktop pluginprefs store: aliases and source order survive code upgrade, app restart, remove/reinstall; source ID unchanged; local remains first; other user's profile untouched")
}

func TestStaleSignInCancellationAndQRDoNotAffectReplacement(t *testing.T) {
	s := testServer(t, "")
	installFixture(t, s, "1.0.0")
	u, _ := s.user("alice")
	id := "nas-contract-fixture"
	current := &signIn{ID: "new-attempt", Status: "pending"}
	current.Prompt.QR = "test-only-current-qr"
	u.promptMu.Lock()
	u.prompts[id] = current
	u.promptMu.Unlock()
	result := unpack[map[string]any](t, request(t, s, "alice", "POST", "api/signin", map[string]any{"source": id, "cancel": true, "id": "old-attempt"}))
	if result["canceled"] != false || u.prompts[id] != current {
		t.Fatal("late cancel changed newer login")
	}
	if w := request(t, s, "alice", "GET", "api/signin?source="+id+"&id=old-attempt", nil); w.Code != 409 {
		t.Fatal("old attempt read new login")
	}
	if w := request(t, s, "alice", "GET", "api/signin-qr?source="+id+"&id=old-attempt", nil); w.Code != 409 {
		t.Fatal("old QR URL read replacement QR")
	}
	w := request(t, s, "alice", "GET", "api/signin-qr?source="+id+"&id=new-attempt", nil)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatal("current QR unavailable")
	}
	t.Log("late cancel and stale poll/QR IDs cannot mutate or display a replacement login attempt")
}
