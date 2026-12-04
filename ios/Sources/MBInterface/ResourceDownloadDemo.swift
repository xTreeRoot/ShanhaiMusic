#if DEBUG
import Foundation

/// 预先写入一笔下载，覆盖系统从存盘恢复后用户续用后台下载的路径。
func resourceBackgroundFixture(in folder: URL, data: URL) throws -> URL {
    let magnet = "magnet:?xt=urn:btih:" + String(repeating: "d", count: 40)
    let state = data.appendingPathComponent("torrent")
    try FileManager.default.createDirectory(at: state, withIntermediateDirectories: true)
    let tasks: [[String: Any]] = [["magnet": magnet, "downloading": true, "paused": false]]
    try JSONSerialization.data(withJSONObject: tasks).write(to: state.appendingPathComponent("tasks.json"), options: .atomic)
    setenv("MB_BT_TEST_OFFLINE", "1", 1)
    let manifest = #"{"id":"fixture","name":"后台下载验收","version":"1.0.0","permissions":{"torrent":true}}"#
    let script = #"""
    const resource={id:'sample',name:'恢复的下载任务',resourceType:'other'};
    export function home(){return {sections:[]};}
    export async function resourceLibrary(input){
        if(input.action!=='downloads')return {};
        const tasks=await host.torrent({action:'list'});
        return {downloads:tasks.map(state=>({resource,state}))};
    }
    """#
    try manifest.write(to: folder.appendingPathComponent("plugin.json"), atomically: true, encoding: .utf8)
    try script.write(to: folder.appendingPathComponent("index.js"), atomically: true, encoding: .utf8)
    return folder
}

/// UI 回归专用的合成资源，不连接 BT 网络、不携带真实信息源。
func resourceDownloadFixture(in folder: URL) throws -> URL {
    let manifest = #"{"id":"fixture","name":"资源验收插件","version":"1.0.0","permissions":{"torrent":true},"navigation":[{"title":"资源列表","page":"resources"}]}"#
    let script = #"""
    const track={id:'resource',name:'BT 界面验收资源',duration:0,resourceType:'other',resourceUrl:'magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'};
    let state='ready';
    export function home(){return {sections:[{links:[{title:'资源列表',page:'resources'}]}]};}
    export function browse(){return {title:'资源列表',sections:[{tracks:[track]}]};}
    export function search(){return {tracks:[track],more:false};}
    export function resourceAction({action}){
      if(action==='start'||action==='resume')state='downloading';
      if(action==='pause')state='paused';
      return {id:'resource',state,size:131072,downloaded:65536,progress:0.5,downloadRate:1024,files:[{index:0,name:'fixture.bin',size:131072,downloaded:65536}]};
    }
    """#
    try manifest.write(to: folder.appendingPathComponent("plugin.json"), atomically: true, encoding: .utf8)
    try script.write(to: folder.appendingPathComponent("index.js"), atomically: true, encoding: .utf8)
    return folder
}

/// 资源库交互回归的合成合同，不访问网络或创建真实下载。
func resourceLibraryFixture(in folder: URL) throws -> URL {
    let storage = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0].appendingPathComponent("Downloads/fixture/验收下载", isDirectory: true)
    try FileManager.default.createDirectory(at: storage, withIntermediateDirectories: true)
    try Data("Storage opening regression".utf8).write(to: storage.appendingPathComponent("storage-check.txt"))
    let encodedStorage = String(decoding: try JSONEncoder().encode(storage.path), as: UTF8.self)
    let clip: URL?
    if let path = ProcessInfo.processInfo.environment["MB_RESOURCE_VIDEO_FIXTURE"] {
        let target = storage.appendingPathComponent("surface-fixture.mp4")
        try Data(contentsOf: URL(fileURLWithPath: path)).write(to: target, options: .atomic)
        clip = target
    } else { clip = nil }
    let encodedClip = String(decoding: try JSONEncoder().encode(clip?.absoluteString), as: UTF8.self)
    let encodedClipPath = String(decoding: try JSONEncoder().encode(clip?.path), as: UTF8.self)
    let manifest = #"{"id":"fixture","name":"资源库验收插件","version":"1.0.0","minAppVersion":"0.1.30","permissions":{"torrent":true}}"#
    let script = #"""
    const track={id:'resource',name:'混合资源验收',duration:0,resourceType:'mixed'};
    const watched={id:'file',name:'已观看视频',resourceParentId:'resource',resourceFileIndex:0,resourceType:'video'};
    const downloadedVideo={id:'downloaded-video',name:'本地视频首帧验收',resourceParentId:'resource',resourceFileIndex:0,resourceType:'video'};
    const complete=clipPath?{id:'resource',state:'complete',transport:'torrent',progress:1,files:[{index:0,name:'surface-fixture.mp4',size:1,downloaded:1,mediaType:'video',path:clipPath}]}:null;
    let history=[{id:'file',resourceId:'resource',fileIndex:0,track:watched,position:42000,duration:90000,updatedAt:1796200000000}];
    let removed=[],undo=false,state='ready',taskExists=false,selectedFiles=[],metadataMode=false,metadataInspects=0;
    let folders=[{id:'folder',name:'示例资源目录',resources:[track]}], favorites=[track];
    const pinnedVideo={id:'resource-file:resource:0',name:'未完成视频.mkv',resourceParentId:'resource',resourceFileIndex:0,resourceType:'video'};
    function snapshot(){return {searchHistory:[{id:'query',query:'历史关键词',label:'历史关键词'}],favorites,folders,playbackHistory:history,undoAvailable:undo,supportsFileSelection:true};}
    export function home(){return {sections:[]};}
    export async function resourceLibrary(input){
      if(input.action==='clearPlaybackHistory'){removed=history;history=[];undo=true;}
      if(input.action==='undo'){history=removed;undo=false;}
      if(input.action==='favoriteFiles'){
        if(input.resourceId!=='resource'||String(input.fileIndices)!=='0')throw new Error('选中文件错误');
        favorites=[track,pinnedVideo];
      }
      if(input.action==='createFolder')folders.push({id:'new',name:input.name,resources:[]});
      const result=snapshot();
      if(input.action==='search'){
        if(input.query==='paging-fixture') {
          const items=input.offset ? [{...track,id:'page-end',name:'第二页验收条目'}] : Array.from({length:24},(_,i)=>({...track,id:'page-'+i,name:'分页验收条目 '+i}));
          result.searchResult={tracks:items,total:25,more:!input.offset};
          return result;
        }
        metadataMode=String(input.query||'').startsWith('magnet:');metadataInspects=0;
        if(metadataMode)for(let i=0;i<12000;i++)await Promise.resolve();
        const tracks=input.query==='no-results'||(input.mediaType&&input.mediaType!=='mixed')?[]:[metadataMode?{...track,name:'正在解析磁力信息…'}:track];
        result.searchResult={tracks,total:tracks.length,more:false,resourceSources:metadataMode?[]:[
          {name:'Fixture A',state:'complete'},{name:'Fixture B',state:'complete'}
        ]};
      }
      if(input.action==='downloads')result.downloads=taskExists||complete?[{resource:track,state:complete||{id:'resource',state,progress:.5,downloadRate:state==='paused'?0:1024,files:[]}}]:[];
      if(input.action==='playFile'&&complete){result.playable=downloadedVideo;result.queue=[downloadedVideo];}
      return result;
    }
    export function pauseResourceDownloads(){if(taskExists)state='paused';}
    export function resourceAction({action,fileIndex}){
      if(complete)return complete;
      if(metadataMode){
        if(action==='start')throw new Error('仅解析时不能下载内容');
        if(action==='inspect')metadataInspects++;
        if(metadataInspects<2)return {id:'resource',name:'bare-hash',state:'metadata',files:[]};
        return {id:'resource',name:'真实资源名称',state:'ready',files:[{index:0,name:'解析后的视频.mkv',size:100,downloaded:0,mediaType:'video',streamable:true}]};
      }
      if(action==='remove'){taskExists=false;return {id:'resource',state:'removed',files:[]};}
      if(action==='pause')state='paused';
      if(action==='startFile'){if(fileIndex!==0)throw new Error('下载了错误的文件');selectedFiles=[fileIndex];}
      if(action==='start')selectedFiles=[0,1,2];
      if(['resume','start','startFile'].includes(action)){taskExists=true;state='downloading';}
      const files=[{index:0,name:'未完成视频.mkv',size:100,downloaded:50,mediaType:'video'},{index:1,name:'原声音乐.flac',mediaType:'music',size:50,downloaded:0},{index:2,name:'封面.jpg',mediaType:'image',size:10,downloaded:0}];
      return {id:'resource',state,transport:'torrent',transferRequested:taskExists,progress:.5,downloadRate:1024,files:files.map(file=>({...file,selected:selectedFiles.includes(file.index)}))};}
    """#
    let playback = clip == nil ? "" : #"""
    export function stream(){return {url:clipURL,type:'mp4',decoder:'universal'};}
    export function video(){return stream();}
    """#
    try manifest.write(to: folder.appendingPathComponent("plugin.json"), atomically: true, encoding: .utf8)
    try ("const storagePath=" + encodedStorage + ";const clipURL=" + encodedClip + ";const clipPath=" + encodedClipPath + ";\n"
         + script.replacingOccurrences(of: "progress:.5,downloadRate:", with: "savePath:storagePath,progress:.5,downloadRate:")
         + "\n" + playback).write(to: folder.appendingPathComponent("index.js"), atomically: true, encoding: .utf8)
    return folder
}
#endif
