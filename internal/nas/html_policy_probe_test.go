package nas

import (
	"archive/zip"
	"bytes"
	"testing"

	"mygo-music/internal/music"
)

// The identical input can run over frozen baseline/current/rollback overlays.
// A nonempty configured path selects a browser-capable policy but no sign-in is
// started; this probe does not execute any browser or contact a platform.
func TestHTMLPolicyTransactionProbe(t *testing.T) {
	s := testServer(t, "")
	s.cfg.BrowserBinary = "/contract-only-not-executed/browser"
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, value := range map[string]string{
		"plugin.json": `{"id":"html-policy-probe","version":"1.0.0","permissions":{"network":[]}}`,
		"index.js":    `export function account(){return {id:String(host.capabilities.webSignInHTML===true)}}`,
	} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(value)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	pending := unpack[map[string]any](t, upload(t, s, "alice", "api/plugins/upload", "probe.zip", b.Bytes()))
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
	account := unpack[music.Account](t, rpc(t, s, "alice", map[string]any{"source": "html-policy-probe", "method": "account"}))
	t.Log("HTML_POLICY=" + account.ID)
}
