/** 真实资源页面的输入/写操作/分页/任务状态回归；不访问真人平台或启动BT网络。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import {fileURLToPath} from 'node:url';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
class Node {
 constructor(tag='',className='',text=''){Object.assign(this,{tag,className,textContent:text,children:[],handlers:{},value:'',checked:false,disabled:false,style:{}});this.classList={add(){},remove(){},toggle(){}};}
 append(...nodes){this.children.push(...nodes);}replaceChildren(...nodes){if(this.contains?.(context.document.activeElement))context.document.activeElement=context.document.body;this.children=nodes;}setAttribute(k,v){this[k]=v;}getAttribute(k){return this[k]??null;}addEventListener(k,f){(this.handlers[k]||=[]).push(f);}removeEventListener(){}get firstChild(){return this.children[0];}get lastChild(){return this.children.at(-1);}contains(n){return flat(this).includes(n);}get tagName(){return this.tag.toUpperCase();}focus(){context.document.activeElement=this;}get isConnected(){return true;}querySelectorAll(){return flat(this).filter(n=>['button','input','select'].includes(n.tag));}
 async fire(k,event={}){if(this.disabled&&k==='click')return;for(const f of this.handlers[k]||[])await f({preventDefault(){},target:this,...event});}
}
const flat=n=>[n,...n.children.flatMap(flat)];
const copy=x=>JSON.parse(JSON.stringify(x));
const track={source:'owned',id:'res-a',name:'自有资源',resourceUrl:'https://example.test/authored.wav',resourceType:'music'};
let model,calls=[],routes=[],played=[],modal,answers=[],allowed=true,replyOverride,timers=[],copied=[];
const fresh=()=>({favorites:[track],folders:[{id:'folder-a',name:'原文件夹',resources:[track]}],searchHistory:[{id:'q1',query:'旧检索',label:'旧检索'}],playbackHistory:[{id:'file:res-a:1',resourceId:'res-a',fileIndex:1,track:{...track,id:'file:res-a:1',resourceParentId:'res-a'},position:7000,duration:24000}],undoAvailable:false,supportsFileSelection:true,downloads:[{resource:track,state:{id:'res-a',name:'自有资源',state:'downloading',progress:.25,downloaded:25,size:100,downloadRate:20,files:[{index:1,name:'自有.wav',size:100,mediaType:'music',path:'/owned/file.wav'},{index:7,name:'自有说明.txt',size:55,downloaded:55,mediaType:'other',available:true}]}}]});
const request=async(source,method,args={})=>{
 calls.push({source,method,args:copy(args)});if(replyOverride)return replyOverride(source,method,args);
 if(method==='resourceAction'){const entry=model.downloads.find(x=>x.resource.id===args.id);if(args.action==='remove'){model.downloads=[];return {...entry.state,state:'removed'};}entry.state={...entry.state,state:({pause:'paused',resume:'downloading',start:'downloading'})[args.action]||entry.state.state};return copy(entry.state);}
 if(method==='like'){model.favorites=args.on?[...model.favorites,track]:model.favorites.filter(x=>x.id!==args.id);return {ok:true};}
 const input=args.resource||{},action=input.action||'snapshot';let extra={};
 if(action==='createFolder')model.folders.push({id:'created',name:input.name,resources:input.resourceId?[track]:[]});
 if(action==='renameFolder')model.folders.find(x=>x.id===input.id).name=input.name;
 if(action==='removeFolder'){model.folders=model.folders.filter(x=>x.id!==input.id);model.undoAvailable=true;}
 if(action==='addToFolder')model.folders.find(x=>x.id===input.id).resources.push({...track,id:input.fileIndices?'file:res-a:'+input.fileIndices[0]:track.id});
 if(action==='removeFromFolder')model.folders.find(x=>x.id===input.id).resources=model.folders.find(x=>x.id===input.id).resources.filter(x=>x.id!==input.resourceId);
 if(action==='removeSearchHistory')model.searchHistory=model.searchHistory.filter(x=>x.id!==input.id);
 if(action==='clearSearchHistory')model.searchHistory=[];
 if(action==='removePlaybackHistory')model.playbackHistory=model.playbackHistory.filter(x=>x.id!==input.id);
 if(action==='clearPlaybackHistory')model.playbackHistory=[];
 if(action==='favoriteFiles')model.favorites.push({...track,id:'file:res-a:'+input.fileIndices[0]});
 if(action==='undo'){model.folders=fresh().folders;model.undoAvailable=false;}
 if(action==='search')extra.searchResult={tracks:input.offset?[track,{...track,id:'res-b',name:'第二资源'}]:[track],more:!input.offset,nextOffset:777,total:2,resourceSources:[{name:'Owned index',state:'ok',count:2}]};
 if(action==='playFile')extra={playable:{...track,id:'file:res-a:1'},queue:[{...track,id:'file:res-a:0'},{...track,id:'file:res-a:1'}]};
 return {...copy(model),...extra};
};
const api={sourceApi:request,requestApi:async(route,input)=>{calls.push({route,input});return{url:'./media/owned-file',name:'自有说明.txt',size:55,downloaded:55,preview:'text'};},onModalEnd(){},stateApi:async()=>({}),events:new EventTarget(),navigate:r=>routes.push(r),el:(...a)=>new Node(...a),button:(label,fn,c='')=>{const n=new Node('button',c,label);n.addEventListener('click',fn);return n;},toast(){},artists:()=>'',formatTime:s=>String(s),image:()=>new Node('img'),showModal:n=>modal=n,ask:async()=>answers.shift()??null,confirmAction:async()=>allowed,copyText:async x=>copied.push(x)};
const context=vm.createContext({console,TextEncoder,Event,document:{querySelector:s=>s==='#modal-content'?{firstChild:modal}:{close(){modal=null;}},activeElement:null,body:{}},setTimeout:fn=>{timers.push(fn);return timers.length;},clearTimeout(){}}),modules=new Map();
async function load(name){if(modules.has(name))return modules.get(name);const m=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});modules.set(name,m);await m.link(spec=>spec==='./api.mjs'?new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context}):spec==='./discovery.mjs'?new vm.SyntheticModule(['editDiscovery'],function(){this.setExport('editDiscovery',()=>{});},{context}):load(spec.slice(2)));return m;}
const mod=await load('views.mjs');await mod.evaluate();
const make=async(route={view:'resource',source:'owned'})=>{model=fresh();calls=[];routes=[];played=[];timers=[];modal=null;replyOverride=null;answers=[];allowed=true;const target=new Node(),ctx={source:'owned',epoch:1,route,boot:{sources:[{info:{id:'owned',name:'Owned'},can:['resourceLibrary','resourceAction','like'],enabled:true}]},state:{favorites:[]},player:{play:(...a)=>played.push(a)}};await mod.namespace.createViews(ctx,target,1).render(route);return{target,ctx};};
const find=(target,label)=>{const n=flat(target).find(n=>n['aria-label']===label||n.tag==='button'&&n.textContent===label);assert.ok(n,'missing control: '+label);return n;};
let {target,ctx}=await make();
if(process.argv.includes('--file-probe')){({target,ctx}=await make({view:'resource-detail',source:'owned',track}));console.log('RESOURCE_FILE_OPEN='+flat(target).some(n=>n['aria-label']==='打开文件 自有说明.txt'));}
else if(process.argv.includes('--probe'))console.log('RESOURCE_FOLDER_EDITOR='+flat(target).some(n=>n.tag==='button'&&n.textContent==='新建文件夹'));
else {
 await find(target,'文件夹').fire('click');assert.equal(routes.at(-1).resourceTab,'folders');
 await find(target,'新建文件夹').fire('click');find(modal,'文件夹名称').value='新目录';await find(modal,'保存').fire('click');assert.ok(model.folders.some(x=>x.name==='新目录'));assert.equal(routes.at(-1).resourceTab,'folders');assert.equal(calls.at(-1).args.resource.action,'createFolder');
 ({target,ctx}=await make({view:'resource',source:'owned',resourceTab:'folders',folderID:'folder-a'}));await find(target,'重命名文件夹').fire('click');find(modal,'文件夹名称').value='重命名';await find(modal,'保存').fire('click');assert.equal(model.folders[0].name,'重命名');
 await find(target,'移出文件夹 自有资源').fire('click');assert.equal(model.folders[0].resources.length,0);
 allowed=false;await find(target,'删除文件夹').fire('click');assert.equal(model.folders.length,1);allowed=true;await find(target,'删除文件夹').fire('click');assert.equal(model.folders.length,0);await find(target,'撤销').fire('click');assert.equal(model.folders.length,1);
 ({target,ctx}=await make({view:'resource',source:'owned',resourceTab:'downloads'}));const focused=find(target,'筛选资源');focused.focus();await find(target,'暂停下载 自有资源').fire('click');assert.equal(context.document.activeElement?.['aria-label'],'筛选资源','task refresh retains filter input focus');assert.equal(model.downloads[0].state.state,'paused');const resume=find(target,'继续下载 自有资源');resume.focus();await resume.fire('click');assert.equal(context.document.activeElement?.['aria-label'],'暂停下载 自有资源','state-changing control retains stable task identity');assert.equal(model.downloads[0].state.state,'downloading');await find(target,'移除下载任务 自有资源').fire('click');assert.equal(model.downloads.length,0);assert.equal(calls.filter(x=>x.method==='resourceAction').map(x=>x.args.action).join(','),'pause,resume,remove');
 ({target,ctx}=await make({view:'resource',source:'owned',resourceTab:'history'}));await find(target,'继续播放 自有资源').fire('click');assert.equal(played.length,1);assert.equal(played[0][1],1,'selected file must map to its actual queue index');assert.equal(played[0][2],undefined);assert.equal(played[0][3],null);assert.equal(played[0][4],7,'resource history resume uses milliseconds converted to seconds');await find(target,'移除播放记录 自有资源').fire('click');assert.equal(model.playbackHistory.length,0);
 ({target,ctx}=await make({view:'resource',source:'owned',resourceTab:'discover',resource:{action:'search',query:'owned',offset:0}}));await find(target,'读取后续资源').fire('click');assert.equal(calls.at(-1).args.resource.offset,777);assert.equal(flat(target).filter(n=>n['aria-label']==='查看资源 自有资源').length,1,'dedup search page identities');assert.ok(find(target,'查看资源 第二资源'));
 ({target,ctx}=await make({view:'resource-detail',source:'owned',track}));await find(target,'打开文件 自有说明.txt').fire('click');assert.equal(calls.at(-1).route,'resource-file');assert.deepEqual(copy(calls.at(-1).input),{source:'owned',id:'res-a',index:7});assert.equal(flat(modal).find(n=>n.tag==='a').href,'./media/owned-file/download');const pick=find(target,'选择文件 自有.wav');pick.checked=true;await pick.fire('change');await find(target,'收藏所选文件').fire('click');assert.equal(calls.at(-1).args.resource.fileIndices[0],1);
 await find(target,'所选文件存为文件夹').fire('click');find(modal,'文件夹名称').value='所选目录';await find(modal,'保存').fire('click');assert.equal(calls.at(-1).args.resource.action,'createFolder');assert.equal(calls.at(-1).args.resource.fileIndices[0],1);
 ({target,ctx}=await make());let finish;replyOverride=()=>new Promise(resolve=>finish=resolve);await find(target,'新建文件夹').fire('click');find(modal,'文件夹名称').value='迟到目录';const pending=find(modal,'保存').fire('click');await Promise.resolve();await Promise.resolve();ctx.epoch=2;const count=flat(target).length;finish({...fresh(),folders:[{id:'late',name:'迟到目录',resources:[]}]});await pending;assert.equal(flat(target).length,count,'retired page must not publish late mutation snapshot');
 console.log('PASS actual resource views: folder create/rename/remove/undo, per-task pause/resume/remove, history correct queue-index+position,777cursor/dedup, selected-file favorite/folder, stale view response rejected');
}
