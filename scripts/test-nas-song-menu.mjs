/** 对照桌面歌曲菜单，回归真实 views 的复制、能力过滤、来源路由与右键/键盘入口。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import {fileURLToPath} from 'node:url';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
class Node {
 constructor(tag='',className='',text=''){Object.assign(this,{tag,className,textContent:text,children:[],handlers:{}});this.classList={add(){},remove(){},toggle(){}};}
 append(...nodes){this.children.push(...nodes);} replaceChildren(...nodes){this.children=nodes;}
 setAttribute(k,v){this[k]=v;} addEventListener(k,fn){(this.handlers[k]||=[]).push(fn);}
 get firstChild(){return this.children[0];} get lastChild(){return this.children.at(-1);}
 async fire(k,event={}){for(const fn of this.handlers[k]||[])await fn(event);}
}
const flat=n=>[n,...n.children.flatMap(flat)];
let modal,closed=0,copied=[],routes=[],calls=[],played=0,copyError,copyDeferred;
const owned={id:'owned',source:'details',name:'清晨',artists:[{id:'artist-a',name:'甲'},{id:'artist-b',name:'乙'}],album:{id:'album-a',name:'片刻'},showId:'podcast-a',url:'https://example.test/public-song',duration:24000};
let rows=[owned];
const api={requestApi:async()=>({fusion:{playlists:[]}}),sourceApi:async(source,method,args)=>{calls.push({source,method,args});return {tracks:rows};},stateApi:async()=>({}),events:new EventTarget(),navigate:route=>routes.push(route),el:(...args)=>new Node(...args),button:(label,fn)=>{const n=new Node('button','',label);n.addEventListener('click',fn);return n;},toast(){},artists:t=>(t.artists||[]).map(a=>a.name).join(' / ')||'未知作者',formatTime:()=>'',image:()=>new Node('img'),showModal:node=>modal=node,ask:async()=>null,confirmAction:async()=>false,copyText:async text=>{if(copyDeferred)await copyDeferred.promise;if(copyError)throw copyError;copied.push(text);}};
const context=vm.createContext({console,document:{querySelector:selector=>selector==='#modal-content'?{firstChild:modal}:{close(){closed++;}}}});
const source=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web/views.mjs'),'utf8'),{context});
await source.link(spec=>{const exports=spec==='./api.mjs'?api:spec==='./collection-header.mjs'?{collectionHeader(){}}:spec==='./catalog-pages.mjs'?{createTrackPageFeed:()=>null}:spec==='./resources.mjs'?{resourceView(){}}:spec==='./browse-pages.mjs'?{createBrowseCollection(){},createBrowseTrackPageFeed(){},browseTracks(){}}:{editDiscovery(){}};return new vm.SyntheticModule(Object.keys(exports),function(){for(const[k,v]of Object.entries(exports))this.setExport(k,v);},{context});});await source.evaluate();
const make=async(capabilities=[],track=owned)=>{
 rows=[track];modal=undefined;copyError=undefined;const target=new Node();
 const ctx={source:'mix',boot:{sources:[{info:{id:'mix',name:'聚合'},can:['search']},{info:{id:'details',name:'实际来源'},can:capabilities}]},state:{favorites:[]},player:{play(){played++;},enqueue(){}}};
 await source.namespace.createViews(ctx,target,1).render({method:'search',source:'mix',query:'owned'});
 const nodes=flat(target),more=nodes.find(n=>n['aria-label']==='更多 '+track.name),row=nodes.find(n=>n.className==='track');
 await more.fire('click');return {nodes,row,more,buttons:flat(modal).filter(n=>n.tag==='button')};
};
const button=(menu,label)=>{const found=menu.buttons.find(n=>n.textContent===label);assert.ok(found,label);return found;};
let menu=await make();
if(process.argv.includes('--probe')){
 console.log('MENU_COPY_COUNT='+menu.buttons.filter(n=>n.textContent.startsWith('复制')).length+' UNDECLARED_COMMENTS='+menu.buttons.some(n=>n.textContent==='查看评论'));
}else{
 assert.equal(menu.buttons.some(n=>n.textContent==='查看评论'||n.textContent.startsWith('查看歌手：')||n.textContent.startsWith('查看专辑：')||n.textContent==='查看播客'),false,'do not expose routes a source cannot execute');
 await button(menu,'复制歌名').fire('click');assert.equal(copied.at(-1),'清晨');
 await button(menu,'复制歌名和歌手').fire('click');assert.equal(copied.at(-1),'清晨 - 甲, 乙');
 await button(menu,'复制链接').fire('click');assert.equal(copied.at(-1),owned.url);
 assert.equal(closed,3);assert.equal(calls.filter(c=>c.method!=='search').length,0);
 menu=await make(['comments','artist','album','show']);
 for(const [label,method,id]of [['查看评论','comments','owned'],['查看歌手：甲','artist','artist-a'],['查看专辑：片刻','album','album-a'],['查看播客','show','podcast-a']]){
  await button(menu,label).fire('click');const route=routes.at(-1);assert.equal(route.method,method);assert.equal(route.id,id);assert.equal(route.source,'details');
 }
 menu=await make(['artist','album','show'],{...owned,artists:[],album:{},showId:'',url:''});
 assert.equal(menu.buttons.filter(n=>n.textContent.startsWith('复制')).length,1,'missing metadata must not create placeholders or private-media-link copying');
 assert.ok(!menu.buttons.some(n=>n.textContent==='查看播客'||n.textContent.startsWith('查看歌手：')||n.textContent.startsWith('查看专辑：')));
 menu=await make();const count=closed;copyError=Error('fixture denied clipboard');await assert.rejects(()=>button(menu,'复制歌名').fire('click'),/fixture denied/);assert.equal(closed,count,'failure must keep action context');copyError=undefined;
 let finish;copyDeferred={promise:new Promise(resolve=>finish=resolve)};const pendingCopy=button(menu,'复制歌名').fire('click');const beforeLate=closed;modal=new Node('div');finish();await pendingCopy;copyDeferred=undefined;assert.equal(closed,beforeLate,'late clipboard result must not close a replacement modal');
 const event=()=>({prevented:false,preventDefault(){this.prevented=true;},stopPropagation(){}});
 let e=event();await menu.row.fire('contextmenu',e);assert.equal(e.prevented,true);assert.ok(modal);
 e={...event(),key:'F10',shiftKey:true};await menu.row.fire('keydown',e);assert.equal(e.prevented,true);
 e={...event(),key:'ContextMenu'};await menu.row.fire('keydown',e);assert.equal(e.prevented,true);
 e={...event(),key:'Enter',shiftKey:false};await menu.row.fire('keydown',e);assert.equal(e.prevented,false);assert.equal(played,0,'context actions must not start media');
 console.log('PASS actual views: copy exact desktop credits/public link; capability+metadata-gated cross-source routes; podcast; right-click/Shift+F10/ContextMenu without playback; copy rejection keeps dialog');
}
