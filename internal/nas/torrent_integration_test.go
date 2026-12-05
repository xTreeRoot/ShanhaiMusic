package nas

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"mygo-music/internal/torrent"
)

// This minimal BEP3/BEP9 peer transfers authored WAV bytes to the real pinned
// libtorrent helper. No mock helper, public tracker or third-party media is used.
func btEncode(v any) []byte {
	switch v := v.(type) {
	case string:
		return append([]byte(fmt.Sprint(len(v))+":"), []byte(v)...)
	case int:
		return []byte(fmt.Sprintf("i%de", v))
	case map[string]any:
		keys := []string{}
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b := []byte("d")
		for _, k := range keys {
			b = append(b, btEncode(k)...)
			b = append(b, btEncode(v[k])...)
		}
		return append(b, 'e')
	}
	panic("unsupported bencode")
}
func btDecode(b []byte) (any, int) {
	if len(b) == 0 {
		return nil, 0
	}
	if b[0] == 'd' {
		m := map[string]any{}
		at := 1
		for at < len(b) && b[at] != 'e' {
			k, n := btDecode(b[at:])
			if n == 0 {
				return nil, 0
			}
			at += n
			v, n := btDecode(b[at:])
			if n == 0 {
				return nil, 0
			}
			at += n
			key, ok := k.(string)
			if !ok {
				return nil, 0
			}
			m[key] = v
		}
		return m, at + 1
	}
	if b[0] == 'i' {
		end := bytes.IndexByte(b, 'e')
		if end < 0 {
			return nil, 0
		}
		var v int
		fmt.Sscanf(string(b[1:end]), "%d", &v)
		return v, end + 1
	}
	colon := bytes.IndexByte(b, ':')
	if colon < 1 {
		return nil, 0
	}
	var n int
	fmt.Sscanf(string(b[:colon]), "%d", &n)
	if n < 0 || len(b) < colon+1+n {
		return nil, 0
	}
	return string(b[colon+1 : colon+1+n]), colon + 1 + n
}
func authoredBTSeeder(t *testing.T, payload []byte) (string, string) {
	t.Helper()
	const pieceLength = 16384
	pieces := []byte{}
	for start := 0; start < len(payload); start += pieceLength {
		h := sha1.Sum(payload[start:min(start+pieceLength, len(payload))])
		pieces = append(pieces, h[:]...)
	}
	info := btEncode(map[string]any{"name": "Authored-CC0.wav", "length": len(payload), "piece length": pieceLength, "pieces": string(pieces)})
	hash := sha1.Sum(info)
	id := hex.EncodeToString(hash[:])
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	connections := map[net.Conn]bool{}
	t.Cleanup(func() {
		listener.Close()
		mu.Lock()
		for c := range connections {
			c.Close()
		}
		mu.Unlock()
		wg.Wait()
	})
	go func() {
		for {
			c, e := listener.Accept()
			if e != nil {
				return
			}
			mu.Lock()
			connections[c] = true
			mu.Unlock()
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer c.Close()
				defer func() { mu.Lock(); delete(connections, c); mu.Unlock() }()
				c.SetDeadline(time.Now().Add(40 * time.Second))
				handshake := make([]byte, 68)
				if _, e := io.ReadFull(c, handshake); e != nil || !bytes.Equal(handshake[28:48], hash[:]) {
					return
				}
				answer := append([]byte{19}, []byte("BitTorrent protocol")...)
				reserved := make([]byte, 8)
				reserved[5] = 16
				answer = append(answer, reserved...)
				answer = append(answer, hash[:]...)
				answer = append(answer, []byte(strings.Repeat("S", 20))...)
				if _, e := c.Write(answer); e != nil {
					return
				}
				send := func(body []byte) bool {
					packet := make([]byte, 4)
					binary.BigEndian.PutUint32(packet, uint32(len(body)))
					packet = append(packet, body...)
					_, e := c.Write(packet)
					return e == nil
				}
				send(append([]byte{20, 0}, btEncode(map[string]any{"m": map[string]any{"ut_metadata": 1}, "metadata_size": len(info)})...))
				bitfield := make([]byte, (len(pieces)/20+7)/8)
				for i := 0; i < len(pieces)/20; i++ {
					bitfield[i/8] |= 1 << uint(7-i%8)
				}
				send(append([]byte{5}, bitfield...))
				send([]byte{1})
				remoteExtension := 1
				for {
					header := make([]byte, 4)
					if _, e := io.ReadFull(c, header); e != nil {
						return
					}
					n := int(binary.BigEndian.Uint32(header))
					if n == 0 {
						continue
					}
					if n > 128<<10 {
						return
					}
					body := make([]byte, n)
					if _, e := io.ReadFull(c, body); e != nil {
						return
					}
					if body[0] == 20 && len(body) > 2 {
						v, _ := btDecode(body[2:])
						m, _ := v.(map[string]any)
						if body[1] == 0 {
							if ex, ok := m["m"].(map[string]any); ok {
								if v, ok := ex["ut_metadata"].(int); ok {
									remoteExtension = v
								}
							}
						} else if body[1] == 1 && m["msg_type"] == 0 {
							piece, _ := m["piece"].(int)
							start := piece * 16384
							if start >= 0 && start < len(info) {
								reply := append([]byte{20, byte(remoteExtension)}, btEncode(map[string]any{"msg_type": 1, "piece": piece, "total_size": len(info)})...)
								reply = append(reply, info[start:min(start+16384, len(info))]...)
								send(reply)
							}
						}
					} else if body[0] == 6 && len(body) == 13 {
						piece := int(binary.BigEndian.Uint32(body[1:5]))
						begin := int(binary.BigEndian.Uint32(body[5:9]))
						length := int(binary.BigEndian.Uint32(body[9:13]))
						start := piece*pieceLength + begin
						if length <= 0 || length > 16384 || start < 0 || start+length > len(payload) {
							return
						}
						reply := append([]byte{7}, body[1:9]...)
						reply = append(reply, payload[start:start+length]...)
						if !send(reply) {
							return
						}
					}
				}
			}()
		}
	}()
	return "magnet:?xt=urn:btih:" + id + "&dn=Authored-CC0&x.pe=" + listener.Addr().String(), id
}
func TestRealBTEngineAuthoredPeerDownloadProxyRangeAndUserIsolation(t *testing.T) {
	binaryPath := os.Getenv("SHANHAI_BT_ENGINE")
	if binaryPath == "" {
		t.Skip("explicit real helper required")
	}
	if !filepath.IsAbs(binaryPath) {
		t.Fatal("absolute helper required")
	}
	old := torrent.EnginePath
	torrent.EnginePath = binaryPath
	defer func() { torrent.EnginePath = old }()
	t.Setenv("MB_BT_TEST_OFFLINE", "1")
	payload := wavBytes()
	magnet, id := authoredBTSeeder(t, payload)
	s := testServer(t, "")
	s.cfg.TorrentEnabled = true
	js := fmt.Sprintf(`const magnet=%q;let item;export async function stream(){item=await host.torrent({action:'inspect',magnet});for(let i=0;i<150;i++){item=await host.torrent({action:'status',id:item.id});if(item.files.length)break;await new Promise(resolve=>setTimeout(resolve,100));}const media=await host.torrent({action:'stream',id:item.id,index:0});return {url:media.url,type:'wav',headers:{'X-Authored':'not-a-real-secret'}}};export function account(){return null}`, magnet)
	b := new(bytes.Buffer)
	z := zip.NewWriter(b)
	for name, body := range map[string]string{"plugin.json": `{"id":"bt-authored-fixture","name":"Authored BT peer","main":"index.js","permissions":{"torrent":true}}`, "index.js": js} {
		f, _ := z.Create(name)
		fmt.Fprint(f, body)
	}
	z.Close()
	p := unpack[map[string]any](t, upload(t, s, "alice", "api/plugins/upload", "bt.zip", b.Bytes()))
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": p["ticket"], "permissionsSHA256": p["permissionsSHA256"]}))
	play := unpack[map[string]string](t, request(t, s, "alice", "POST", "api/play", map[string]any{"source": "bt-authored-fixture", "id": "owned"}))
	route := strings.TrimPrefix(play["url"], "./")
	full := request(t, s, "alice", "GET", route, nil)
	if full.Code != 200 || !bytes.Equal(full.Body.Bytes(), payload) {
		t.Fatal("real BT payload differs", full.Code, full.Body.Len())
	}
	if w := request(t, s, "bob", "GET", route, nil); w.Code != 404 {
		t.Fatal("BT stream crossed users")
	}
	u, _ := s.user("alice")
	var grant mediaGrant
	u.grantsMu.Lock()
	grant = u.grants[strings.TrimPrefix(route, "media/")]
	u.grantsMu.Unlock()
	if len(grant.headers) != 0 {
		t.Fatal("source headers leaked into loopback BT stream")
	}
	if !u.plugins["bt-authored-fixture"].OwnsTorrentStream(grant.address) {
		t.Fatal("not a real BT stream capability")
	}
	if err := s.authorize(u, mediaGrant{source: "bt-authored-fixture", address: "http://127.0.0.1:1/_mbbt/forged/media.wav"}); err == nil {
		t.Fatal("arbitrary loopback accepted")
	}
	saved := filepath.Join(u.dir, "plugin-data", "bt-authored-fixture", "torrent", "downloads", id, "Authored-CC0.wav")
	data, e := os.ReadFile(saved)
	if e != nil || !bytes.Equal(data, payload) {
		t.Fatal("download did not land in user's app DATA", e)
	}
	// Use a real network client for a matching HTTP Range through the app.
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: s}
	go server.Serve(listener)
	defer server.Close()
	req, _ := http.NewRequest("GET", "http://"+listener.Addr().String()+"/apps/shanhai/"+route, nil)
	req.Header.Set("X-NAS-App-Token", testToken)
	req.Header.Set("X-NAS-User", "alice")
	req.Header.Set("Range", "bytes=4096-8191")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 206 || !bytes.Equal(out, payload[4096:8192]) {
		t.Fatal("BT Range bytes differ")
	}
	t.Log("real libtorrent BEP9 metadata + BEP3 authored peer download, full WAV and Range exact bytes, user DATA landing and cross-user/arbitrary-loopback denial passed")
}
