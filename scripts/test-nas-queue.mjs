/** 回归真实播放器的队列续页、删除取流竞态和重复条目索引，不用静态标签替代行为。 */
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
let state={settings:{},queue:[],index:-1,position:0},deferred,saveGate,requests=[],saved=[],notices=[];
const api={requestApi:async(route,input)=>{requests.push({route,input});if(deferred){const result=deferred;deferred=undefined;return result;}return{url:'./media/owned-'+input.id};},sourceApi:async()=>({}),stateApi:async input=>{saved.push(input);if(saveGate){const gate=saveGate;saveGate=null;await gate;}if(input.operation==='session')state={...state,queue:input.queue,index:input.index,position:input.position};return state;},events:new EventTarget(),el:()=>new Node(),button:(label,fn)=>{const n=new Node();n.textContent=label;n.addEventListener('click',fn);return n;},toast:text=>notices.push(text),artists:t=>t.artists?.map(a=>a.name).join(', ')||'',formatTime:s=>String(s),image:()=>new Node(),navigate(){}};
const context=vm.createContext({console,URL,Date,Math,Number,Promise,Event,setTimeout,clearTimeout,CustomEvent:class extends Event{constructor(k,o){super(k);this.detail=o.detail;}},document:{querySelector:$,baseURI:'https://fixture.test/apps/shanhai/',activeElement:null},navigator:{mediaSession:{setActionHandler(){}}},MediaMetadata:class{}});
const modules=new Map();
async function load(name){if(modules.has(name))return modules.get(name);const mod=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});modules.set(name,mod);await mod.link(spec=>{if(spec==='./api.mjs'){if(!modules.has('api'))modules.set('api',new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context}));return modules.get('api');}return load(spec.slice(2));});return mod;}
const mod=await load('player.mjs');await mod.evaluate();const ctx={state,boot:{sources:[{info:{id:'owned',playback:'stream'},can:[]}]}};
const track=id=>({id,source:'owned',name:id,duration:24000});let player=mod.namespace.createPlayer(ctx);
const remove=(at)=>{const row=$('#queue-list').children[at];return flat(row).find(n=>n.textContent==='×'||String(n['aria-label']||'').startsWith('移除队列'))?.fire('click');};
try{
 let release;deferred=new Promise(resolve=>release=resolve);const pending=player.play([track('late')]);await wait();await remove(0);release({url:'./media/late'});await pending;await wait();const reappeared=Boolean($('#audio').src);
 if(process.argv.includes('--probe')){console.log('REMOVED_PENDING_MEDIA_REAPPEARS='+reappeared);}
 else{
  assert.equal(reappeared,false,'removed pending source response must not remount media');assert.equal(ctx.index,-1);assert.equal($('#track-name').textContent,'尚未播放');
  const duplicate=track('same');await player.play([duplicate,duplicate,track('other')],1);await $('#audio').fire('loadedmetadata');$('#audio').currentTime=8;const before=requests.length;
  const up=flat($('#queue-list').children[2]).find(n=>n.textContent==='↑');await up.fire('click');assert.equal(ctx.index,2,'entry identity is its index, not first identical object');assert.equal($('#audio').currentTime,8);assert.equal(requests.length,before);
  let pages=0;await player.play([track('a')],0,()=>async()=>{pages++;return{tracks:[track('b'),track('c')],more:false};});await wait();await wait();assert.equal(pages,1,'near-end queue should prefetch');assert.equal(ctx.queue.length,3);assert.equal(player.current().id,'a');
  await $('#next').fire('click');assert.equal(player.current().id,'b');await $('#previous').fire('click');assert.equal(player.current().id,'a');
  let finishShared;let sharedReads=0;await player.play([track('edge')],0,()=>()=>{sharedReads++;return new Promise(resolve=>finishShared=resolve);});await wait();const firstNext=$('#next').fire('click'),secondNext=$('#next').fire('click');await wait();const beforeJoined=requests.length;finishShared({tracks:[track('after-edge')],more:false});await firstNext;await secondNext;assert.equal(sharedReads,1);assert.equal(requests.length,beforeJoined+1,'two next clicks waiting on one page must not start duplicate playback');assert.equal(player.current().id,'after-edge');
  let finishOld;await player.play([track('old')],0,()=>()=>new Promise(resolve=>finishOld=resolve));await wait();await player.play([track('new')]);finishOld({tracks:[track('stale')],more:false});await wait();assert.equal(ctx.queue.length,1);assert.equal(player.current().id,'new');
  let attempts=0;await player.play([track('retry')],0,()=>async()=>{attempts++;if(attempts===1)throw Error('owned page failure');return{tracks:[track('recovered')],more:false};});await wait();assert.equal(ctx.queue.length,1);const retry=flat($('#queue-page')).find(n=>n.textContent==='重试');assert.ok(retry);await retry.fire('click');assert.equal(attempts,2);assert.equal(ctx.queue.length,2);assert.equal(player.current().id,'retry');
  await player.play([track('last')]);await $('#audio').fire('loadedmetadata');await $('#audio').fire('ended');await wait();assert.equal($('#audio').paused,true,'automatic sequence end does not loop');await $('#next').fire('click');assert.equal(player.current().id,'last','manual next wraps like desktop');
  let releaseSave;saveGate=new Promise(resolve=>releaseSave=resolve);const beforeSaved=saved.length;const blocked=player.play([track('blocked-save')]);await wait();const removal=remove(0);await wait();assert.equal(saved.length,beforeSaved+1,'session requests must remain serialized');releaseSave();await blocked;await removal;assert.equal(state.queue.length,0);assert.equal(state.index,-1);assert.equal(state.position,0);
  let boundedCalls=0;await player.play([track('cap')],0,()=>async()=>{boundedCalls++;return{tracks:Array.from({length:2100},(_,i)=>track('cap-'+i)),more:true};});await wait();await wait();assert.equal(ctx.queue.length,2000);assert.equal(boundedCalls,1);
  console.log('PASS actual createPlayer: removed pending media rejected; duplicate-entry move index/time preserved; lazy queue pages/prefetch/retry/stale feed rejection; manual next vs automatic end');
 }
}finally{player.dispose();}
