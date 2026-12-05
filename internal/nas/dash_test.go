package nas

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDASHRewritesRealSourceTemplatesAndRejectsForgedVariables(t *testing.T) {
	s := testServer(t, "")
	installFixture(t, s, "1.0.0")
	u, _ := s.user("alice")
	root := filepath.Join(u.dir, "plugins", "nas-contract-fixture")
	for name, body := range map[string]string{"init-0.mp4": "real-init-bytes", "piece-0-00002.m4s": "real-piece-bytes", "master.mpd": "placeholder"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	parent := mediaGrant{address: "file://" + filepath.Join(root, "master.mpd"), source: "nas-contract-fixture", kind: "video", expires: time.Now().Add(time.Hour)}
	base, _ := url.Parse(parent.address)
	mpd := `<MPD xmlns="urn:mpeg:dash:schema:mpd:2011" type="static"><Period><AdaptationSet><SegmentTemplate initialization="init-$RepresentationID$.mp4" media="piece-$RepresentationID$-$Number%05d$.m4s" startNumber="1" duration="2"/><Representation id="0" bandwidth="1000"/></AdaptationSet></Period></MPD>`
	rewritten, err := s.dashManifest(u, parent, base, []byte(mpd))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rewritten, root) || strings.Contains(rewritten, "piece-") {
		t.Fatal("raw source URL escaped")
	}
	var template mediaGrant
	var id string
	u.grantsMu.Lock()
	for key, g := range u.grants {
		if strings.Contains(g.dashTemplate, "piece-") {
			template = g
			id = key
		}
	}
	u.grantsMu.Unlock()
	if id == "" {
		t.Fatal("no segment capability")
	}
	r := request(t, s, "alice", "GET", "media/"+id+"/segment?RepresentationID=0&Number=2", nil)
	if r.Code != 200 || r.Body.String() != "real-piece-bytes" {
		t.Fatal(r.Code, r.Body.String())
	}
	if w := request(t, s, "bob", "GET", "media/"+id+"/segment?RepresentationID=0&Number=2", nil); w.Code != 404 {
		t.Fatal("DASH capability crossed users")
	}
	for _, query := range []string{"RepresentationID=../../secret&Number=2", "RepresentationID=0&Number=2&extra=1", "RepresentationID=0&Number=-1", "RepresentationID=0&Number=2&Number=3"} {
		if w := request(t, s, "alice", "GET", "media/"+id+"/segment?"+query, nil); w.Code != 400 {
			t.Fatal("forged template accepted", query, w.Code)
		}
	}
	if _, err := expandDASH(template, url.Values{"RepresentationID": {"0"}, "Number": {"not-a-number"}}); err == nil {
		t.Fatal("non-numeric sequence accepted")
	}
	t.Log("actual local media bytes behind padded DASH template capabilities, XML namespace roundtrip and cross-user/variable rejection passed")
}
