package nas

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Authored contract-only resource provider. It never starts a transfer engine or
// contacts a remote platform; the real JS bridge/storage/media serving are used.
const resourceFixtureScript = `
const track={id:'owned-resource',name:'自有资源',resourceUrl:'https://example.test/authored.wav',resourceType:'music'};
const file={index:1,name:'自有.wav',size:176444,mediaType:'music',path:'__RESOURCE_OWNED_PATH__'};
function snapshot(){return host.storage.get('library')||{favorites:[track],folders:[{id:'folder-owned',name:'原文件夹',resources:[track]}],searchHistory:[{id:'search-owned',query:'自有',label:'自有'}],playbackHistory:[],supportsFileSelection:true,undoAvailable:false};}
function state(){return {id:track.id,name:track.name,state:host.storage.get('transfer')||'paused',progress:.25,size:176444,downloaded:44111,downloadRate:1000,savePath:host.dir,files:[file]};}
export function home(){return{sections:[{title:'资源',tracks:[track]}]}};
export function stream(){return{url:'file://'+host.dir+'/owned.wav',type:'wav'}};
export function resourceAction({id,action}){if(id!==track.id)throw Error('wrong resource');let value=state();if(['start','resume'].includes(action))host.storage.set('transfer','downloading');if(action==='pause')host.storage.set('transfer','paused');if(action==='remove')host.storage.set('removed',true);host.storage.set('lastTransfer',action);return state()};
export function like({id,on}){const value=snapshot();value.favorites=on?[track]:[];host.storage.set('library',value)};
export function resourceLibrary(input={}){
 const value=snapshot(),action=input.action||'snapshot';let extra={};host.storage.set('lastRequest',input);
 if(action==='createFolder'){value.folders.push({id:'folder-'+value.folders.length,name:input.name,resources:input.resourceId?[track]:[]});}
 if(action==='renameFolder')value.folders.find(f=>f.id===input.id).name=input.name;
 if(action==='removeFolder'){host.storage.set('undoFolders',value.folders);value.folders=value.folders.filter(f=>f.id!==input.id);value.undoAvailable=true;}
 if(action==='undo'){value.folders=host.storage.get('undoFolders')||value.folders;value.undoAvailable=false;}
 if(action==='addToFolder')value.folders.find(f=>f.id===input.id).resources.push({...track,id:input.fileIndices?'owned-file-'+input.fileIndices[0]:track.id});
 if(action==='removeFromFolder')value.folders.find(f=>f.id===input.id).resources=value.folders.find(f=>f.id===input.id).resources.filter(t=>t.id!==input.resourceId);
 if(action==='favoriteFiles')value.favorites.push({...track,id:'owned-file-'+input.fileIndices[0]});
 if(action==='clearSearchHistory')value.searchHistory=[];
 if(action==='removeSearchHistory')value.searchHistory=value.searchHistory.filter(e=>e.id!==input.id);
 if(action==='clearPlaybackHistory')value.playbackHistory=[];
 if(action==='removePlaybackHistory')value.playbackHistory=value.playbackHistory.filter(e=>e.id!==input.id);
 if(action==='recordPlayback')value.playbackHistory=[{id:input.id,resourceId:track.id,fileIndex:1,track:input.track,position:input.position,duration:input.duration}];
 if(action==='playFile'){const playable={...track,id:'owned-file-1',resourceParentId:track.id,resourceFileIndex:1,duration:24000};extra={playable,queue:[{...playable,id:'owned-file-0'},playable]};}
 if(action==='search')extra.searchResult={tracks:input.offset?[track,{...track,id:'second-resource',name:'第二资源'}]:[track],more:!input.offset,nextOffset:777,total:2};
 if(action==='downloads')extra.downloads=host.storage.get('removed')?[]:[{resource:track,state:state()}];
 host.storage.set('library',value);return {...value,...extra};
};`

