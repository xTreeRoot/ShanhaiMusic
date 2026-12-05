/** Exercise the real createPlayer handlers against a contract-only media/Source DOM harness; browser decoding is verified separately. */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..'),sourceRoot=process.env.NAS_SOURCE_ROOT||root;
class Node {
 constructor(){this.children=[];this.handlers={};this.value='';this.textContent='';this.src='';this.currentTime=0;this.duration=24;this.paused=true;this.classList={add(){},remove(){},toggle(){}};}
 append(...nodes){this.children.push(...nodes);} replaceChildren(...nodes){this.children=nodes;} setAttribute(k,v){this[k]=v;} removeAttribute(k){if(k==='src')this.src='';else delete this[k];}
 addEventListener(name,fn,options){(this.handlers[name]||=[]).push({fn,once:options?.once});} removeEventListener(name,fn){this.handlers[name]=(this.handlers[name]||[]).filter(item=>item.fn!==fn);} async fire(name){for(const item of [...this.handlers[name]||[]]){if(item.once)this.removeEventListener(name,item.fn);await item.fn({});}}
 pause(){if(!this.paused){this.paused=true;void this.fire('pause');}} load(){this.currentTime=0;this.loads=(this.loads||0)+1;this.metadataAttachedAtLoad=Boolean(this.handlers.loadedmetadata?.length);} async play(){this.paused=false;await this.fire('playing');}
}
const dom=new Map();const $=name=>{if(!dom.has(name))dom.set(name,new Node());return dom.get(name);};
const calls=[],messages=[],actions={};let failNext=false,deferredRequest;let state={settings:{},queue:[],index:-1,position:0},remote={playing:false,trackId:'b',position:2000,duration:90000,volume:70};
const sourceApi=async(source,method,args)=>{calls.push({source,method,args});if(method==='remotePlay'){remote.playing=true;remote.trackId=args.ids[args.from];remote.position=args.position;}if(method==='remotePause')remote.playing=false;if(method==='remoteResume')remote.playing=true;if(method==='remoteSeek')remote.position=args.position;if(method==='remoteVolume')remote.volume=args.percent;if(method==='remoteState')return {...remote};return {ok:true};};
const api={sourceApi,requestApi:async(route,input)=>{calls.push({route,input});if(failNext){failNext=false;throw Error('fixture quality failed');}if(deferredRequest){const pending=deferredRequest;deferredRequest=undefined;return pending;}return {url:'./media/owned-wav'};},stateApi:async(input)=>{state={...state,...(input.operation==='session'?{queue:input.queue,index:input.index,position:input.position}:{settings:{...state.settings,...input.settings}})};return state;},events:new EventTarget(),el:()=>new Node(),button:(label,action)=>{const n=new Node();n.textContent=label;n.addEventListener('click',action);return n;},toast:s=>messages.push(s),artists:()=>'',formatTime:s=>String(Math.floor(s||0)),image:()=>new Node(),navigate(){}};
const context=vm.createContext({console,URL,Date,Math,Number,Promise,Event,CustomEvent:class extends Event{constructor(name,init){super(name);this.detail=init?.detail;}},setTimeout,clearTimeout,document:{querySelector:$,createElement:()=>new Node(),baseURI:'https://fixture.test/apps/shanhai/',activeElement:null},navigator:{mediaSession:{setActionHandler(name,fn){actions[name]=fn;}}},MediaMetadata:class{}});
const modules=new Map();
async function load(file){if(modules.has(file))return modules.get(file);const text=await fs.readFile(path.join(sourceRoot,'internal/nas/web',file),'utf8');const mod=new vm.SourceTextModule(text,{context});modules.set(file,mod);await mod.link(async(spec)=>{if(spec==='./api.mjs'){if(!modules.has('api')){const a=new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context});modules.set('api',a);}return modules.get('api');}return load(spec.slice(2));});return mod;}
const mod=await load('player.mjs');await mod.evaluate();
const ctx={state,boot:{sources:[{info:{id:'remote',playback:'remote'},can:[]},{info:{id:'local',playback:'stream'},can:['video']}]}};
const queue=[{source:'remote',id:'a',name:'Remote A'},{source:'local',id:'owned',name:'Owned'},{source:'remote',id:'a',name:'Duplicate A'},{source:'remote',id:'b',name:'Remote B'}];
let player=mod.namespace.createPlayer(ctx);
try{
 await player.play(queue,3);
 const command=calls.find(c=>c.method==='remotePlay');
 if(process.argv.includes('--probe')){console.log('REMOTE_FROM='+command.args.from);process.exitCode=0;}
 else {
  assert.equal(command.args.from,2);assert.equal(JSON.stringify(command.args.ids),'["a","a","b"]');assert.equal($('#play-pause')['aria-label'],'暂停');
  await $('#play-pause').fire('click');assert.equal(remote.playing,false);assert.equal($('#play-pause')['aria-label'],'播放');
  await $('#play-pause').fire('click');assert.equal(remote.playing,true);assert.equal($('#play-pause')['aria-label'],'暂停');
  await player.seekTo(12.5);assert.equal(remote.position,12500);assert.equal(state.position,12.5);
  $('#volume').value='44';await $('#volume').fire('change');assert.equal(remote.volume,44);
  await player.play(queue,1);assert.equal(remote.playing,false);assert.ok($('#audio').src.endsWith('/media/owned-wav'));assert.equal($('#audio').paused,false);
  await player.seekTo(6);assert.equal($('#audio').currentTime,6);
  const before=calls.filter(c=>c.method==='remotePlay').length;
  ctx.state={...state,queue,index:3,position:20};player.dispose?.();const restored=mod.namespace.createPlayer(ctx);await restored.restore();assert.equal(calls.filter(c=>c.method==='remotePlay').length,before);restored.dispose?.();
  console.log('PASS actual createPlayer: mixed-source remote index, pause/resume, seek/volume, switching to real media transport, local seek, restore without remote autoplay');
  assert.deepEqual(messages,[]);
  dom.clear();player=mod.namespace.createPlayer(ctx);
  const wait = () => new Promise(resolve=>setTimeout(resolve,0));
  await player.play(queue,1);await $('#audio').fire('loadedmetadata');await player.seekTo(11);
  ctx.state.settings.quality='lossless';failNext=true;
  api.events.dispatchEvent(new context.CustomEvent('quality-change',{detail:{key:'quality',previous:'high'}}));await wait();
  assert.equal(state.position,11,'quality transition must not save zero before metadata');
  await $('#audio').fire('loadedmetadata');assert.equal($('#audio').currentTime,11);assert.equal($('#audio').paused,false);assert.equal(ctx.state.settings.quality,'high');
  assert.equal(messages.filter(m=>m.includes('新音质加载失败')).length,1);
  const failureCount=messages.length;let rejectOld;
  deferredRequest=new Promise((_,reject)=>{rejectOld=reject;});
  api.events.dispatchEvent(new context.CustomEvent('quality-change',{detail:{key:'quality'}}));await wait();
  await player.play([{source:'local',id:'next',name:'New selection'}]);rejectOld(Error('late old quality failure'));await wait();
  assert.equal(messages.length,failureCount,'late failure must not change a newer selection');assert.equal(player.current().id,'next');
  await $('#audio').fire('loadedmetadata');await player.seekTo(9);$('#audio').pause();
  api.events.dispatchEvent(new context.CustomEvent('quality-change',{detail:{key:'quality'}}));await wait();
  assert.equal(state.position,9);await $('#audio').fire('loadedmetadata');assert.equal($('#audio').currentTime,9);assert.equal($('#audio').paused,true);
  $('#audio').error={code:3};await $('#audio').fire('error');await wait();await $('#audio').fire('loadedmetadata');assert.equal($('#audio').currentTime,9);
  console.log('PASS real player handlers: pending restore position, failed quality recovery, paused intent and obsolete response rejection');
  const video=$('#video');video.loads=0;
  await player.toggleVideo();
  if(process.argv.includes('--video-probe'))console.log('VIDEO_LOADS='+video.loads+' METADATA_ARMED='+video.metadataAttachedAtLoad);
  else if(!process.argv.includes('--restore-probe')) {
    assert.equal(video.loads,1,'mountMedia owns media loading; a second video.load resets the active transport');
    assert.equal(video.metadataAttachedAtLoad,true,'restore listener must be installed before the transport starts');
    await video.fire('loadedmetadata');assert.equal(video.currentTime,9);
    video.readyState=2;video.seeking=true;video.currentTime=1;$('#audio').currentTime=12;
    await $('#audio').fire('timeupdate');assert.equal(video.currentTime,1,'a pending video seek must not be repeatedly reset by the audio clock');
    video.seeking=false;await $('#audio').fire('timeupdate');assert.equal(video.currentTime,12);
    ctx.state.settings.videoQuality='standard';api.events.dispatchEvent(new context.CustomEvent('quality-change',{detail:{key:'videoQuality'}}));await wait();
    assert.equal(calls.filter(c=>c.input?.video).at(-1).input.quality,'standard');
    console.log('PASS actual video lifecycle: one transport load, early metadata restore, no seek thrash, actual quality request forwarded');
  }
  if(!process.argv.includes('--video-probe')){
    await player.toggleVideo();player.dispose();dom.clear();
    ctx.state={...state,queue:[{source:'local',id:'restored',name:'Restored'}],index:0,position:17};
    let resolveRestore;deferredRequest=new Promise(resolve=>{resolveRestore=resolve;});
    player=mod.namespace.createPlayer(ctx);const beforeRestore=calls.filter(c=>c.route==='play').length;
    const restoring=player.restore();await wait();
    const earlyClick=$('#play-pause').fire('click');await wait();
    if(process.argv.includes('--restore-probe')){
      console.log('RESTORE_REQUESTS='+(calls.filter(c=>c.route==='play').length-beforeRestore));
      resolveRestore({url:'./media/restored'});await restoring;await earlyClick;
    }else{
      assert.equal(calls.filter(c=>c.route==='play').length-beforeRestore,1,'play during pending restore must join the same source resolution');
      resolveRestore({url:'./media/restored'});await restoring;await earlyClick;await $('#audio').fire('loadedmetadata');
      assert.equal($('#audio').currentTime,17,'early play preserves restored position');assert.equal($('#audio').paused,false);
      console.log('PASS pending restored playback: early click joins one source request and resumes the saved position');
      await player.play([{source:'local',id:'newer',name:'Newer'}]);
      let finishOld;deferredRequest=new Promise(resolve=>{finishOld=resolve;});
      ctx.state.position=6;const oldRestore=player.restore();await wait();const oldClick=$('#play-pause').fire('click');await wait();
      await player.play([{source:'local',id:'latest',name:'Latest'}]);$('#audio').pause();finishOld({url:'./media/old'});await oldRestore;await oldClick;
      assert.equal(player.current().id,'latest');assert.equal($('#audio').paused,true,'late restore play intent must not autoplay a newer selection');
      let rejectRestore;deferredRequest=new Promise((_,reject)=>{rejectRestore=reject;});
      const failing=player.restore().catch(error=>error.message);await wait();const failedClick=$('#play-pause').fire('click');await wait();
      rejectRestore(Error('restore-source-unavailable'));assert.equal(await failing,'restore-source-unavailable');await failedClick;assert.equal(messages.at(-1),'restore-source-unavailable');
      await $('#play-pause').fire('click');assert.equal($('#audio').paused,false,'a rejected restore must release the loading job for an explicit retry');
      console.log('PASS pending restore cancellation: obsolete play intent ignored; rejected job released; explicit retry succeeds');
    }
  }
 }
}finally{player.dispose?.();}
