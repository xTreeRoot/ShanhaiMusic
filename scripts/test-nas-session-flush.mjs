/** 真实播放器隐藏/卸载时保存进度、请求顺序与keepalive边界；不使用真实账号。 */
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
let state={settings:{},queue:[],index:-1,position:0},deferred,saveGate,requests=[],saved=[],notices=[],sourceReply,rejectCursorSave=false,resourceReject=false;
const api={requestApi:async(route,input)=>{requests.push({route,input});if(deferred){const result=deferred;deferred=undefined;return result;}return{url:'./media/owned-'+input.id};},sourceApi:async(source,method,args)=>{requests.push({source,method,args});if(method==='resourceLibrary'&&resourceReject){resourceReject=false;throw Error('owned history write failed');}if(sourceReply&&method==='search')return sourceReply(source,method,args);return {tracks:[track("resumed")],more:false};},stateApi:async input=>{saved.push(input);if(rejectCursorSave&&input.continuation){rejectCursorSave=false;const e=Error('source revision retired');e.details={code:'catalog_context_changed'};throw e;}if(saveGate){const gate=saveGate;saveGate=null;await gate;}if(input.operation==='session')state={...state,queue:input.queue,index:input.index,position:input.position,order:input.order,continuation:input.continuation,settings:{...state.settings,...input.settings}};state=structuredClone(state);return structuredClone(state);},events:new EventTarget(),el:()=>new Node(),button:(label,fn)=>{const n=new Node();n.textContent=label;n.addEventListener('click',fn);return n;},toast:text=>notices.push(text),artists:t=>t.artists?.map(a=>a.name).join(', ')||'',formatTime:s=>String(s),image:()=>new Node(),navigate(){}};
const documentEvents=new EventTarget(),windowEvents=new EventTarget();
const context=vm.createContext({console,TextEncoder,URL,Date,Math,Number,Promise,Event,setTimeout,clearTimeout,CustomEvent:class extends Event{constructor(k,o){super(k);this.detail=o.detail;}},document:{addEventListener:documentEvents.addEventListener.bind(documentEvents),removeEventListener:documentEvents.removeEventListener.bind(documentEvents),visibilityState:'visible',querySelector:$,baseURI:'https://fixture.test/apps/shanhai/',activeElement:null},addEventListener:windowEvents.addEventListener.bind(windowEvents),removeEventListener:windowEvents.removeEventListener.bind(windowEvents),navigator:{mediaSession:{setActionHandler(){}}},MediaMetadata:class{}});
const modules=new Map();
async function load(name){if(modules.has(name))return modules.get(name);const mod=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});modules.set(name,mod);await mod.link(spec=>{if(spec==='./api.mjs'){if(!modules.has('api'))modules.set('api',new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context}));return modules.get('api');}return load(spec.slice(2));});return mod;}
const mod=await load('player.mjs');await mod.evaluate();const ctx={state,boot:{sources:[{info:{id:'owned',playback:'stream'},context:'a'.repeat(64),enabled:true,can:['search']}]}};
const track=id=>({id,source:'owned',name:id,duration:24000});let player=mod.namespace.createPlayer(ctx);
const remove=(at)=>{const row=$('#queue-list').children[at];return flat(row).find(n=>n.textContent==='×'||String(n['aria-label']||'').startsWith('移除队列'))?.fire('click');};
try{
 if(process.argv.includes('--resource-history')){ctx.boot.sources[0].can.push('resourceLibrary');const item={...track('file-one'),resourceParentId:'parent',resourceFileIndex:1};await player.play([item],0,undefined,null,7.25);await $('#audio').fire('loadedmetadata');assert.equal($('#audio').currentTime,7.25);$('#audio').currentTime=11.5;await player.save();await wait();await wait();let records=requests.filter(r=>r.method==='resourceLibrary');assert.ok(records.some(r=>r.args.resource.position===11500));$('#audio').currentTime=12.5;resourceReject=true;await player.save();await wait();await wait();const failedCount=requests.filter(r=>r.method==='resourceLibrary').length;await player.save();await wait();await wait();assert.equal(requests.filter(r=>r.method==='resourceLibrary').length,failedCount+1,'identical failed snapshot can be retried');await player.play([track('ordinary')]);await wait();records=requests.filter(r=>r.method==='resourceLibrary');assert.ok(records.every(r=>r.args.resource.track.id==='file-one'));assert.equal(records.at(-1).args.resource.position,12500);console.log('PASS actual createPlayer resource initial7.25s, record11.5s in milliseconds, retry identical failed12.5s snapshot; outgoing resource captured before ordinary queue replacement');}
 else{await player.play([track('steady')]);await $('#audio').fire('loadedmetadata');await player.seekTo(7);await player.save();$('#audio').currentTime=13;
 context.document.visibilityState='hidden';documentEvents.dispatchEvent(new Event('visibilitychange'));windowEvents.dispatchEvent(new Event('pagehide'));await wait();await wait();
 if(process.argv.includes('--probe'))console.log('HIDDEN_SAVED_POSITION='+state.position);
 else{assert.equal(state.position,13);console.log('PASS hidden player checkpoint');}
 }
}finally{player.dispose();}
