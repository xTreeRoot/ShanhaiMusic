/** 真实createPlayer整页会话续页、游标恢复与来源代际失效；不借助平台账号。 */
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
const api={requestApi:async(route,input)=>{requests.push({route,input});if(deferred){const result=deferred;deferred=undefined;return result;}return{url:'./media/owned-'+input.id};},sourceApi:async(source,method,args)=>{requests.push({source,method,args});if(sourceReply&&method==='search')return sourceReply(source,method,args);return {tracks:[track("resumed")],more:false};},stateApi:async input=>{saved.push(input);if(rejectCursorSave&&input.continuation){rejectCursorSave=false;const e=Error('source revision retired');e.details={code:'catalog_context_changed'};throw e;}if(saveGate){const gate=saveGate;saveGate=null;await gate;}if(input.operation==='session')state={...state,queue:input.queue,index:input.index,position:input.position,order:input.order,continuation:input.continuation,settings:{...state.settings,...input.settings}};state=structuredClone(state);return structuredClone(state);},events:new EventTarget(),el:()=>new Node(),button:(label,fn)=>{const n=new Node();n.textContent=label;n.addEventListener('click',fn);return n;},toast:text=>notices.push(text),artists:t=>t.artists?.map(a=>a.name).join(', ')||'',formatTime:s=>String(s),image:()=>new Node(),navigate(){}};
const context=vm.createContext({console,URL,Date,Math,Number,Promise,Event,setTimeout,clearTimeout,CustomEvent:class extends Event{constructor(k,o){super(k);this.detail=o.detail;}},document:{querySelector:$,baseURI:'https://fixture.test/apps/shanhai/',activeElement:null},navigator:{mediaSession:{setActionHandler(){}}},MediaMetadata:class{}});
const modules=new Map();
async function load(name){if(modules.has(name))return modules.get(name);const mod=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});modules.set(name,mod);await mod.link(spec=>{if(spec==='./api.mjs'){if(!modules.has('api'))modules.set('api',new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context}));return modules.get('api');}return load(spec.slice(2));});return mod;}
const mod=await load('player.mjs');await mod.evaluate();const ctx={state,boot:{sources:[{info:{id:'owned',playback:'stream'},context:'a'.repeat(64),enabled:true,can:['search']}]}};
const track=id=>({id,source:'owned',name:id,duration:24000});let player=mod.namespace.createPlayer(ctx);
const remove=(at)=>{const row=$('#queue-list').children[at];return flat(row).find(n=>n.textContent==='×'||String(n['aria-label']||'').startsWith('移除队列'))?.fire('click');};
try{
 player.dispose();dom.clear();ctx.state={settings:{},queue:['a','b','c'].map(track),index:0,position:7,continuation:{source:'owned',context:'a'.repeat(64),method:'search',query:'original',kind:'tracks',offset:990}};
 player=mod.namespace.createPlayer(ctx);await player.restore();await $('#audio').fire('loadedmetadata');await $('#next').fire('click');await wait();await wait();
 if(process.argv.includes('--probe'))console.log('RESTORED_QUEUE_LENGTH='+ctx.queue.length);
 else{
  assert.equal(ctx.queue.length,4);assert.equal(requests.find(r=>r.method==='search').args.offset,990);assert.equal(state.continuation,null);
  const catalog=await load('catalog-pages.mjs');await catalog.evaluate();const {createTrackPageFeed,restoreTrackPageFeed}=catalog.namespace;
  const descriptor={source:'owned',context:'a'.repeat(64),method:'search',query:'fixed',kind:'tracks',offset:707};
  const invalid=[{...descriptor,method:'setSetting'},{...descriptor,context:'not-a-revision'},{...descriptor,offset:-1},{...descriptor,offset:10000001},{...descriptor,offset:1.5},{...descriptor,query:null},{...descriptor,id:7},{...descriptor,kind:7}];
  for(const bad of invalid)assert.equal(restoreTrackPageFeed(bad,[],api.sourceApi),null);
  const params={query:'fixed',kind:'tracks',cookie:'must-not-persist',url:'must-not-persist'};
  const factory=()=>createTrackPageFeed({source:'owned',context:descriptor.context,method:'search',params,initial:{tracks:['a','b','c'].map(track),more:true,nextOffset:707},load:api.sourceApi});
  let tries=0;sourceReply=async(_,__,args)=>{
   if(args.offset===707)return {tracks:[track('a'),track('c'),track('d')],more:true,nextOffset:1400};
   tries++;if(tries===1)throw Error('owned transient page failure');return{tracks:[track('d'),track('e')],more:false};
  };
  await player.play(['a','b','c'].map(track),0,factory);await $('#audio').fire('loadedmetadata');await player.seekTo(6.25);await player.save();const beforeLoad=requests.filter(r=>r.method==='search').length;
  assert.equal(state.continuation.offset,707);assert.ok(!JSON.stringify(state.continuation).includes('cookie'));assert.ok(!JSON.stringify(state.continuation).includes('url'));
  params.query='edited-after-play';player.dispose();dom.clear();ctx.state=state;player=mod.namespace.createPlayer(ctx);await player.restore();await $('#audio').fire('loadedmetadata');
  assert.equal($('#audio').paused,true);assert.equal($('#audio').currentTime,6.25);assert.equal(requests.filter(r=>r.method==='search').length,beforeLoad,'restore keeps future cursor lazy when enough loaded entries remain');
  await $('#next').fire('click');await wait();await wait();assert.equal(ctx.queue.length,4);assert.equal(ctx.queue.at(-1).id,'d');assert.equal(state.continuation.offset,1400);assert.equal(requests.filter(r=>r.method==='search').at(-1).args.query,'fixed');
  player.dispose();dom.clear();ctx.state=state;player=mod.namespace.createPlayer(ctx);await player.restore();await $('#audio').fire('loadedmetadata');await $('#next').fire('click');await wait();await wait();
  if(process.env.NAS_RESUME_DEBUG)console.error(JSON.stringify({continuation:state.continuation,queue:ctx.queue.map(t=>t.id),index:ctx.index,requests:requests.filter(r=>r.method==='search'),saved:saved.slice(-7).map(s=>({index:s.index,continuation:s.continuation,queue:s.queue.map(t=>t.id)})),notices}));
  assert.equal(state.continuation.offset,1400,'failed cursor is retained for an explicit retry');const retry=flat($('#queue-page')).find(n=>n.textContent==='重试');assert.ok(retry);await retry.fire('click');assert.equal(ctx.queue.length,5);assert.equal(state.continuation,null);assert.equal(new Set(ctx.queue.map(t=>t.id)).size,5);
  let release;params.query='fixed';sourceReply=()=>new Promise(resolve=>release=resolve);await player.play(['a','b','c'].map(track),0,factory);await $('#next').fire('click');await wait();const beforeStale=ctx.queue.length;
  ctx.boot.sources[0].context='b'.repeat(64);player.refreshSources();release({tracks:[track('stale-account')],more:false});await wait();await wait();
  assert.equal(ctx.queue.length,beforeStale,'refresh after account/plugin change must discard actual pending old page');assert.equal($('#queue-page').children.length,0);ctx.boot.sources[0].context=descriptor.context;
  sourceReply=async()=>{const e=Error('catalog retired');e.details={code:'catalog_context_changed'};throw e;};await player.play(['a','b','c'].map(track),0,factory);await $('#next').fire('click');await wait();await wait();
  assert.equal(ctx.queue.length,3);assert.equal(state.continuation,null);assert.equal($('#queue-page').children.length,0,'a retired source must not leave a disabled loading/retry control');
  rejectCursorSave=true;await player.play(['a','b','c'].map(track),0,factory);await wait();assert.equal(state.continuation,null,'session conflict clears only the obsolete cursor, retaining loaded queue');assert.equal(ctx.queue.length,3);
  const beforeRetired=requests.filter(r=>r.method==='search').length;player.dispose();dom.clear();ctx.state={settings:{},queue:['a','b','c'].map(track),index:0,position:2,continuation:descriptor};ctx.boot.sources[0].enabled=false;player=mod.namespace.createPlayer(ctx);await player.restore();await $('#next').fire('click');await wait();assert.equal(requests.filter(r=>r.method==='search').length,beforeRetired);assert.equal(ctx.queue.length,3);
  console.log('PASS actual createPlayer/catalog: persisted707->1400 across two reloads, exact paused position, query snapshot, de-duplication, explicit failed-cursor retry, source revision/pending response rejection,409 cursor cleanup, disabled-source refusal, strict metadata whitelist');
 }
}finally{player.dispose();}
