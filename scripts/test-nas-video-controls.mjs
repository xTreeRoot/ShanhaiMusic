/** 执行真实播放器的视频能力、浏览器支持和异步取消，使用自有媒体合同而非平台账号。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import {fileURLToPath} from 'node:url';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
class Node {
 constructor(){Object.assign(this,{children:[],handlers:{},value:'',src:'',currentTime:0,duration:24,paused:true,disabled:false,readyState:0,loads:0});this.classes=new Set();this.classList={add:k=>this.classes.add(k),remove:k=>this.classes.delete(k),toggle:(k,on)=>on===undefined?this.classes.has(k)?this.classes.delete(k):this.classes.add(k):on?this.classes.add(k):this.classes.delete(k)};}
 append(...n){this.children.push(...n);}replaceChildren(...n){this.children=n;}setAttribute(k,v){this[k]=v;}removeAttribute(k){if(k==='src')this.src='';else delete this[k];}
 addEventListener(k,fn,o){(this.handlers[k]||=[]).push({fn,once:o?.once});}removeEventListener(k,fn){this.handlers[k]=(this.handlers[k]||[]).filter(n=>n.fn!==fn);}async fire(k){for(const n of [...this.handlers[k]||[]]){if(n.once)this.removeEventListener(k,n.fn);await n.fn({});}}
 pause(){if(!this.paused){this.paused=true;void this.fire('pause');}}load(){this.loads++;this.currentTime=0;this.readyState=0;}async play(){this.paused=false;await this.fire('playing');}
}
const nodes=new Map(),$=key=>{if(!nodes.has(key))nodes.set(key,new Node());return nodes.get(key);};
let state={settings:{volume:'70'},queue:[],index:-1,position:0},videoJob,videoError,fullscreenCalls=0,pipCalls=0;
const requests=[],notices=[];
const source={info:{id:'owned',playback:'stream'},enabled:true,context:'a'.repeat(64),can:[]};
const api={requestApi:async(route,input)=>{requests.push({route,input});if(input?.video){if(videoJob)return videoJob;if(videoError)throw videoError;}return {url:'./media/owned',type:'video/mp4'};},sourceApi:async()=>({}),
 stateApi:async input=>(state=input.operation==='session'?{...state,queue:input.queue,index:input.index,position:input.position}:{...state,settings:{...state.settings,...input.settings}}),
 events:new EventTarget(),el:()=>new Node(),button:(label,fn)=>{const n=new Node();n.textContent=label;n.addEventListener('click',fn);return n;},toast:t=>notices.push(t),artists:()=>'',formatTime:String,image:()=>new Node(),navigate:()=>{}};
const document={querySelector:$,createElement:()=>new Node(),baseURI:'https://owned.test/apps/shanhai/',activeElement:null,fullscreenEnabled:false,pictureInPictureEnabled:false};
const context=vm.createContext({console,URL,Date,Math,Number,Promise,Event,setTimeout,clearTimeout,CustomEvent:class extends Event{constructor(k,o){super(k);this.detail=o.detail;}},document,navigator:{},MediaMetadata:class{}});
const modules=new Map();async function load(name){if(modules.has(name))return modules.get(name);const mod=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});modules.set(name,mod);await mod.link(spec=>{if(spec==='./api.mjs'){if(!modules.has('api'))modules.set('api',new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context}));return modules.get('api');}return load(spec.slice(2));});return mod;}
const mod=await load('player.mjs');await mod.evaluate();
const ctx={state,boot:{sources:[source]}},player=mod.namespace.createPlayer(ctx),wait=async()=>{for(let i=0;i<8;i++)await new Promise(r=>setImmediate(r));};
const visible=id=>!$(id).classes.has('hidden'),count=()=>requests.filter(r=>r.input?.video).length;
try {
 const noTrackVisible=visible('#video-toggle');
 await player.play([{source:'owned',id:'audio'}]);await player.toggleVideo();
 const audioOnlyVisible=visible('#video-toggle'),audioOnlyRequests=count();
 if(!process.argv.includes('--probe')){
  assert.equal(noTrackVisible,false);assert.equal(audioOnlyVisible,false);assert.equal(audioOnlyRequests,0);
  assert.equal($('#video-toggle').disabled,true);assert.equal(visible('#fullscreen'),false);assert.equal(visible('#pip'),false);
  console.log('PASS no-track/audio-only has no video action or undeclared video request; unsupported browser controls hidden');
 }
 source.can=['video'];player.refreshSources();await player.play([{source:'owned',id:'pending'}]);
 if(process.argv.includes('--probe')){
  let finish;videoJob=new Promise(r=>finish=r);const pending=player.toggleVideo();await wait();player.dispose();finish({url:'./media/late',type:'video/mp4'});await pending;
  console.log('AUDIO_ONLY_VIDEO_VISIBLE='+audioOnlyVisible);console.log('AUDIO_ONLY_VIDEO_REQUESTS='+audioOnlyRequests);console.log('DISPOSED_VIDEO_MOUNTED='+Boolean($('#video').src));
 }else{
  assert.equal(visible('#video-toggle'),true);assert.equal($('#video-toggle').disabled,false);
  document.fullscreenEnabled=true;document.pictureInPictureEnabled=true;
  $('#video').requestFullscreen=async()=>{fullscreenCalls++;};$('#video').requestPictureInPicture=async()=>{pipCalls++;};
  let finish;videoJob=new Promise(r=>finish=r);const first=player.toggleVideo();await wait();const before=count();await player.toggleVideo();assert.equal(count(),before);assert.equal($('#video-toggle').disabled,true);
  finish({url:'./media/prepared',type:'video/mp4'});await first;videoJob=null;
  assert.equal($('#video-toggle')['aria-pressed'],'true');assert.equal(visible('#video-stage'),true);assert.equal($('#fullscreen').disabled,true);
  $('#video').readyState=3;await $('#video').fire('loadedmetadata');await $('#fullscreen').fire('click');await $('#pip').fire('click');assert.equal(fullscreenCalls,1);assert.equal(pipCalls,1);
  await player.toggleVideo();assert.equal(visible('#video-stage'),false);assert.equal($('#video-toggle')['aria-pressed'],'false');
  console.log('PASS preparation deduplicated; pressed/stage/metadata readiness and supported native APIs follow actual video lifecycle');
  source.enabled=false;player.refreshSources();const beforeDisabled=count();await player.toggleVideo();assert.equal(count(),beforeDisabled);assert.equal(visible('#video-toggle'),false);source.enabled=true;
  await player.play([{source:'owned',id:'resource',resourceParentId:'folder'}]);await player.toggleVideo();assert.equal(count(),beforeDisabled);assert.equal(visible('#video-toggle'),false);
  await player.play([{source:'owned',id:'unavailable',unavailable:true}]);await player.toggleVideo();assert.equal(count(),beforeDisabled);
  source.info.playback='remote';player.refreshSources();await player.toggleVideo();assert.equal(count(),beforeDisabled);assert.equal(visible('#video-toggle'),false);source.info.playback='stream';
  console.log('PASS disabled, universal-resource, unavailable and remote tracks never call the MV endpoint');
  await player.play([{source:'owned',id:'obsolete'}]);let late;videoJob=new Promise(r=>late=r);const obsolete=player.toggleVideo();await wait();source.context='b'.repeat(64);player.refreshSources();late({url:'./media/obsolete',type:'video/mp4'});await obsolete;videoJob=null;
  assert.equal($('#video').src,'');assert.equal(visible('#video-stage'),false);
  console.log('PASS source context refresh cancels late video preparation without mounting old media');
  videoError=Error('owned-video-unavailable');await assert.rejects(player.toggleVideo(),/owned-video-unavailable/);videoError=null;assert.equal($('#video-toggle').disabled,false);await player.toggleVideo();assert.equal(visible('#video-stage'),true);
  document.fullscreenEnabled=false;document.pictureInPictureEnabled=false;$('#video').readyState=3;await $('#video').fire('loadedmetadata');assert.equal(visible('#fullscreen'),false);assert.equal(visible('#pip'),false);await $('#fullscreen').fire('click');await $('#pip').fire('click');assert.equal(fullscreenCalls,1);assert.equal(pipCalls,1);
  console.log('PASS explicit retry recovers request failure; browser policy-disabled actions do not invoke native APIs');
  source.can=[];player.refreshSources();assert.equal(visible('#video-stage'),false);assert.equal(visible('#video-toggle'),false);
  source.can=['video'];player.refreshSources();let final;videoJob=new Promise(r=>final=r);const disposed=player.toggleVideo();await wait();player.dispose();final({url:'./media/disposed',type:'video/mp4'});await disposed;videoJob=null;assert.equal($('#video').src,'');assert.equal(visible('#video-stage'),false);
  const afterDispose=count();await player.toggleVideo();assert.equal(count(),afterDispose);
  console.log('PASS capability removal closes active stage; dispose cancels pending work and prevents subsequent requests');
 }
} finally {player.dispose();}
