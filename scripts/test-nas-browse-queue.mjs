/** 真实createPlayer恢复插件目录令牌、循环拒绝和独立目录分页，不借助平台账号。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import {fileURLToPath} from 'node:url';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
class Node{
 constructor(){Object.assign(this,{children:[],handlers:{},value:'',src:'',currentTime:0,duration:24,paused:true});this.classList={add(){},remove(){},toggle(){}};}
 append(...nodes){this.children.push(...nodes);}replaceChildren(...nodes){this.children=nodes;}setAttribute(k,v){this[k]=v;}removeAttribute(k){if(k==='src')this.src='';else delete this[k];}
 addEventListener(k,fn,options){(this.handlers[k]||=[]).push({fn,once:options?.once});}removeEventListener(k,fn){this.handlers[k]=(this.handlers[k]||[]).filter(n=>n.fn!==fn);}async fire(k,event={}){for(const n of [...this.handlers[k]||[]]){if(n.once)this.removeEventListener(k,n.fn);await n.fn(event);}}
 pause(){if(!this.paused){this.paused=true;void this.fire('pause');}}load(){this.currentTime=0;}async play(){this.paused=false;await this.fire('playing');}
}
const wait=()=>new Promise(resolve=>setTimeout(resolve,0));
const dom=new Map(),$=key=>{if(!dom.has(key))dom.set(key,new Node());return dom.get(key);};
const flat=node=>[node,...node.children.flatMap(flat)];
let state={settings:{},queue:[],index:-1,position:0},deferred,saveGate,requests=[],saved=[],notices=[],sourceReply,rejectCursorSave=false;
const api={requestApi:async(route,input)=>{requests.push({route,input});if(deferred){const result=deferred;deferred=undefined;return result;}return{url:'./media/owned-'+input.id};},sourceApi:async(source,method,args)=>{requests.push({source,method,args});if(sourceReply&&method==='browse')return sourceReply(source,method,args);return {sections:[{tracks:[track("resumed")]}]};},stateApi:async input=>{saved.push(input);if(rejectCursorSave&&input.continuation){rejectCursorSave=false;const e=Error('source revision retired');e.details={code:'catalog_context_changed'};throw e;}if(saveGate){const gate=saveGate;saveGate=null;await gate;}if(input.operation==='session')state={...state,queue:input.queue,index:input.index,position:input.position,order:input.order,continuation:input.continuation,settings:{...state.settings,...input.settings}};state=structuredClone(state);return structuredClone(state);},events:new EventTarget(),el:()=>new Node(),button:(label,fn)=>{const n=new Node();n.textContent=label;n.addEventListener('click',fn);return n;},toast:text=>notices.push(text),artists:t=>t.artists?.map(a=>a.name).join(', ')||'',formatTime:s=>String(s),image:()=>new Node(),navigate(){}};
const context=vm.createContext({console,TextEncoder,URL,Date,Math,Number,Promise,Event,setTimeout,clearTimeout,CustomEvent:class extends Event{constructor(k,o){super(k);this.detail=o.detail;}},document:{querySelector:$,baseURI:'https://fixture.test/apps/shanhai/',activeElement:null},navigator:{mediaSession:{setActionHandler(){}}},MediaMetadata:class{}});
const modules=new Map();
async function load(name){if(modules.has(name))return modules.get(name);const mod=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});modules.set(name,mod);await mod.link(spec=>{if(spec==='./api.mjs'){if(!modules.has('api'))modules.set('api',new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context}));return modules.get('api');}return load(spec.slice(2));});return mod;}
const mod=await load('player.mjs');await mod.evaluate();const ctx={state,boot:{sources:[{info:{id:'owned',playback:'stream'},context:'a'.repeat(64),enabled:true,can:['browse']}]}};
const track=id=>({id,source:'owned',name:id,duration:24000});let player=mod.namespace.createPlayer(ctx);
const remove=(at)=>{const row=$('#queue-list').children[at];return flat(row).find(n=>n.textContent==='×'||String(n['aria-label']||'').startsWith('移除队列'))?.fire('click');};
try{
 player.dispose();dom.clear();ctx.state={settings:{},queue:['a','b','c'].map(track),index:0,position:7,continuation:{source:'owned',context:'a'.repeat(64),method:'browse',page:'cursor-two',visited:['root']}};
 player=mod.namespace.createPlayer(ctx);await player.restore();await $('#audio').fire('loadedmetadata');await $('#next').fire('click');await wait();await wait();
 if(process.argv.includes('--probe'))console.log('RESTORED_BROWSE_QUEUE_LENGTH='+ctx.queue.length);
 else{
  assert.equal(ctx.queue.length,4);assert.equal(state.continuation,null);assert.equal(requests.find(r=>r.method==='browse').args.page,'cursor-two');
  const browse=await load('browse-pages.mjs');await browse.evaluate();const {createBrowseCollection,createBrowseTrackPageFeed}=browse.namespace;
  const collection=createBrowseCollection({source:'owned',context:'a'.repeat(64),page:'root',initial:{sections:[{tracks:['a','b','c'].map(track),morePage:'next-token'}]},load:api.sourceApi});
  const factory=()=>createBrowseTrackPageFeed({source:'owned',context:'a'.repeat(64),collection,load:api.sourceApi});
  sourceReply=async(_,__,args)=>args.page==='next-token'?{sections:[{tracks:[track('c'),track('d')],morePage:'last-token'}]}:{sections:[{tracks:[track('d'),track('e')],morePage:'root'}]};
  await player.play(['a','b','c'].map(track),0,factory);await $('#audio').fire('loadedmetadata');await player.seekTo(8);await player.save();assert.equal(state.continuation.page,'next-token');
  player.dispose();dom.clear();ctx.state=state;player=mod.namespace.createPlayer(ctx);await player.restore();await $('#audio').fire('loadedmetadata');assert.equal($('#audio').paused,true);assert.equal($('#audio').currentTime,8);
  await $('#next').fire('click');await wait();await wait();assert.equal(ctx.queue.length,4);assert.equal(state.continuation.page,'last-token');assert.equal(JSON.stringify(state.continuation.visited),'["root","next-token"]');
  await player.save();player.dispose();dom.clear();ctx.state=state;player=mod.namespace.createPlayer(ctx);await player.restore();await $('#audio').fire('loadedmetadata');await $('#next').fire('click');await wait();await wait();
  assert.equal(ctx.queue.length,5);assert.equal(state.continuation,null,'cycle back to root terminates instead of repeating requests');assert.equal(new Set(ctx.queue.map(t=>t.id)).size,5);assert.equal(player.current().id,'c','append never remounts a different current selection');
  const before=requests.filter(r=>r.method==='browse').length;player.dispose();dom.clear();ctx.state={settings:{},queue:['a','b','c'].map(track),index:0,position:0,continuation:{source:'owned',context:'a'.repeat(64),method:'browse',page:'last-token',visited:['root','next-token']}};ctx.boot.sources[0].context='b'.repeat(64);player=mod.namespace.createPlayer(ctx);await player.restore();await $('#next').fire('click');await wait();assert.equal(requests.filter(r=>r.method==='browse').length,before);
  console.log('PASS actual player Browse restore: page tokens/visited sets persist across two reloads, paused8s, new tracks deduped, cycle terminates, active selection stable, changed source context never resumes old token');
 }
}finally{player.dispose();}
