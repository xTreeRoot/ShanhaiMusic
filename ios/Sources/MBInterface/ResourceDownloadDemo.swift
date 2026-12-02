#if DEBUG
import Foundation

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
#endif
