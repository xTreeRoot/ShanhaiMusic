package nas

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func epubFixture(t *testing.T, name string) *os.File {
	t.Helper()
	f, e := os.Open(filepath.Join("testdata", name))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { f.Close() })
	return f
}
func epubOpen(t *testing.T, name string) *epubBook {
	t.Helper()
	f := epubFixture(t, name)
	info, _ := f.Stat()
	b, e := readEPUB(f, info.Size())
	if e != nil {
		t.Fatal(name, e)
	}
	return b
}
func epubFlatten(nodes []*epubNode) []*epubNode {
	out := []*epubNode{}
	for _, n := range nodes {
		out = append(out, n)
		out = append(out, epubFlatten(n.Children)...)
	}
	return out
}
func TestResourceEPUB2And3SpineMarkupFontsAndUTF16(t *testing.T) {
	for _, name := range []string{"resource-epub2.epub", "resource-epub3.epub", "resource-epub-font.epub", "resource-epub-utf16.epub", "resource-epub-scripted.epub"} {
		t.Run(name, func(t *testing.T) {
			b := epubOpen(t, name)
			if len(b.chapters) != 3 || b.chapters[0].Title != "海岸" || b.chapters[2].Title != "山路" || !b.chapters[0].Linear || b.chapters[1].Linear || !b.chapters[2].Linear {
				t.Fatal(b.chapters)
			}
			raw, e := b.read(b.chapters[0].Name, epubMaxXML)
			if e != nil {
				t.Fatal(e)
			}
			nodes, title, e := b.markup(raw, 0)
			if e != nil || title != "海岸" {
				t.Fatal(title, e)
			}
			image, link, nbsp := false, false, false
			for _, node := range epubFlatten(nodes) {
				if node.Image != nil {
					image = true
				}
				if node.Chapter != nil && *node.Chapter == 2 && node.Fragment == "ridge" {
					link = true
				}
				if strings.Contains(node.Text, "\u00a0") {
					nbsp = true
				}
				if epubDropTags[node.Tag] {
					t.Fatal("active element crossed IR")
				}
			}
			encoded, _ := json.Marshal(nodes)
			for _, bad := range []string{"https://example.invalid", "javascript:", "onload", "display:none", "@import"} {
				if bytes.Contains(encoded, []byte(bad)) {
					t.Fatal("unsafe markup crossed IR", bad)
				}
			}
			if !image || !link || !nbsp {
				t.Fatal("missing normal EPUB image/link/entity", image, link, nbsp)
			}
			raw, e = b.read(b.chapters[2].Name, epubMaxXML)
			if e != nil {
				t.Fatal(e)
			}
			nodes, title, e = b.markup(raw, 2)
			if e != nil || title != "山路" {
				t.Fatal(title, e)
			}
			encoded, _ = json.Marshal(nodes)
			if !bytes.Contains(encoded, []byte("第二个线性章节")) {
				t.Fatal("UTF16/Unicode content missing")
			}
		})
	}
	t.Log("EPUB2 NCX and EPUB3 nav follow spine, not manifest; root label wins nested anchor; non-linear chapter retained; local PNG/internal fragment preserved; named entities/UTF16 and ignored font obfuscation work without scripts/CSS/remote fetch")
}
func TestResourceEPUBHTTPAuthorityImagesProgressAndRevocation(t *testing.T) {
	s := testServer(t, "")
	installResourceFileFixture(t, s, "alice")
	file := prepareOwnedResourceFile(t, s, 19)
	if file["preview"] != "epub" {
		t.Fatal(file)
	}
	base := strings.TrimPrefix(file["url"].(string), "./")
	meta := unpack[map[string]any](t, request(t, s, "alice", "GET", base+"/epub", nil))
	if len(meta["fingerprint"].(string)) != 64 || meta["title"] != "海岸与山路" || len(meta["chapters"].([]any)) != 3 {
		t.Fatal(meta)
	}
	chapter := unpack[map[string]any](t, request(t, s, "alice", "GET", base+"/epub/chapter/0", nil))
	if chapter["title"] != "海岸" {
		t.Fatal(chapter)
	}
	raw, _ := json.Marshal(chapter)
	if bytes.Contains(raw, []byte(s.cfg.DataDir)) || bytes.Contains(raw, []byte("https://")) {
		t.Fatal("path or externalURL exposed")
	}
	image := request(t, s, "alice", "GET", base+"/epub/image/0", nil)
	if image.Code != 200 || image.Header().Get("Content-Type") != "image/png" {
		t.Fatal(image.Code, image.Header())
	}
	r := httptest.NewRequest("GET", "http://nas.test/apps/shanhai/"+base+"/epub/image/0", nil)
	r.RemoteAddr = "127.0.0.1:3333"
	r.Header.Set("X-NAS-App-Token", testToken)
	r.Header.Set("X-NAS-User", "alice")
	r.Header.Set("Range", "bytes=10-29")
	out := httptest.NewRecorder()
	s.ServeHTTP(out, r)
	if out.Code != 206 || !bytes.Equal(out.Body.Bytes(), image.Body.Bytes()[10:30]) {
		t.Fatal("image range", out.Code)
	}
	for _, suffix := range []string{"/epub", "/epub/chapter/0", "/epub/image/0"} {
		if request(t, s, "bob", "GET", base+suffix, nil).Code != 404 || request(t, s, "", "GET", base+suffix, nil).Code != 401 {
			t.Fatal("cross user/anon book access", suffix)
		}
	}
	for _, suffix := range []string{"/epub/chapter/-1", "/epub/chapter/10000", "/epub/image/10000", "/epub/chapter/0/../../private", "/unknown"} {
		if request(t, s, "alice", "GET", base+suffix, nil).Code != 404 {
			t.Fatal("bad suffix accepted", suffix)
		}
	}
	encrypted := prepareOwnedResourceFile(t, s, 22)
	if request(t, s, "alice", "GET", strings.TrimPrefix(encrypted["url"].(string), "./")+"/epub", nil).Code != 422 {
		t.Fatal("unsupported EPUB DRM not rejected")
	}
	pref := `[{"fingerprint":"` + meta["fingerprint"].(string) + `","chapter":2,"ratio":0.5,"fontSize":24}]`
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/state", map[string]any{"operation": "settings", "settings": map[string]string{"epubPositions": pref}}))
	dir := s.cfg.DataDir
	s.Close()
	s = testServer(t, dir)
	s.cfg.TorrentEnabled = true
	boot := unpack[map[string]any](t, request(t, s, "alice", "GET", "api/bootstrap", nil))
	if boot["state"].(map[string]any)["settings"].(map[string]any)["epubPositions"] != pref {
		t.Fatal("reader preferences lost at Server.Close/New")
	}
	renewed := prepareOwnedResourceFile(t, s, 19)
	newbase := strings.TrimPrefix(renewed["url"].(string), "./")
	newmeta := unpack[map[string]any](t, request(t, s, "alice", "GET", newbase+"/epub", nil))
	if newmeta["fingerprint"] != meta["fingerprint"] {
		t.Fatal("same book fingerprint not stable")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": "resource-files", "enabled": false}))
	if request(t, s, "alice", "GET", newbase+"/epub/chapter/0", nil).Code != 403 {
		t.Fatal("disabled book still readable")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": "resource-files", "enabled": true}))
	if request(t, s, "alice", "GET", newbase+"/epub/image/0", nil).Code != 403 {
		t.Fatal("old image capability revived")
	}
	t.Log("real ZIP/JS file grant -> EPUB metadata/chapter/PNG+Range, subject404/anon401, bad suffix404, DRM422, reader position persists in existing settings across server-object restart, old generation revoked403")
}
func epubRewrite(t *testing.T, entries map[string][]byte, extra string, symlink bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for n, v := range entries {
		f, e := w.Create(n)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write(v); e != nil {
			t.Fatal(e)
		}
	}
	if extra != "" {
		h := &zip.FileHeader{Name: extra, Method: zip.Store}
		if symlink {
			h.SetMode(os.ModeSymlink | 0600)
		}
		f, e := w.CreateHeader(h)
		if e != nil {
			t.Fatal(e)
		}
		f.Write([]byte("owned"))
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}
func epubEntries(t *testing.T) map[string][]byte {
	t.Helper()
	raw, e := os.ReadFile("testdata/resource-epub3.epub")
	if e != nil {
		t.Fatal(e)
	}
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		t.Fatal(e)
	}
	out := map[string][]byte{}
	for _, f := range z.File {
		r, _ := f.Open()
		out[f.Name], _ = io.ReadAll(r)
		r.Close()
	}
	return out
}
func epubBytes(t *testing.T, data []byte) (*epubBook, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "owned.epub")
	if e := os.WriteFile(p, data, 0600); e != nil {
		t.Fatal(e)
	}
	f, e := os.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	return readEPUB(f, int64(len(data)))
}
func TestResourceEPUBArchiveBoundsAndUnsafeMarkup(t *testing.T) {
	original := epubEntries(t)
	for _, name := range []string{"../outside", "/absolute", "a\\b", "C:drive", "OEBPS/content.opf"} {
		if _, e := epubBytes(t, epubRewrite(t, original, name, false)); e == nil {
			t.Fatal("unsafe/duplicate archive accepted", name)
		}
	}
	if _, e := epubBytes(t, epubRewrite(t, original, "link", true)); e == nil {
		t.Fatal("symlink archive accepted")
	}
	bad := epubEntries(t)
	bad["META-INF/container.xml"] = []byte(`<container><rootfiles><rootfile full-path="../outside"/></rootfiles></container>`)
	if _, e := epubBytes(t, epubRewrite(t, bad, "", false)); e == nil {
		t.Fatal("package escape accepted")
	}
	bad = epubEntries(t)
	bad["META-INF/container.xml"] = []byte(`<!DOCTYPE container [<!ENTITY x "boom">]><container>&x;</container>`)
	if _, e := epubBytes(t, epubRewrite(t, bad, "", false)); e == nil {
		t.Fatal("entity subset accepted")
	}
	raw := epubRewrite(t, original, "", false)
	for i := 0; i+46 < len(raw); i++ {
		if bytes.Equal(raw[i:i+4], []byte{'P', 'K', 1, 2}) {
			binary.LittleEndian.PutUint32(raw[i+24:i+28], 1<<30)
			break
		}
	}
	if _, e := epubBytes(t, raw); e == nil {
		t.Fatal("declared expansion bomb accepted")
	}
	many := map[string][]byte{}
	for n := 0; n <= epubMaxEntries; n++ {
		many["entry-"+string(rune(0x4e00+n))] = nil
	}
	if _, e := epubBytes(t, epubRewrite(t, many, "", false)); e == nil {
		t.Fatal("entry count limit bypassed")
	}
	b := epubOpen(t, "resource-epub3.epub")
	if _, _, e := b.markup([]byte("<html><body>"+strings.Repeat("<div>", 70)+"too deep"), 0); e == nil {
		t.Fatal("deep chapter accepted")
	}
	nodes, _, e := b.markup([]byte(`<html><body><a id="anchor"/><p>after</br>still readable</p><svg><image xlink:href="../Images/coast.png"/></svg><a href="https://example.invalid">external</a></body></html>`), 0)
	if e != nil {
		t.Fatal(e)
	}
	encoded, _ := json.Marshal(nodes)
	if bytes.Contains(encoded, []byte("https://")) || !bytes.Contains(encoded, []byte("still readable")) {
		t.Fatal(string(encoded))
	}
	t.Log("archive traversal/duplicate/symlink/unsafe rootfile/entities/declared expansion/entry count/depth rejected; unmatched void end ignored, SVG wrapper yields only safe raster and external links become text")
}

func TestResourceEPUBNavigationScopeAndXMLIntegrity(t *testing.T) {
	for _, properties := range []string{"nav", " scripted\tnav\n", "nav remote-resources"} {
		if !epubProperty(properties, "nav") {
			t.Fatal("valid XML list whitespace lost nav", properties)
		}
	}
	if epubProperty("navigation", "nav") {
		t.Fatal("partial property incorrectly accepted")
	}
	b := epubOpen(t, "resource-epub3.epub")
	b.labelPriority = map[int]int{}
	b.navigation([]byte(`<html><body><nav epub:type="landmarks"><a href="../Text/one.xhtml">错误的地标名</a></nav><nav epub:type="page-list"><a href="../Text/one.xhtml">1</a></nav><nav epub:type="toc"><a href="../Text/one.xhtml">正确章节</a></nav></body></html>`), "OEBPS/Nav/toc.xhtml")
	if b.chapters[0].Title != "正确章节" {
		t.Fatal("landmarks/page-list replaced the table of contents", b.chapters[0])
	}
	for _, raw := range []string{"", "<container/><container/>", "<container>", `<!DOCTYPE x [<!ENTITY y "expanded">]><x/>`, strings.Repeat("<a>", 70) + strings.Repeat("</a>", 70)} {
		var v any
		if epubXML([]byte(raw), &v) == nil {
			t.Fatal("invalid or unbounded XML accepted", raw)
		}
	}
	for _, reference := range []string{"../../outside", "%2e%2e/%2e%2e/outside", "https://example.invalid/x", "//example.invalid/x", "/absolute", "file:///private/x", "data:text/plain,x", "a?key=private", `a\b`} {
		if _, _, err := epubPath("OEBPS/chapter.xhtml", reference); err == nil {
			t.Fatal("unsafe member reference accepted", reference)
		}
	}
	t.Log("EPUB3 only toc supplies chapter labels, not landmarks/page-list; multiple roots/truncation/entities/depth and escaping/remote member references rejected")
}
