package nas

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAttachmentSaveFileLeafAuthorityAndRange(t *testing.T) {
	s := testServer(t, "")
	installResourceFileFixture(t, s, "alice")
	file := prepareOwnedResourceFile(t, s, 7)
	base := strings.TrimPrefix(file["url"].(string), "./")
	original := request(t, s, "alice", "GET", base, nil)
	saved := request(t, s, "alice", "GET", base+"/download", nil)
	if saved.Code != 200 || !bytes.Equal(saved.Body.Bytes(), original.Body.Bytes()) || saved.Header().Get("Content-Type") != "application/octet-stream" || !strings.Contains(saved.Header().Get("Content-Disposition"), "attachment;") || !strings.Contains(saved.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatal("attachment leaf changed bytes/type/disposition/isolation", saved.Code, saved.Header())
	}
	r := httptest.NewRequest("GET", "http://nas.test/apps/shanhai/"+base+"/download", nil)
	r.RemoteAddr = "127.0.0.1:3333"
	r.Header.Set("X-NAS-App-Token", testToken)
	r.Header.Set("X-NAS-User", "alice")
	r.Header.Set("Range", "bytes=3-17")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 206 || !bytes.Equal(w.Body.Bytes(), original.Body.Bytes()[3:18]) {
		t.Fatal("attachment range", w.Code)
	}
	if head := request(t, s, "alice", "HEAD", base+"/download", nil); head.Code != 200 || head.Header().Get("Content-Length") != saved.Header().Get("Content-Length") {
		t.Fatal("attachment HEAD", head.Code)
	}
	if request(t, s, "bob", "GET", base+"/download", nil).Code != 404 || request(t, s, "", "GET", base+"/download", nil).Code != 401 {
		t.Fatal("attachment escaped principal")
	}
	u, _ := s.user("alice")
	nonFile, err := s.grant(u, mediaGrant{source: "local", kind: "audio", address: "https://example.invalid/never-requested"})
	if err != nil {
		t.Fatal(err)
	}
	if request(t, s, "alice", "GET", strings.TrimPrefix(nonFile, "./")+"/download", nil).Code != 404 {
		t.Fatal("ordinary playback must not become an attachment")
	}
	for _, suffix := range []string{"/download/anything", "/api/state", "/download%2f..%2fprivate"} {
		if request(t, s, "alice", "GET", base+suffix, nil).Code != 404 {
			t.Fatal("arbitrary suffix accepted", suffix)
		}
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": "resource-files", "enabled": false}))
	if request(t, s, "alice", "GET", base+"/download", nil).Code != 403 {
		t.Fatal("disabled attachment still available")
	}
	t.Log("authorized resource-file only, exact original bytes/octet-stream/disposition/CSP, HEAD/Range, user404/anon401, non-file and arbitrary suffix404, disable403")
}

// Same real ZIP/JS/file identity and command at every source transaction state.
func TestAttachmentSaveTransactionProbe(t *testing.T) {
	s := testServer(t, "")
	installResourceFileFixture(t, s, "alice")
	file := prepareOwnedResourceFile(t, s, 7)
	response := request(t, s, "alice", "GET", strings.TrimPrefix(file["url"].(string), "./")+"/download", nil)
	fmt.Printf("ATTACHMENT_DOWNLOAD_HTTP=%d\n", response.Code)
	if response.Code != 404 && response.Code != 200 {
		t.Fatal("unexpected attachment result", response.Code)
	}
}
