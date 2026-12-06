/** 执行真实播放器：来源喜欢/单集权限、当前菜单、静音恢复和音量迟到快照保护。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import vm from 'node:vm';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
class Node {
 constructor(){Object.assign(this,{children:[],handlers:{},value:'',src:'',currentTime:0,duration:24,paused:true,hidden:false,disabled:false});this.classes=new Set();this.classList={add:k=>this.classes.add(k),remove:k=>this.classes.delete(k),toggle:(k,on)=>on===undefined?this.classes.has(k)?this.classes.delete(k):this.classes.add(k):on?this.classes.add(k):this.classes.delete(k)};}
 append(...nodes){this.children.push(...nodes);}replaceChildren(...nodes){this.children=nodes;}setAttribute(k,v){this[k]=v;}removeAttribute(k){if(k==='src')this.src='';else delete this[k];}
 addEventListener(k,fn,options){(this.handlers[k]||=[]).push({fn,once:options?.once});}removeEventListener(k,fn){this.handlers[k]=(this.handlers[k]||[]).filter(n=>n.fn!==fn);}async fire(k,event={}){for(const n of [...this.handlers[k]||[]]){if(n.once)this.removeEventListener(k,n.fn);await n.fn({preventDefault(){},...event});}}
 pause(){if(!this.paused){this.paused=true;void this.fire('pause');}}load(){this.currentTime=0;}async play(){this.paused=false;await this.fire('playing');}
}
const wait=async()=>{for(let i=0;i<12;i++)await new Promise(r=>setImmediate(r));};
const dom=new Map(),$=key=>{if(!dom.has(key))dom.set(key,new Node());return dom.get(key);};
let state={settings:{volume:'70'},queue:[],index:-1,position:0},liked={},readOverride,writeError,settingsGate,likeGate,reads=0;
const calls=[],notices=[],routes=[],menus=[],api={
 requestApi:async()=>({url:'./media/owned-wav'}),
 sourceApi:async(source,method,args={})=>{calls.push({source,method,args});if(method==='remoteState')return {playing:true,trackId:'not-in-queue',position:5000,duration:24000,volume:70};if(method==='isLiked'){reads++;if(readOverride)return readOverride(args);return Object.fromEntries(args.ids.map(id=>[id,Boolean(liked[id])]))}if(method==='like'||method==='likeEpisode'){if(writeError)throw writeError;if(likeGate)await likeGate;liked[args.id]=args.on;return {ok:true}}return {};},
 stateApi:async input=>{if(input.operation==='session')state={...state,queue:input.queue,index:input.index,position:input.position};else state={...state,settings:{...state.settings,...input.settings}};const response=JSON.parse(JSON.stringify(state));if(input.operation==='settings'&&settingsGate)await settingsGate;return response;},
 events:new EventTarget(),el:()=>new Node(),button:(label,fn)=>{const n=new Node();n.textContent=label;n.addEventListener('click',fn);return n;},toast:t=>notices.push(t),artists:()=>'',formatTime:String,image:()=>new Node(),navigate:r=>routes.push(r),
};
api.events.addEventListener('track-menu',e=>menus.push(e.detail));
const context=vm.createContext({console,URL,Date,Math,Number,Promise,Event,setTimeout,clearTimeout,CustomEvent:class extends Event{constructor(k,o){super(k);this.detail=o.detail;}},document:{querySelector:$,baseURI:'https://fixture.test/apps/shanhai/',activeElement:null},navigator:{mediaSession:{setActionHandler(){}}},MediaMetadata:class{}});
const modules=new Map();async function load(name){if(modules.has(name))return modules.get(name);const mod=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});modules.set(name,mod);await mod.link(spec=>{if(spec==='./api.mjs'){if(!modules.has('api'))modules.set('api',new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context}));return modules.get('api');}return load(spec.slice(2));});return mod;}
const mod=await load('player.mjs');await mod.evaluate();
const source={info:{id:'owned',playback:'stream'},enabled:true,context:'a'.repeat(64),can:['isLiked','like','likeEpisode']};
const ctx={state,boot:{sources:[source]}};
const track=(id,extra={})=>({source:'owned',id,name:id,duration:24000,...extra});
let player=mod.namespace.createPlayer(ctx);
try{
 await player.play([track('a')]);await wait();
 let finish;settingsGate=new Promise(r=>finish=r);$('#volume').value='60';const pending=$('#volume').fire('change');await wait();ctx.state={...ctx.state,queue:[track('new-ui')],position:19};finish();await pending;await wait();settingsGate=null;
 const rewound=ctx.state.queue[0]?.id!=='new-ui';
 if(process.argv.includes('--probe')){console.log('BAR_MENU='+Boolean($('#current-more').handlers.click?.length));console.log('BAR_SOURCE_LIKE='+Boolean($('#current-like').handlers.click?.length));console.log('BAR_MUTE='+Boolean($('#mute').handlers.click?.length));console.log('VOLUME_RESPONSE_REWINDS_QUEUE='+rewound);}
 else{
  assert.equal(rewound,false);assert.equal(ctx.state.position,19);console.log('PASS volume settings reply does not rewind a newer state/queue/clock');
  await $('#current-more').fire('click');assert.equal(menus.at(-1).id,'a');assert.equal(menus.at(-1).source,'owned');
  assert.equal($('#current-like')['aria-pressed'],'false');await $('#current-like').fire('click');assert.equal(liked.a,true);assert.equal($('#current-like')['aria-pressed'],'true');assert.equal(calls.filter(c=>c.method==='like').at(-1).args.context,source.context);await $('#current-like').fire('click');assert.equal(liked.a,false);
  console.log('PASS current menu dispatches exact track; source likes toggle via actual declared Source methods/context');
  $('#volume').value='23';await $('#volume').fire('input');await $('#volume').fire('change');await $('#mute').fire('click');assert.equal($('#audio').volume,0);assert.equal($('#mute')['aria-pressed'],'true');await $('#mute').fire('click');assert.equal($('#audio').volume,.23);assert.equal($('#volume').value,'23');
  assert.equal(ctx.state.settings.volume,'23');assert.equal($('#audio').paused,false);console.log('PASS mute restores previous nonzero volume and keeps playback running');
  let releaseVolume;settingsGate=new Promise(r=>releaseVolume=r);$('#volume').value='30';const volumeFirst=$('#volume').fire('change');await wait();$('#volume').value='80';const volumeLast=$('#volume').fire('change');await wait();assert.equal($('#audio').volume,.8);releaseVolume();await volumeFirst;await volumeLast;settingsGate=null;assert.equal(ctx.state.settings.volume,'80');assert.equal($('#volume').value,'80');
  console.log('PASS rapid volume writes serialize and never repaint an older local gesture');
  api.events.dispatchEvent(new context.CustomEvent('source-like',{detail:{source:'owned',id:'a',on:true,context:source.context}}));assert.equal($('#current-like')['aria-pressed'],'true');api.events.dispatchEvent(new context.CustomEvent('source-like',{detail:{source:'owned',id:'a',on:false,context:'old-context'}}));assert.equal($('#current-like')['aria-pressed'],'true');
  console.log('PASS menu-origin heart notification is shared; stale identity notification is ignored');
  await player.play([track('episode',{showId:'show'})]);await wait();await $('#current-like').fire('click');assert.equal(calls.at(-1).method,'likeEpisode');
  source.can=['isLiked','like'];await player.play([track('episode2',{showId:'show'})]);await wait();assert.equal($('#current-like').classes.has('hidden'),true);const writes=calls.filter(c=>c.method==='like').length;await $('#current-like').fire('click');assert.equal(calls.filter(c=>c.method==='like').length,writes);
  console.log('PASS episode uses likeEpisode, never falls through to a source song-like method');
  source.can=['isLiked'];await player.play([track('read-only')]);await wait();assert.equal($('#current-like').disabled,true);source.can=['like'];const beforeOneWay=reads;await player.play([track('write-only')]);await wait();await $('#current-like').fire('click');assert.equal(reads,beforeOneWay);assert.equal(liked['write-only'],true);await $('#current-like').fire('click');assert.equal(liked['write-only'],false);
  console.log('PASS read-only likes stay disabled; write-only source starts with explicit like, never undeclared read');
  source.can=['isLiked','like','likeEpisode'];source.enabled=false;player.refreshSources();await wait();assert.equal($('#current-like').classes.has('hidden'),true);source.enabled=true;
  await player.play([track('bad')]);await wait();readOverride=()=>({});const prior=calls.filter(c=>c.method==='like').length;await $('#current-like').fire('click');assert.equal(calls.filter(c=>c.method==='like').length,prior);assert.equal($('#current-like')['aria-pressed'],'mixed');readOverride=null;await $('#current-like').fire('click');assert.equal(liked.bad,true);
  console.log('PASS disabled source stays hidden; incomplete liked map never guesses or writes, explicit retry recovers');
  writeError=Object.assign(Error('sign in required'),{status:409});await $('#current-like').fire('click');assert.equal(routes.at(-1).plugin,'owned');assert.equal(liked.bad,true);assert.equal($('#current-like')['aria-pressed'],'true');writeError=null;
  console.log('PASS sign-in refusal preserves known heart and opens existing source settings, no auto-login/retry');
  let finishBackground;readOverride=()=>new Promise(r=>finishBackground=r);await player.play([track('background')]);await wait();readOverride=null;await $('#current-like').fire('click');assert.equal($('#current-like')['aria-pressed'],'true');finishBackground({background:false});await wait();assert.equal($('#current-like')['aria-pressed'],'true');
  console.log('PASS old background liked response cannot overwrite a newer explicit successful action');
  let resolveOld;readOverride=()=>new Promise(r=>resolveOld=r);const changing=player.play([track('old-query')]);await wait();readOverride=null;await player.play([track('new-query')]);await wait();resolveOld({'old-query':true});await changing;await wait();assert.equal($('#current-like')['aria-pressed'],'false');
  console.log('PASS stale liked lookup cannot repaint another track');
  let finishLike;likeGate=new Promise(r=>finishLike=r);const toggle=$('#current-like').fire('click');await wait();source.context='b'.repeat(64);player.refreshSources();await wait();finishLike();await toggle;await wait();likeGate=null;assert.equal($('#current-like')['aria-pressed'],'false');
  console.log('PASS account/code context change discards late like result instead of repainting new identity');
  ctx.boot.sources.push({info:{id:'remote',playback:'remote'},enabled:true,context:'c'.repeat(64),can:['isLiked','like']});await player.play([track('remote-queued',{source:'remote'})]);await wait();assert.equal($('#current-more').disabled,true);assert.equal($('#current-like').classes.has('hidden'),true);const beforeUnknown=menus.length;await $('#current-more').fire('click');assert.equal(menus.length,beforeUnknown);
  console.log('PASS remote device unknown current track disables stale song actions instead of liking the old queue entry');
  const beforeReads=reads;player.refreshSources();await wait();assert.ok(reads>=beforeReads);player.dispose();const beforeDispose=calls.length;await $('#current-like').fire('click');await $('#mute').fire('click');assert.equal(calls.length,beforeDispose);
  console.log('PASS dispose detaches bar handlers and prevents old UI from sending writes');
 }
}finally{player.dispose();}
