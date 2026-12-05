package nas

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// Owned real-JS/WAV app behind the same opaque-frame boundary. The test-only
// parent counter observes completed playback responses without exposing grants.
func TestQueueActualOpaqueBrowserProbe(t *testing.T) {
	directory := os.Getenv("SHANHAI_QUEUE_BROWSER_PROBE")
	if directory == "" {
		t.Skip("explicit owned probe directory required")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	s := testServer(t, "")
	script := `const tracks=[{id:'a',name:'清晨',artists:[{id:'author',name:'自有测试'}],duration:24000},{id:'b',name:'海岸线',artists:[{id:'author',name:'自有测试'}],duration:24000},{id:'c',name:'夜航',duration:24000}];
 export function home(){return {sections:[]}};
 export function search({offset=0}){const seen=host.storage.get('offsets')||[];seen.push(offset);host.storage.set('offsets',seen);if(offset===0)return{tracks:tracks.slice(0,1),more:true,nextOffset:707};if(offset===707)return{tracks,more:false};throw Error('unexpected cursor')};
 export async function stream({id}){if(id==='c')await new Promise(resolve=>setTimeout(resolve,1600));return{url:'file://'+host.dir+'/owned.wav',type:'wav'}};
 export function lyrics({id}){return{lines:[{start:0,text:'歌词-'+id}]}};
 export function artist(){return{artist:{id:'author',name:'自有测试'},tracks}};`
	raw := wavBytes()
	wave := append(append([]byte(nil), raw[:44]...), bytes.Repeat(raw[44:], 24)...)
	binary.LittleEndian.PutUint32(wave[4:], uint32(len(wave)-8))
	binary.LittleEndian.PutUint32(wave[40:], uint32(len(wave)-44))
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	for name, data := range map[string][]byte{"plugin.json": []byte(`{"id":"queue-owned","name":"分页验收","version":"1.0.0","permissions":{"network":[]}}`), "index.js": []byte(script), "owned.wav": wave} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	pending := unpack[map[string]any](t, upload(t, s, "queue-browser", "api/plugins/upload", "owned.zip", buffer.Bytes()))
	unpack[map[string]any](t, request(t, s, "queue-browser", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
	var completed atomic.Int32
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/probe/status" {
			reply(w, map[string]any{"completed": completed.Load()})
			return
		}
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!doctype html><title>山海队列验收</title><iframe title="山海" sandbox="allow-scripts allow-forms allow-downloads" allow="autoplay" referrerpolicy="no-referrer" src="/apps/shanhai/" style="width:100%;height:90vh;border:0"></iframe><output id="completed" data-count="0"></output><script>setInterval(()=>fetch('/probe/status').then(r=>r.json()).then(s=>{const o=document.querySelector('#completed');o.dataset.count=String(s.completed);o.textContent=String(s.completed)}),100)</script>`)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" && origin != "null" && origin != "http://"+r.Host {
			w.WriteHeader(403)
			return
		}
		if origin == "null" {
			w.Header().Set("Access-Control-Allow-Origin", "null")
			w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Shanhai-Request")
		}
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		r.Header.Del("Origin")
		r.Header.Del("Sec-Fetch-Site")
		r.Header.Set("X-NAS-App-Token", testToken)
		r.Header.Set("X-NAS-User", "queue-browser")
		recorder := httptest.NewRecorder()
		s.ServeHTTP(recorder, r)
		for name, values := range recorder.Header() {
			for _, value := range values {
				w.Header().Add(name, value)
			}
		}
		prefix := "http://" + r.Host + "/apps/shanhai/"
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src "+prefix+"; style-src "+prefix+"; connect-src "+prefix+"; img-src "+prefix+" data:; media-src "+prefix+" blob:; object-src 'none'; base-uri 'none'; form-action "+prefix+"; frame-ancestors http://"+r.Host)
		w.WriteHeader(recorder.Code)
		_, _ = io.Copy(w, recorder.Body)
		if r.URL.Path == "/apps/shanhai/api/play" {
			completed.Add(1)
		}
	}))
	defer local.Close()
	b, _ := json.MarshalIndent(map[string]any{"url": local.URL + "/", "pid": os.Getpid(), "syntheticOnly": true, "stopFile": filepath.Join(directory, "stop")}, "", "  ")
	if err := os.WriteFile(filepath.Join(directory, "server.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("QUEUE_BROWSER_READY", local.URL)
	limit := time.NewTimer(10 * time.Minute)
	defer limit.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			if _, err := os.Stat(filepath.Join(directory, "stop")); err == nil {
				u, _ := s.user("queue-browser")
				state := u.snapshot()
				ids := []string{}
				for _, track := range state.Queue {
					ids = append(ids, track.ID)
				}
				result, _ := json.MarshalIndent(map[string]any{"completedPlaybackRequests": completed.Load(), "savedQueueIDs": ids, "savedOrder": state.Order, "savedShuffle": state.Settings["shuffle"], "savedRepeat": state.Settings["repeat"], "savedIndex": state.Index, "savedPosition": state.Position}, "", "  ")
				if err := os.WriteFile(filepath.Join(directory, "after.json"), result, 0600); err != nil {
					t.Fatal(err)
				}
				t.Log("owned queue probe stopped")
				return
			}
		case <-limit.C:
			t.Fatal("owned queue browser probe timed out")
		}
	}
}
