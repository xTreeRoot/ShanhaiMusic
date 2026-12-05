/** 真实电台续流恢复、来源代际、共享在途请求和退出截断；仅自有来源。 */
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
const api={requestApi:async(route,input)=>{requests.push({route,input});if(deferred){const result=deferred;deferred=undefined;return result;}return{url:'./media/owned-'+input.id};},sourceApi:async(source,method,args)=>{requests.push({source,method,args});if(sourceReply&&method==='stationNext')return sourceReply(source,method,args);return [track("resumed")];},stateApi:async input=>{saved.push(input);if(rejectCursorSave&&input.continuation){rejectCursorSave=false;const e=Error('source revision retired');e.details={code:'catalog_context_changed'};throw e;}if(saveGate){const gate=saveGate;saveGate=null;await gate;}if(input.operation==='session')state={...state,queue:input.queue,index:input.index,position:input.position,order:input.order,continuation:input.continuation,settings:{...state.settings,...input.settings}};state=structuredClone(state);return structuredClone(state);},events:new EventTarget(),el:()=>new Node(),button:(label,fn)=>{const n=new Node();n.textContent=label;n.addEventListener('click',fn);return n;},toast:text=>notices.push(text),artists:t=>t.artists?.map(a=>a.name).join(', ')||'',formatTime:s=>String(s),image:()=>new Node(),navigate(){}};
const context=vm.createContext({console,TextEncoder,URL,Date,Math,Number,Promise,Event,setTimeout,clearTimeout,CustomEvent:class extends Event{constructor(k,o){super(k);this.detail=o.detail;}},document:{querySelector:$,baseURI:'https://fixture.test/apps/shanhai/',activeElement:null},navigator:{mediaSession:{setActionHandler(){}}},MediaMetadata:class{}});
const modules=new Map();
async function load(name){if(modules.has(name))return modules.get(name);const mod=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});modules.set(name,mod);await mod.link(spec=>{if(spec==='./api.mjs'){if(!modules.has('api'))modules.set('api',new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context}));return modules.get('api');}return load(spec.slice(2));});return mod;}
const mod=await load('player.mjs');await mod.evaluate();const ctx={state,boot:{sources:[{info:{id:'owned',playback:'stream'},context:'a'.repeat(64),enabled:true,can:['stationNext']}]}};
const track=id=>({id,source:'owned',name:id,duration:24000});let player=mod.namespace.createPlayer(ctx);
const remove=(at)=>{const row=$('#queue-list').children[at];return flat(row).find(n=>n.textContent==='×'||String(n['aria-label']||'').startsWith('移除队列'))?.fire('click');};
try{
 player.dispose();dom.clear();ctx.state={settings:{shuffle:'true'},queue:['a','b','c'].map(track),order:[0,1,2],index:1,position:7,continuation:{source:'owned',context:'a'.repeat(64),method:'stationNext',id:'station',label:'Owned radio',offset:0}};
 player=mod.namespace.createPlayer(ctx);await player.restore();await $('#audio').fire('loadedmetadata');await wait();await wait();
 if(process.argv.includes('--probe'))console.log('RESTORED_RADIO_QUEUE_LENGTH='+ctx.queue.length);
 else{
  assert.equal(ctx.queue.length,4);assert.equal($('#audio').currentTime,7);assert.equal($('#audio').paused,true);assert.equal(ctx.radio.id,'station');assert.equal(state.continuation.method,'stationNext');assert.equal(JSON.stringify(state.order),'[0,1,2,3]');assert.equal($('#shuffle')['aria-pressed'],'true');
  const radio=await load('radio.mjs');await radio.evaluate();const {createRadioFeed}=radio.namespace;
  const descriptor={source:'owned',context:'a'.repeat(64),method:'stationNext',id:'station',label:'Owned radio'};
  for(const bad of [{...descriptor,id:''},{...descriptor,id:'x'.repeat(4097)},{...descriptor,context:'bad'},{...descriptor,label:'文'.repeat(81)},{...descriptor,query:'secret'},{...descriptor,page:'not-radio'},{...descriptor,offset:2},{...descriptor,visited:['root']}])assert.equal(createRadioFeed(bad,[],api.sourceApi),null);
  let batches=0;sourceReply=async()=>{batches++;if(batches===1)return[{...track('unavailable'),unavailable:true}];if(batches===2)return[];return[track('a'),track('fresh'),track('fresh')];};
  const feed=createRadioFeed(descriptor,[track('a')],api.sourceApi);const batch=await feed();assert.equal(batches,3);assert.equal(batch.tracks.length,1);assert.equal(batch.tracks[0].id,'fresh');
  const savedBefore=state;player.dispose();dom.clear();ctx.state={settings:{shuffle:'true'},queue:[],index:-1,position:0};player=mod.namespace.createPlayer(ctx);
  let release,reads=0;sourceReply=()=>{reads++;return new Promise(resolve=>release=resolve);};
  const first=player.startRadio('owned',{id:'same',name:'Same'}),same=player.startRadio('owned',{id:'same',name:'Same'});assert.equal(first,same);assert.equal(reads,1);
  release(['a','b','c'].map(track));await first;await same;assert.equal(ctx.queue.length,3);assert.equal(ctx.radio.id,'same');assert.equal(state.continuation.id,'same');await $('#audio').fire('loadedmetadata');await player.seekTo(5);await player.save();$('#audio').pause();const resolved=requests.filter(r=>r.route==='play').length;await player.startRadio('owned',{id:'same',name:'Same'});assert.equal(requests.filter(r=>r.route==='play').length,resolved,'reselecting same station resumes loaded media');assert.equal($('#audio').paused,false);
  await $('#shuffle').fire('click');await $('#shuffle').fire('click');assert.equal(JSON.stringify(state.order),'[0,1,2]','radio remains sequential despite shuffle preference toggle');
  sourceReply=async()=>[track('d'),track('b')];await $('#next').fire('click');await wait();await wait();assert.equal(ctx.queue.length,4);assert.equal(player.current().id,'b');
  await $('#audio').fire('loadedmetadata');await player.seekTo(6);await player.save();const beforeExit=requests.filter(r=>r.route==='play').length;await player.endRadio();assert.equal(ctx.radio,null);assert.equal(ctx.queue.length,2);assert.equal(state.continuation,null);assert.equal(player.current().id,'b');assert.equal($('#audio').currentTime,6);assert.equal(requests.filter(r=>r.route==='play').length,beforeExit);
  // Pausing while a manual Next waits on the station must cancel its autoplay intent.
  const waitingRadio={...descriptor,id:'waiting'};sourceReply=()=>new Promise(resolve=>release=resolve);await player.play([track('edge')],0,undefined,waitingRadio);await wait();const beforeWaitReads=requests.filter(r=>r.method==='stationNext').length;
  const skip1=$('#next').fire('click'),skip2=$('#next').fire('click');await wait();assert.equal(requests.filter(r=>r.method==='stationNext').length,beforeWaitReads);assert.equal($('#audio').paused,true);await $('#play-pause').fire('click');const beforeWaitMedia=requests.filter(r=>r.route==='play').length;release([track('later')]);await skip1;await skip2;await wait();assert.equal(player.current().id,'edge');assert.equal($('#audio').paused,true);assert.equal(requests.filter(r=>r.route==='play').length,beforeWaitMedia);assert.equal(ctx.queue.length,2);
  // Exit cancels in-flight replies and removes only tracks after the active entry.
  sourceReply=()=>new Promise(resolve=>release=resolve);await player.play([track('exit-edge')],0,undefined,waitingRadio);await wait();await player.endRadio();release([track('late-exit')]);await wait();assert.equal(ctx.queue.length,1);assert.equal(ctx.radio,null);
  // Starting a station cannot replace a newer normal list or another chosen station.
  let finishOld;sourceReply=()=>new Promise(resolve=>finishOld=resolve);const oldStart=player.startRadio('owned',{id:'old'});await player.play([track('normal')]);finishOld([track('obsolete')]);await oldStart;assert.equal(player.current().id,'normal');assert.equal(ctx.radio,null);
  let failOld;sourceReply=()=>new Promise((_,reject)=>failOld=reject);const staleFailure=player.startRadio('owned',{id:'old-fail'});await player.play([track('newer')]);failOld(Error('old-start-failed'));await staleFailure;assert.equal(player.current().id,'newer');
  let fails=0;sourceReply=async()=>{fails++;if(fails===1)throw Error('station offline');return[track('recovered')];};await player.play([track('retry')],0,undefined,descriptor);await wait();assert.ok(flat($('#queue-page')).some(n=>n.textContent==='重试'));await flat($('#queue-page')).find(n=>n.textContent==='重试').fire('click');assert.equal(ctx.queue.length,2);assert.equal(ctx.radio.id,'station');
  let empties=0;sourceReply=async()=>{empties++;return[];};await player.play([track('empty')],0,undefined,descriptor);await wait();await wait();assert.equal(empties,3);assert.ok(flat($('#queue-page')).some(n=>n.textContent==='重试'));assert.equal(state.continuation.id,'station','empty station remains attached for explicit retry');
  let finishStale;sourceReply=()=>new Promise(resolve=>finishStale=resolve);await player.play([track('account-old')],0,undefined,descriptor);await wait();ctx.boot.sources[0].context='b'.repeat(64);player.refreshSources();finishStale([track('account-late')]);await wait();assert.equal(ctx.queue.length,1);assert.equal(ctx.radio,null);ctx.boot.sources[0].context=descriptor.context;
  sourceReply=async()=>{const e=Error('catalog retired');e.details={code:'catalog_context_changed'};throw e;};await player.play([track('retired')],0,undefined,descriptor);await wait();await wait();assert.equal(ctx.radio,null);assert.equal(state.continuation,null);
  ctx.state={...savedBefore,continuation:descriptor};player.dispose();dom.clear();ctx.boot.sources[0].enabled=false;player=mod.namespace.createPlayer(ctx);await player.restore();await wait();assert.equal(ctx.radio,null);assert.equal(state.continuation,null);
  console.log('PASS actual radio player: persisted paused7s/sequential order with shuffle preference,3-batch playable/dedup bound, shared start/Next, same-station resume, prefetch/retry/empty, pause/exit/new-selection/account cancellation, stop trims future without media reload');
 }
}finally{player.dispose();}
