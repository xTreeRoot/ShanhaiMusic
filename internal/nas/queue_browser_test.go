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
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Owned real-JS/WAV app behind the same opaque-frame boundary. The test-only
// parent counter observes completed playback responses without exposing grants.
func TestQueueActualOpaqueBrowserProbe(t *testing.T) {
	directory := os.Getenv("SHANHAI_QUEUE_BROWSER_PROBE")
	barMode := os.Getenv("SHANHAI_PLAYER_BAR_BROWSER_PROBE") != ""
	rowsMode := os.Getenv("SHANHAI_CATALOG_ROWS_BROWSER_PROBE") != ""
	collectionsMode := os.Getenv("SHANHAI_COLLECTION_BROWSER_PROBE") != ""
	if collectionsMode {
		directory = os.Getenv("SHANHAI_COLLECTION_BROWSER_PROBE")
		barMode = true
	}
	if barMode && !collectionsMode {
		directory = os.Getenv("SHANHAI_PLAYER_BAR_BROWSER_PROBE")
	}
	if rowsMode {
		directory = os.Getenv("SHANHAI_CATALOG_ROWS_BROWSER_PROBE")
		barMode = true
	}
	resourceMode := os.Getenv("SHANHAI_RESOURCE_BROWSER_PROBE") != ""
	resourceFileMode := os.Getenv("SHANHAI_RESOURCE_FILE_BROWSER_PROBE") != ""
	if resourceFileMode {
		directory = os.Getenv("SHANHAI_RESOURCE_FILE_BROWSER_PROBE")
	}
	if resourceMode {
		directory = os.Getenv("SHANHAI_RESOURCE_BROWSER_PROBE")
	}
	if directory == "" {
		t.Skip("explicit owned probe directory required")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	parentModule, parentSHA := attachmentParentProbe(t)
	s := testServer(t, "")
	if resourceFileMode {
		installResourceFileFixture(t, s, "queue-browser")
	} else if resourceMode {
		installResourceFixture(t, s, "queue-browser")
	} else {
		script := `const tracks=[{id:'a',name:'清晨',artists:[{id:'author',name:'自有测试'}],duration:24000},{id:'b',name:'海岸线',artists:[{id:'author',name:'自有测试'}],duration:24000},{id:'c',name:'夜航',duration:24000}];
 export function home(){return {sections:[]}};
 export function stations(){return[{id:'station-owned',name:'自有电台'}]};
 export function stationNext({id}){const call=(host.storage.get('radioCalls')||0)+1;host.storage.set('radioCalls',call);host.storage.set('radioStation',id);const item=n=>({id:'radio-'+n,name:'电台'+n,duration:24000});if(call===1)return[1,2,3].map(item);if(call===2)return[3,4].map(item);if(call===3)return[4,5].map(item);return[5,6].map(item)};

 const directory=Array.from({length:20},(_,i)=>({id:'directory-'+(i+1),name:'目录'+(i+1),duration:24000}));
 export function browse({page}){const seen=host.storage.get('browsePages')||[];seen.push(page);host.storage.set('browsePages',seen);if(page==='browse-root')return{title:'目录验收',sections:[{tracks:directory,morePage:'browse-next'}]};if(page==='browse-next')return{title:'Later title',sections:[{tracks:[directory[19],{id:'directory-21',name:'目录21',duration:24000}],morePage:'browse-last'}]};if(page==='browse-last')return{sections:[{tracks:[{id:'directory-21',name:'目录21',duration:24000},{id:'directory-22',name:'目录22',duration:24000}],morePage:'browse-root'}]};throw Error('unexpected browse token')};
 export function search({offset=0,query}){const seen=host.storage.get('offsets')||[];seen.push(offset);host.storage.set('offsets',seen);if(query==='resume'){if(offset===0)return{tracks,more:true,nextOffset:990};if(offset===990)return{tracks:[tracks[2],{id:'d',name:'雨后',duration:24000}],more:true,nextOffset:1400};if(offset===1400)return{tracks:[{id:'d',name:'雨后',duration:24000},{id:'e',name:'山间',duration:24000}],more:false};throw Error('unexpected resume cursor')};if(offset===0)return{tracks:tracks.slice(0,1),more:true,nextOffset:707};if(offset===707)return{tracks,more:false};throw Error('unexpected cursor')};
 export async function stream({id}){if(id==='c')await new Promise(resolve=>setTimeout(resolve,1600));return{url:'file://'+host.dir+'/owned.wav',type:'wav'}};
 export function isLiked({ids}){const likes=host.storage.get('likes')||{};return Object.fromEntries(ids.map(id=>[id,!!likes[id]]))};
 export function like({id,on}){const likes=host.storage.get('likes')||{};likes[id]=on;host.storage.set('likes',likes)};
 export function lyrics({id}){return{lines:[{start:0,text:'歌词-'+id}]}};
 export function artist(){return{artist:{id:'author',name:'自有测试'},tracks}};`
		if rowsMode || collectionsMode {
			script += `
 for(const item of directory){item.artists=[{id:'author',name:'自有测试'},{id:'second',name:'另一位作者'}];item.album={id:'album-owned',name:'自有专辑'}};
 directory[1].unavailable=true;directory[1].unavailableReason='不可用';
 export function album(){return {album:{id:'album-owned',name:'自有专辑',imageUrl:'file://'+host.dir+'/cover.svg',released:'2026-12-06',artists:[{id:'author',name:'自有测试'}],saved:!!host.storage.get('albumSaved')},tracks:directory.slice(0,3)}};
 export function saveAlbum({on}){host.storage.set('albumSaved',on)};`
		}
		if collectionsMode {
			script += `
 export function account(){return {id:'owned-account'}};
 export function playlists(){return [{id:'list-a',name:'晨光',mine:true,imageUrl:'file://'+host.dir+'/cover.svg'},{id:'list-b',name:'海岸',mine:true},{id:'list-c',name:'夜航',mine:true}]};
 export function playlist({id,offset=0}){return {id,name:'晨光',owner:'自有测试',imageUrl:'file://'+host.dir+'/cover.svg',trackCount:20,mine:true,tracks:offset?directory.slice(5):directory.slice(0,5),more:!offset,nextOffset:offset?undefined:707}};
 export function renamePlaylist(){};export function deletePlaylist(){};`
		}
		raw := wavBytes()
		wave := append(append([]byte(nil), raw[:44]...), bytes.Repeat(raw[44:], 24)...)
		binary.LittleEndian.PutUint32(wave[4:], uint32(len(wave)-8))
		binary.LittleEndian.PutUint32(wave[40:], uint32(len(wave)-44))
		var buffer bytes.Buffer
		z := zip.NewWriter(&buffer)
		for name, data := range map[string][]byte{"plugin.json": []byte(`{"id":"queue-owned","name":"分页验收","version":"1.0.0","navigation":[{"page":"browse-root","title":"目录验收"}],"permissions":{"network":[]}}`), "index.js": []byte(script), "owned.wav": wave, "cover.svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="212" height="212"><rect width="212" height="212" fill="#c65d49"/><circle cx="106" cy="106" r="58" fill="#f9da9b"/></svg>`)} {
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
		if collectionsMode {
			for _, id := range []string{"sort-second", "sort-third"} {
				pending := unpack[map[string]any](t, upload(t, s, "queue-browser", "api/plugins/upload", "owned.zip", namedFixture(t, id, "1.0.0")))
				unpack[map[string]any](t, request(t, s, "queue-browser", "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
			}
		}
	}
	var completed, pages, attachmentControls atomic.Int32
	var writesMu sync.Mutex
	writes := []map[string]any{}
	resourceCalls := []map[string]any{}
	mediaRequests := []map[string]any{}
	launchPath := "/apps/shanhai/"
	if (resourceFileMode || barMode) && os.Getenv("SHANHAI_RESOURCE_FILE_PLAIN_ENTRY") == "" {
		launchPath += "_session/" + strings.Repeat("a", 43) + "/"
	}
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(parentModule) > 0 && r.URL.Path == "/probe/attachment-parent.mjs" {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(parentModule)
			return
		}
		if resourceFileMode && r.URL.Path == "/probe/save-csp-control" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!doctype html><title>自有附件CSP对照</title><a download="shanhai-save-csp-control-015.txt" href="/probe/save-owned-csp">保存自有CSP对照文件</a>`)
			return
		}
		if resourceFileMode && (r.URL.Path == "/probe/save-sandbox-control" || r.URL.Path == "/probe/save-frame-control") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			frame := `<iframe title="自有附件" sandbox="allow-scripts allow-forms allow-downloads" allow="autoplay" referrerpolicy="no-referrer" src="/probe/save-control"></iframe>`
			if r.URL.Path == "/probe/save-frame-control" {
				frame = `<iframe title="自有附件" src="/probe/save-control"></iframe>`
			}
			_, _ = io.WriteString(w, `<!doctype html><title>自有附件框架对照</title>`+frame)
			return
		}
		// Plain attachment control isolates browser embedding limitations from
		// app permissions, iframe isolation, source RPCs and grant paths.
		if resourceFileMode && r.URL.Path == "/probe/save-control" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!doctype html><title>自有附件对照</title><a download="shanhai-save-control-015.txt" href="/probe/save-owned">保存自有对照文件</a>`)
			return
		}
		if resourceFileMode && (r.URL.Path == "/probe/save-owned" || r.URL.Path == "/probe/save-owned-csp") {
			attachmentControls.Add(1)
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="shanhai-save-control-015.txt"`)
			w.Header().Set("Cache-Control", "no-store")
			if r.URL.Path == "/probe/save-owned-csp" {
				w.Header().Set("Content-Disposition", `attachment; filename="shanhai-save-csp-control-015.txt"`)
				w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox allow-scripts allow-forms allow-downloads")
			}
			http.ServeContent(w, r, "shanhai-save-control-015.txt", time.Time{}, strings.NewReader("authored shanhai attachment control 015\n"))
			return
		}
		if r.URL.Path == "/probe/status" {
			u, _ := s.user("queue-browser")
			state := u.snapshot()
			writesMu.Lock()
			requests := append([]map[string]any(nil), mediaRequests...)
			writesMu.Unlock()
			reply(w, map[string]any{"completed": completed.Load(), "pages": pages.Load(), "attachmentControls": attachmentControls.Load(), "position": state.Position, "source": state.Settings["source"], "mediaRequests": requests})
			return
		}
		if r.URL.Path == "/probe/after" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!doctype html><title>离页检查点</title><h1>离页检查点</h1><output id="saved" data-position="-1"></output><script>setInterval(()=>fetch('/probe/status').then(r=>r.json()).then(s=>{const n=document.querySelector('#saved');n.dataset.position=String(s.position);n.textContent=String(s.position)}),100)</script>`)
			return
		}
		if r.URL.Path == "/" && len(parentModule) > 0 {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, attachmentParentHTML(launchPath))
			return
		}
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, strings.Replace(`<!doctype html><title>山海队列验收</title><iframe title="山海" sandbox="allow-scripts allow-forms allow-downloads" allow="autoplay" referrerpolicy="no-referrer" src="/apps/shanhai/" style="width:100%;height:90vh;border:0"></iframe><output id="completed" data-count="0"></output><output id="source-pages" data-count="0"></output><a href="/probe/after">离开验收页</a><script>setInterval(()=>fetch('/probe/status').then(r=>r.json()).then(s=>{const o=document.querySelector('#completed');o.dataset.count=String(s.completed);o.textContent=String(s.completed);const p=document.querySelector('#source-pages');p.dataset.count=String(s.pages);p.textContent=String(s.pages)}),100)</script>`, `src="/apps/shanhai/"`, `src="`+launchPath+`"`, 1))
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
		if (resourceFileMode || barMode) && strings.HasPrefix(r.URL.Path, launchPath) {
			r.URL.Path = "/apps/shanhai/" + strings.TrimPrefix(r.URL.Path, launchPath)
		}
		catalogRead := false
		var inputState *stateEdit
		if r.URL.Path == "/apps/shanhai/api/source" {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
			var input sourceCall
			_ = json.Unmarshal(body, &input)
			catalogRead = input.Method == "search" || input.Method == "browse"
			if resourceMode {
				writesMu.Lock()
				resourceCalls = append(resourceCalls, map[string]any{"method": input.Method, "action": input.Resource.Action, "id": input.ID, "resourceID": input.Resource.ResourceID, "position": input.Resource.Position})
				writesMu.Unlock()
			}
		}
		if r.URL.Path == "/apps/shanhai/api/state" && r.Method == "POST" {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
			inputState = &stateEdit{}
			_ = json.Unmarshal(body, inputState)
		}
		recorder := httptest.NewRecorder()
		s.ServeHTTP(recorder, r)
		for name, values := range recorder.Header() {
			for _, value := range values {
				w.Header().Add(name, value)
			}
		}
		prefix := "http://" + r.Host + launchPath
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src "+prefix+"; style-src "+prefix+"; connect-src "+prefix+"; img-src "+prefix+" data: blob:; media-src "+prefix+" blob:; object-src 'none'; base-uri 'none'; form-action "+prefix+"; frame-ancestors http://"+r.Host+"; sandbox allow-scripts allow-forms allow-downloads")
		w.WriteHeader(recorder.Code)
		written, copyError := io.Copy(w, recorder.Body)
		if resourceFileMode && strings.HasPrefix(r.URL.Path, "/apps/shanhai/media/") {
			entry := map[string]any{"method": r.Method, "status": recorder.Code, "attachment": strings.HasPrefix(recorder.Header().Get("Content-Disposition"), "attachment"), "contentType": recorder.Header().Get("Content-Type"), "bytesWritten": written, "copySucceeded": copyError == nil}
			writesMu.Lock()
			mediaRequests = append(mediaRequests, entry)
			writesMu.Unlock()
		}
		if r.URL.Path == "/apps/shanhai/api/play" {
			completed.Add(1)
		}
		if catalogRead && recorder.Code == 200 {
			pages.Add(1)
		}
		if inputState != nil {
			entry := map[string]any{"operation": inputState.Operation, "position": inputState.Position, "status": recorder.Code}
			if inputState.Write != nil {
				entry["sequence"] = inputState.Write.Sequence
			}
			writesMu.Lock()
			writes = append(writes, entry)
			writesMu.Unlock()
		}
	}))
	defer local.Close()
	b, _ := json.MarshalIndent(map[string]any{"url": local.URL + "/", "launchPath": launchPath, "parentModuleSHA256": parentSHA, "pid": os.Getpid(), "syntheticOnly": true, "dataRoot": s.cfg.DataDir, "stopFile": filepath.Join(directory, "stop")}, "", "  ")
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
				var dataBytes int64
				_ = filepath.Walk(s.cfg.DataDir, func(_ string, info os.FileInfo, err error) error {
					if err == nil && info.Mode().IsRegular() {
						dataBytes += info.Size()
					}
					return err
				})
				offsets, _ := os.ReadFile(filepath.Join(u.dir, "plugin-data", "queue-owned", "storage.json"))
				var storage map[string]any
				_ = json.Unmarshal(offsets, &storage)
				writesMu.Lock()
				recorded := append([]map[string]any(nil), writes...)
				resourceRecorded := append([]map[string]any(nil), resourceCalls...)
				mediaRecorded := append([]map[string]any(nil), mediaRequests...)
				writesMu.Unlock()
				result, _ := json.MarshalIndent(map[string]any{"mediaRequests": mediaRecorded, "resourceCalls": resourceRecorded, "stateWrites": recorded, "completedPlaybackRequests": completed.Load(), "sourcePageRequests": pages.Load(), "actualSourceOffsets": storage["offsets"], "actualBrowseTokens": storage["browsePages"], "actualRadioCalls": storage["radioCalls"], "actualRadioStation": storage["radioStation"], "savedContinuation": state.Continuation, "savedQueueIDs": ids, "savedOrder": state.Order, "savedShuffle": state.Settings["shuffle"], "savedRepeat": state.Settings["repeat"], "savedIndex": state.Index, "savedPosition": state.Position, "temporaryDataBytesBeforeCleanup": dataBytes}, "", "  ")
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