func installResourceFixture(t *testing.T, s *Server, subject string) {
	t.Helper()
	u, err := s.user(subject)
	if err != nil {
		t.Fatal(err)
	}
	ownedPath := filepath.Join(u.dir, "plugin-data", "resource-owned", "torrent", "downloads", "owned.wav")
	if err = os.MkdirAll(filepath.Dir(ownedPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(ownedPath, wavBytes(), 0600); err != nil {
		t.Fatal(err)
	}
	quoted, _ := json.Marshal(ownedPath)
	script := strings.ReplaceAll(resourceFixtureScript, "'__RESOURCE_OWNED_PATH__'", string(quoted))
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range map[string][]byte{
		"plugin.json": []byte(`{"id":"resource-owned","name":"资源验收","version":"1.0.0","permissions":{"network":[]}}`),
		"index.js":    []byte(script), "owned.wav": wavBytes(),
	} {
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
	pending := unpack[map[string]any](t, upload(t, s, subject, "api/plugins/upload", "resource-owned.zip", b.Bytes()))
	unpack[map[string]any](t, request(t, s, subject, "POST", "api/plugins", map[string]any{"operation": "install", "ticket": pending["ticket"], "permissionsSHA256": pending["permissionsSHA256"]}))
}
func resourceRPC(t *testing.T, s *Server, subject string, input map[string]any) map[string]any {
	t.Helper()
	return unpack[map[string]any](t, rpc(t, s, subject, map[string]any{"source": "resource-owned", "method": "resourceLibrary", "resource": input}))
}
func TestResourceActualJSStorageRestartAndPrivateLocations(t *testing.T) {
	dir := t.TempDir()
	s := testServer(t, dir)
	installResourceFixture(t, s, "alice")
	resourceRPC(t, s, "alice", map[string]any{"action": "createFolder", "name": "自有新目录"})
	result := resourceRPC(t, s, "alice", map[string]any{"action": "renameFolder", "id": "folder-1", "name": "改名目录"})
	if len(result["folders"].([]any)) != 2 {
		t.Fatal(result)
	}
	resourceRPC(t, s, "alice", map[string]any{"action": "favoriteFiles", "resourceId": "owned-resource", "fileIndices": []int{1}})
	playback := map[string]any{"id": "owned-file-1", "source": "resource-owned", "name": "自有资源", "resourceParentId": "owned-resource", "resourceFileIndex": 1}
	resourceRPC(t, s, "alice", map[string]any{"action": "recordPlayback", "id": "owned-file-1", "track": playback, "position": 7250, "duration": 24000})
	out := rpc(t, s, "alice", map[string]any{"source": "resource-owned", "method": "resourceAction", "id": "owned-resource", "action": "inspect"})
	state := unpack[map[string]any](t, out)
	file := state["files"].([]any)[0].(map[string]any)
	if file["available"] != true || file["path"] != nil || file["url"] != nil || state["savePath"] != nil {
		t.Fatal("private location exposed", out.Body.String())
	}
	downloads := resourceRPC(t, s, "alice", map[string]any{"action": "downloads"})
	raw, _ := json.Marshal(downloads)
	if bytes.Contains(raw, []byte(dir)) || strings.Contains(string(raw), `"savePath"`) || strings.Contains(string(raw), `"path"`) {
		t.Fatal("nested transfer private path exposed")
	}
	u, _ := s.user("alice")
	storage := filepath.Join(u.dir, "plugin-data", "resource-owned", "storage.json")
	before, err := os.ReadFile(storage)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = testServer(t, dir)
	after, err := os.ReadFile(storage)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("restart changed unopened plugin storage")
	}
	result = resourceRPC(t, s, "alice", map[string]any{"action": "snapshot"})
	entry := result["playbackHistory"].([]any)[0].(map[string]any)
	if entry["position"] != float64(7250) || entry["duration"] != float64(24000) {
		t.Fatal(entry)
	}
	if rpc(t, s, "bob", map[string]any{"source": "resource-owned", "method": "resourceLibrary", "resource": map[string]any{"action": "snapshot"}}).Code != 404 {
		t.Fatal("another subject reached resource library")
	}
	t.Log("actual ZIP/JS create/rename/selected-file favorite/record7250; process object restart storage byte-identical; private path/URL removed while readiness retained; other subject404")
}
