package nas

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mygo-music/internal/music"
)

// Only authored local files and a real ZIP/JS source; no transfer engine or
// external platform is involved in this contract/security test.
func installResourceFileFixture(t *testing.T, s *Server, subject string) string {
	t.Helper()
	s.cfg.TorrentEnabled = true
	u, err := s.user(subject)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(u.dir, "plugin-data", "resource-files", "torrent", "downloads")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	files := []music.ResourceFile{}
	for i, name := range []string{"notes.txt", "active.html", "book.epub", "partial.txt", "empty.txt", "directory", "picture.png", "oversize.txt", "document.pdf", "encrypted.pdf", "scripted.pdf", "broken.pdf", "novel.epub", "legacy.epub", "scripted.epub", "encrypted.epub", "photo.heic", "oriented.heif", "broken.heic", "disguised.heic", "shanhai-save-015-owned.txt", "codec-jpx.pdf"} {
		data := []byte("<script>window.ownedFileMustNotRun=true</script>\n自有文件\n")
		if name == "photo.heic" || name == "oriented.heif" {
			fixture := "resource-photo.heic"
			if name == "oriented.heif" {
				fixture = "resource-photo-oriented.heic"
			}
			data, err = os.ReadFile("testdata/" + fixture)
			if err != nil {
				t.Fatal(err)
			}
		}
		if name == "disguised.heic" {
			data, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a1XkAAAAASUVORK5CYII=")
		}
		if name == "novel.epub" || name == "legacy.epub" || name == "scripted.epub" || name == "encrypted.epub" {
			fixture := map[string]string{"novel.epub": "resource-epub3.epub", "legacy.epub": "resource-epub2.epub", "scripted.epub": "resource-epub-scripted.epub", "encrypted.epub": "resource-epub-encrypted.epub"}[name]
			data, err = os.ReadFile("testdata/" + fixture)
			if err != nil {
				t.Fatal(err)
			}
		}
		if name == "encrypted.pdf" || name == "scripted.pdf" {
			data, err = os.ReadFile("testdata/resource-" + strings.TrimSuffix(name, ".pdf") + ".pdf")
			if err != nil {
				t.Fatal(err)
			}
		}
		if name == "broken.pdf" {
			data = []byte("%PDF-1.7\nnot-a-valid-document")
		}
		if name == "codec-jpx.pdf" {
			data, err = os.ReadFile("testdata/resource-jpx.pdf")
			if err != nil {
				t.Fatal(err)
			}
		}
		if name == "document.pdf" {
			data, err = os.ReadFile("testdata/resource-two-pages.pdf")
			if err != nil {
				t.Fatal(err)
			}
		}
		if name == "picture.png" {
			data, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a1XkAAAAASUVORK5CYII=")
		}
		if name == "empty.txt" {
			data = nil
		}
		if name == "oversize.txt" {
			data = bytes.Repeat([]byte("a"), (1<<20)+1)
		}
		path := filepath.Join(root, name)
		if name == "directory" {
			err = os.Mkdir(path, 0700)
		} else {
			err = os.WriteFile(path, data, 0600)
		}
		if err != nil {
			t.Fatal(err)
		}
		downloaded := int64(len(data))
		if name == "partial.txt" {
			downloaded = 0
		}
		label := name
		if name == "notes.txt" {
			label = "../../notes\r\nOwned.txt"
		}
		files = append(files, music.ResourceFile{Index: i + 7, Name: label, Path: path, Size: int64(len(data)), Downloaded: downloaded, MediaType: "other"})
	}
	jsfiles, _ := json.Marshal(files)
	script := fmt.Sprintf(`const track={id:'authored-resource',name:'自有文件验收',resourceUrl:'https://example.test/owned',resourceType:'other'};export function home(){return{sections:[{title:'',tracks:[track]}]}};export function resourceLibrary(){return{favorites:[track],folders:[],playbackHistory:[],searchHistory:[]}};export function resourceAction({id,action}){if(id!=='authored-resource'||action!=='inspect')throw Error('invalid identity');return {id,state:'paused',files:%s}};`, jsfiles)
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range map[string][]byte{"plugin.json": []byte(`{"id":"resource-files","name":"自有文件","version":"1.0.0","permissions":{"network":[],"torrent":true}}`), "index.js": []byte(script)} {
		f, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write(data); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	p := unpack[map[string]any](t, upload(t, s, subject, "api/plugins/upload", "resource-files.zip", b.Bytes()))
	unpack[map[string]any](t, request(t, s, subject, "POST", "api/plugins", map[string]any{"operation": "install", "ticket": p["ticket"], "permissionsSHA256": p["permissionsSHA256"]}))
	return root
}
func prepareOwnedResourceFile(t *testing.T, s *Server, index int) map[string]any {
	t.Helper()
	return unpack[map[string]any](t, request(t, s, "alice", "POST", "api/resource-file", map[string]any{"source": "resource-files", "id": "authored-resource", "index": index}))
}
func TestResourceFileActualJSAttachmentRangeIsolationAndRevocation(t *testing.T) {
	s := testServer(t, "")
	root := installResourceFileFixture(t, s, "alice")
	p := prepareOwnedResourceFile(t, s, 7)
	raw, _ := json.Marshal(p)
	if bytes.Contains(raw, []byte(root)) || bytes.Contains(raw, []byte("file://")) || p["preview"] != "text" {
		t.Fatal("private location leaked or wrong preview", string(raw))
	}
	route := strings.TrimPrefix(p["url"].(string), "./")
	full := request(t, s, "alice", "GET", route, nil)
	want, _ := os.ReadFile(filepath.Join(root, "notes.txt"))
	if full.Code != 200 || !bytes.Equal(full.Body.Bytes(), want) || full.Header().Get("Content-Type") != "text/plain; charset=utf-8" || !strings.HasPrefix(full.Header().Get("Content-Disposition"), "attachment;") || full.Header().Get("X-Content-Type-Options") != "nosniff" || strings.Contains(full.Header().Get("Content-Disposition"), "\r") {
		t.Fatal(full.Code, full.Header())
	}
	r := httptest.NewRequest("GET", "http://nas.test/apps/shanhai/"+route, nil)
	r.RemoteAddr = "127.0.0.1:3333"
	r.Header.Set("X-NAS-App-Token", testToken)
	r.Header.Set("X-NAS-User", "alice")
	r.Header.Set("Range", "bytes=4-13")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 206 || !bytes.Equal(w.Body.Bytes(), want[4:14]) {
		t.Fatal(w.Code, w.Body.String())
	}
	head := request(t, s, "alice", "HEAD", route, nil)
	if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Length") != fmt.Sprint(len(want)) {
		t.Fatal(head.Code, head.Header())
	}
	if request(t, s, "bob", "GET", route, nil).Code != 404 || request(t, s, "", "GET", route, nil).Code != 401 {
		t.Fatal("cross user or anonymous file access")
	}
	html := prepareOwnedResourceFile(t, s, 8)
	if html["preview"] != "" {
		t.Fatal("active HTML preview enabled")
	}
	ht := request(t, s, "alice", "GET", strings.TrimPrefix(html["url"].(string), "./"), nil)
	if ht.Code != 200 || ht.Header().Get("Content-Type") != "application/octet-stream" || !strings.Contains(ht.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatal(ht.Header())
	}
	if prepareOwnedResourceFile(t, s, 13)["preview"] != "image" || prepareOwnedResourceFile(t, s, 14)["preview"] != "" {
		t.Fatal("preview kinds/size limit")
	}
	for _, index := range []int{-1, 999, 10, 12} {
		out := request(t, s, "alice", "POST", "api/resource-file", map[string]any{"source": "resource-files", "id": "authored-resource", "index": index})
		if out.Code == 200 {
			t.Fatalf("invalid/incomplete/directory index%d accepted", index)
		}
	}
	if prepareOwnedResourceFile(t, s, 11)["size"] != float64(0) {
		t.Fatal("empty regular file")
	}
	for _, extra := range []string{"path", "url"} {
		in := map[string]any{"source": "resource-files", "id": "authored-resource", "index": 7, extra: "/etc/passwd"}
		if request(t, s, "alice", "POST", "api/resource-file", in).Code != 400 {
			t.Fatal("browser supplied location accepted")
		}
	}
	if request(t, s, "alice", "POST", "api/resource-file", map[string]any{"source": "resource-files", "id": "authored-resource"}).Code != 400 {
		t.Fatal("omitted index interpreted as zero")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": "resource-files", "enabled": false}))
	if request(t, s, "alice", "GET", route, nil).Code != 403 {
		t.Fatal("disabled source still readable")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": "resource-files", "enabled": true}))
	if request(t, s, "alice", "GET", route, nil).Code != 403 {
		t.Fatal("re-enable resurrected old file capability")
	}
	t.Log("real ZIP/JS identity->attachment200 HEAD200 Range206 exact; HTML octet attachment; no path/URL input; incomplete/directory denied; other subject404/anon401; disable and generation revoke403")
}
func TestResourceFileSymlinkSwapResizeAndRestart(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	root := installResourceFileFixture(t, s, "alice")
	p := prepareOwnedResourceFile(t, s, 7)
	route := strings.TrimPrefix(p["url"].(string), "./")
	path := filepath.Join(root, "notes.txt")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(dir, "outside.txt")
	if err := os.WriteFile(outside, []byte("private-outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if out := request(t, s, "alice", "GET", route, nil); out.Code != 404 || bytes.Contains(out.Body.Bytes(), []byte("private-outside")) {
		t.Fatal(out.Code, out.Body.String())
	}
	if request(t, s, "alice", "POST", "api/resource-file", map[string]any{"source": "resource-files", "id": "authored-resource", "index": 7}).Code == 200 {
		t.Fatal("outside symlink accepted at prepare")
	}
	os.Remove(path)
	os.WriteFile(path, []byte("resized"), 0600)
	if request(t, s, "alice", "GET", route, nil).Code != 409 {
		t.Fatal("changed file not rejected")
	}
	s.Close()
	s = testServer(t, dir)
	s.cfg.TorrentEnabled = true
	if request(t, s, "alice", "GET", route, nil).Code != 404 {
		t.Fatal("old grant survived process restart")
	}
	t.Log("download root directory capability rejects swapped outside symlink; changed file409; service object restart old grant404")
}

func TestResourceFilePDFPolicyAttachmentAndRange(t *testing.T) {
	s := testServer(t, "")
	root := installResourceFileFixture(t, s, "alice")
	out := prepareOwnedResourceFile(t, s, 15)
	if out["preview"] != "pdf" || out["previewLimit"] != float64(32<<20) {
		t.Fatal(out)
	}
	route := strings.TrimPrefix(out["url"].(string), "./")
	response := request(t, s, "alice", "GET", route, nil)
	actual, err := os.ReadFile(filepath.Join(root, "document.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if response.Code != 200 || !bytes.Equal(actual, response.Body.Bytes()) || response.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(response.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(response.Code, response.Header())
	}
	if request(t, s, "bob", "GET", route, nil).Code != 404 {
		t.Fatal("another subject reached PDF")
	}
	r := httptest.NewRequest("GET", "http://nas.test/apps/shanhai/"+route, nil)
	r.RemoteAddr = "127.0.0.1:3333"
	r.Header.Set("X-NAS-App-Token", testToken)
	r.Header.Set("X-NAS-User", "alice")
	r.Header.Set("Range", "bytes=10-39")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 206 || !bytes.Equal(actual[10:40], w.Body.Bytes()) {
		t.Fatal(w.Code, w.Body.String())
	}
	if request(t, s, "alice", "HEAD", route, nil).Header().Get("Content-Length") != fmt.Sprint(len(actual)) {
		t.Fatal("PDF HEAD length")
	}
	if err := os.Truncate(filepath.Join(root, "document.pdf"), (32<<20)+1); err != nil {
		t.Fatal(err)
	}
	if prepareOwnedResourceFile(t, s, 15)["preview"] != "" {
		t.Fatal("oversize PDF preview enabled")
	}
	t.Log("real plugin PDF scoped attachment/MIME/GET/HEAD/Range exact, other subject404, >32MiB preview disabled; no raw path exposed")
}

func TestResourcePDFVendorProvenanceEmbeddedMIMEAndAuthorization(t *testing.T) {
	s := testServer(t, "")
	raw, err := assets.ReadFile("web/vendor/pdfjs/PROVENANCE.json")
	if err != nil {
		t.Fatal(err)
	}
	var provenance struct {
		Version    string `json:"version"`
		TotalBytes int64  `json:"totalBytes"`
		Files      map[string]struct {
			SHA256 string `json:"sha256"`
			Bytes  int64  `json:"bytes"`
		} `json:"files"`
	}
	if err = json.Unmarshal(raw, &provenance); err != nil {
		t.Fatal(err)
	}
	if provenance.Version != "6.5.438" || provenance.TotalBytes > 40<<20 || len(provenance.Files) < 190 {
		t.Fatal("vendor provenance/budget")
	}
	for name, meta := range provenance.Files {
		data, err := assets.ReadFile("web/vendor/pdfjs/" + name)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != meta.SHA256 || int64(len(data)) != meta.Bytes {
			t.Fatal("embedded vendor differs", name, err)
		}
		out := request(t, s, "alice", "GET", "vendor/pdfjs/"+name, nil)
		if out.Code != 200 || !bytes.Equal(data, out.Body.Bytes()) || strings.Contains(out.Header().Get("Content-Type"), "text/html") {
			t.Fatal("vendor static MIME/bytes", name, out.Code)
		}
		if (strings.HasSuffix(name, ".mjs") || strings.HasSuffix(name, ".js")) && !strings.Contains(out.Header().Get("Content-Type"), "javascript") {
			t.Fatal("module MIME", name)
		}
	}
	if request(t, s, "", "GET", "vendor/pdfjs/pdf.min.mjs", nil).Code != 401 {
		t.Fatal("unauthenticated static reader")
	}
	t.Logf("%d upstream vendor files exactSHA/bytes/embedded GET200/MIME, license notices retained, anonymous401, %dB below40MiB", len(provenance.Files), provenance.TotalBytes)
}
