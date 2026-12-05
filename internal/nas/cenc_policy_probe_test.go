package nas

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"

	"mygo-music/internal/music"
)

// The same real installer+JS behavior probe runs over baseline and changed source.
func TestCENCPolicyTransactionProbe(t *testing.T) {
	s := testServer(t, "")
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	for name, content := range map[string]string{
		"plugin.json": `{"id":"cenc-policy-probe","version":"1.0.0"}`,
		"index.js":    `export function account(){return {id:String(host.capabilities.cencAudio===true)}}`,
	} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(f, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	ticket := unpack[map[string]any](t, upload(t, s, "probe", "api/plugins/upload", "owned.zip", buffer.Bytes()))
	unpack[map[string]any](t, request(t, s, "probe", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": ticket["ticket"], "permissionsSHA256": ticket["permissionsSHA256"]}))
	account := unpack[music.Account](t, rpc(t, s, "probe", map[string]any{"source": "cenc-policy-probe", "method": "account"}))
	t.Log("CENC_POLICY=" + account.ID)
}
