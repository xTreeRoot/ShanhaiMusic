/** 对照桌面固定PlayOrder验证随机不重抽、Previous、独立循环及整页会话恢复。 */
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
const api={requestApi:async(route,input)=>{requests.push({route,input});if(deferred){const result=deferred;deferred=undefined;return result;}return{url:'./media/owned-'+input.id};},sourceApi:async()=>({}),stateApi:async input=>{saved.push(input);if(saveGate){const gate=saveGate;saveGate=null;await gate;}if(input.operation==='session')state={...state,queue:input.queue,index:input.index,position:input.position,order:input.order,settings:{...state.settings,...input.settings}};return state;},events:new EventTarget(),el:()=>new Node(),button:(label,fn)=>{const n=new Node();n.textContent=label;n.addEventListener('click',fn);return n;},toast:text=>notices.push(text),artists:t=>t.artists?.map(a=>a.name).join(', ')||'',formatTime:s=>String(s),image:()=>new Node(),navigate(){}};
const context=vm.createContext({console,URL,Date,Math:Object.assign(Object.create(Math),{random:(()=>{let i=0;const values=[.25,.5,.25,.75,0,.5];return()=>values[i++%values.length];})()}),Number,Promise,Event,setTimeout,clearTimeout,CustomEvent:class extends Event{constructor(k,o){super(k);this.detail=o.detail;}},document:{querySelector:$,baseURI:'https://fixture.test/apps/shanhai/',activeElement:null},navigator:{mediaSession:{setActionHandler(){}}},MediaMetadata:class{}});
const modules=new Map();
async function load(name){if(modules.has(name))return modules.get(name);const mod=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});modules.set(name,mod);await mod.link(spec=>{if(spec==='./api.mjs'){if(!modules.has('api'))modules.set('api',new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context}));return modules.get('api');}return load(spec.slice(2));});return mod;}
const mod=await load('player.mjs');await mod.evaluate();const ctx={state,boot:{sources:[{info:{id:'owned',playback:'stream'},can:[]}]}};
const track=id=>({id,source:'owned',name:id,duration:24000});let player=mod.namespace.createPlayer(ctx);
const remove=(at)=>{const row=$('#queue-list').children[at];return flat(row).find(n=>n.textContent==='×'||String(n['aria-label']||'').startsWith('移除队列'))?.fire('click');};
try{
 const queue=['a','b','c','d'].map(track);
 if($('#shuffle').handlers.click?.length)await $('#shuffle').fire('click');
 else{$('#mode').value='shuffle';await $('#mode').fire('change');}
 await player.play(queue);
 const heard=[player.current().id];
 for(let i=0;i<3;i++){await $('#next').fire('click');heard.push(player.current().id);}
 const unique=new Set(heard).size;
 if(process.argv.includes('--probe'))console.log('SHUFFLE_UNIQUE_FIRST_CYCLE='+unique);
 else{
  assert.equal(unique,4,'shuffle must play every entry before repeating');
  const entries=()=>$('#queue-list').children.map(row=>flat(row).find(n=>String(n['aria-label']||'').startsWith('播放队列第'))?.textContent);
  const expected=entries();assert.deepEqual(heard,expected,'visible queue is the actual play order');
  await $('#previous').fire('click');assert.equal(player.current().id,heard[2]);await $('#next').fire('click');assert.equal(player.current().id,heard[3]);
  await $('#audio').fire('loadedmetadata');await $('#audio').fire('ended');await wait();assert.equal($('#audio').paused,true,'shuffle with RepeatOff stops after the final entry');
  await $('#repeat').fire('click');assert.equal($('#repeat')['aria-label'],'循环播放：列表循环');assert.equal($('#shuffle')['aria-pressed'],'true');
  await $('#audio').fire('ended');await wait();assert.equal(player.current().id,heard[0],'RepeatAll wraps in fixed shuffle order');
  await $('#repeat').fire('click');assert.equal($('#repeat')['aria-label'],'循环播放：单曲循环');
  await $('#audio').fire('loadedmetadata');$('#audio').currentTime=12;const count=requests.length;await $('#audio').fire('ended');await wait();
  assert.equal(player.current().id,heard[0]);assert.equal($('#audio').currentTime,0);assert.equal(requests.length,count,'RepeatOne reuses current media');
  await $('#next').fire('click');assert.equal(player.current().id,heard[1],'manual next ignores RepeatOne');
  await $('#audio').fire('loadedmetadata');await player.seekTo(7);await player.save();
  const savedOrder=JSON.stringify(state.order),savedIndex=state.index,savedSettings={...state.settings};
  player.dispose();dom.clear();ctx.state=state;player=mod.namespace.createPlayer(ctx);await player.restore();await $('#audio').fire('loadedmetadata');
  assert.equal(JSON.stringify(state.order),savedOrder);assert.equal(ctx.index,savedIndex);assert.equal($('#audio').currentTime,7);assert.equal($('#audio').paused,true);
  assert.equal($('#shuffle')['aria-pressed'],'true');assert.equal($('#repeat')['aria-label'],'循环播放：单曲循环');
  await $('#previous').fire('click');assert.equal(player.current().id,heard[0],'Previous survives reload without a new shuffle');
  await $('#next').fire('click');assert.equal(player.current().id,heard[1]);
  await $('#audio').fire('loadedmetadata');$('#audio').currentTime=9;const beforeToggle=requests.length;
  await $('#shuffle').fire('click');assert.deepEqual(entries(),['a','b','c','d']);assert.equal(player.current().id,heard[1]);assert.equal($('#audio').currentTime,9);assert.equal(requests.length,beforeToggle);
  assert.equal($('#repeat')['aria-label'],'循环播放：单曲循环','turning off shuffle does not alter repeat');
  await $('#repeat').fire('click');assert.equal($('#repeat')['aria-label'],'循环播放：关闭');
  // Appending pages extends the existing order instead of reshuffling history.
  await $('#shuffle').fire('click');await player.play([track('p'),track('q')],0,()=>async()=>({tracks:[track('r'),track('s')],more:false}));await wait();await wait();
  assert.deepEqual(entries(),['p','q','r','s']);await $('#next').fire('click');await $('#next').fire('click');assert.equal(player.current().id,'r');
  const rowsBefore=entries();await flat($('#queue-list').children[3]).find(n=>n.textContent==='↑').fire('click');
  assert.deepEqual(entries(),[rowsBefore[0],rowsBefore[1],rowsBefore[3],rowsBefore[2]]);assert.equal(player.current().id,'r','moving another entry keeps current identity');
  await remove(1);assert.equal(player.current().id,'r');assert.equal(new Set(state.order).size,3);assert.ok(state.order.every(i=>i>=0&&i<3));
  await player.enqueue(track('tail'));assert.equal(entries().at(-1),'tail');await $('#next').fire('click');assert.equal(player.current().id,'tail');
  // A mode edit while Next waits for a page cancels that old navigation intent.
  let releasePage;await player.play([track('waiting')],0,()=>()=>new Promise(resolve=>releasePage=resolve));await wait();
  const waitingNext=$('#next').fire('click');await wait();await $('#shuffle').fire('click');const requestsBeforePage=requests.length;
  releasePage({tracks:[track('later-a'),track('later-b')],more:false});await waitingNext;await wait();
  assert.equal(player.current().id,'waiting','late page must not apply a pre-toggle Next position');assert.equal(requests.length,requestsBeforePage);
  await $('#shuffle').fire('click');
  // Identical objects are separate entries in shuffled play order.
  const same=track('same');await player.play([same,same,track('other')],1);assert.equal(ctx.index,1);assert.equal(state.order[0],1);await $('#next').fire('click');await $('#previous').fire('click');assert.equal(ctx.index,1);
  // Radio is sequential, keeping the user's shuffle preference for the next list.
  await player.play(queue,0,undefined,{source:'owned',id:'station'});assert.deepEqual(entries(),['a','b','c','d']);await player.play(queue,2);assert.equal(ctx.radio,null);assert.equal(player.current().id,'c');assert.equal(state.order[0],2);
  player.dispose();dom.clear();ctx.state={settings:{mode:'loop'},queue,index:0,position:3};player=mod.namespace.createPlayer(ctx);
  assert.equal($('#repeat')['aria-label'],'循环播放：单曲循环');assert.equal($('#shuffle')['aria-pressed'],'false');await player.restore();await player.save();assert.equal(state.settings.repeat,'one');assert.equal(state.settings.shuffle,'false');
  player.dispose();dom.clear();ctx.state={settings:{mode:'shuffle'},queue,index:1,order:[1,1,2,3],position:0};player=mod.namespace.createPlayer(ctx);await player.save();
  assert.equal(new Set(state.order).size,4,'corrupt saved permutation is repaired without losing queue');assert.equal(state.order[0],1);assert.equal($('#shuffle')['aria-pressed'],'true');
  assert.deepEqual(notices.filter(n=>n!=='已加入播放队列'),[]);
  console.log('PASS actual createPlayer: fixed shuffle cycle/Previous, visible order, independent RepeatOff/All/One, manual skip, paused reload order/position, mode toggles without remount, pages/edits/duplicates/radio, legacy migration/corrupt-order fallback');
 }
}finally{player.dispose();}
