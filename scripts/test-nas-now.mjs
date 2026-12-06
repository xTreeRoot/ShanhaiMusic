/** 回归真实播放页在来源没有字幕时保留媒体操作；不把 DOM 合同测试当媒体解码。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
class Node {
  constructor(tag='',className='',text=''){Object.assign(this,{tag,className,textContent:text,children:[],handlers:{},classes:new Set()});this.classList={add:value=>this.classes.add(value),toggle:(value,on)=>on?this.classes.add(value):this.classes.delete(value)};}
  append(...nodes){this.children.push(...nodes);} replaceChildren(...nodes){this.children=nodes;}
  setAttribute(key,value){this[key]=value;} addEventListener(name,fn){this.handlers[name]=fn;}
}
const flatten=node=>[node,...node.children.flatMap(flatten)];
let lyricResult,lyricCalls=0,toggled=0,seek=-1;const saved=[],navigated=[],events=new EventTarget();
const api={requestApi:async()=>{},sourceApi:async()=>{lyricCalls++;if(lyricResult instanceof Error)throw lyricResult;return lyricResult;},stateApi:async input=>{saved.push(input);return {settings:input.settings};},events,navigate:route=>navigated.push(route),el:(...args)=>new Node(...args),button:(title,fn)=>{const n=new Node('button','',title);n.handlers.click=fn;return n;},toast(){},artists:()=>'',formatTime:()=>'',image:()=>new Node('img'),showModal(){},copyText:async()=>{},ask:async()=>'',confirmAction:async()=>false};
const context=vm.createContext({console,CustomEvent:class extends Event{constructor(name,init){super(name);this.detail=init.detail;}},document:{querySelector:()=>null}});
const source=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web/views.mjs'),'utf8'),{context});
await source.link(spec=>{const exports=spec==='./api.mjs'?api:spec==='./collection-header.mjs'?{collectionHeader(){}}:spec==='./catalog-pages.mjs'?{createTrackPageFeed:()=>null}:spec==='./resources.mjs'?{resourceView(){}}:spec==='./browse-pages.mjs'?{createBrowseCollection(){},createBrowseTrackPageFeed(){},browseTracks(){}}:{editDiscovery(){}};return new vm.SyntheticModule(Object.keys(exports),function(){for(const[key,value]of Object.entries(exports))this.setExport(key,value);},{context});});await source.evaluate();
const make=async(capabilities,result,radio=null)=>{
  lyricResult=result;const target=new Node(),ctx={source:'fixture',epoch:1,boot:{sources:[{info:{id:'fixture'},can:capabilities}]},state:{settings:{}},radio,player:{current:()=>({source:'fixture',id:'owned',name:'Owned'}),endRadio:()=>{ctx.radio=null;},toggleVideo:()=>toggled++,seekTo:value=>seek=value}};
  await source.namespace.createViews(ctx,target,1).render({view:'now'});return {target,ctx,nodes:flatten(target)};
};
let failed=false,first;
try{first=await make(['lyrics','video'],Error('no subtitles available'));}catch{failed=true;}
if(process.argv.includes('--probe')){console.log('NOW_WITHOUT_LYRICS='+(!failed));}
else{
  assert.equal(failed,false,'optional lyrics must not reject the entire now page');
  assert.ok(first.nodes.some(n=>n.textContent==='暂无歌词'));
  assert.ok(!first.nodes.some(n=>n.textContent==='评论'),'now page must not expose undeclared comments');
  const quality=first.nodes.find(n=>n['aria-label']==='音质'),video=first.nodes.find(n=>n['aria-label']==='画质');assert.ok(quality&&video);
  quality.value='lossless';await quality.handlers.change();assert.equal(saved.at(-1).settings.quality,'lossless');
  await first.nodes.find(n=>n.textContent==='打开视频').handlers.click();assert.equal(toggled,1);
  const count=lyricCalls;await make(['video'],null);assert.equal(lyricCalls,count,'undeclared lyrics must not be called');
  const timed=await make(['lyrics'],{lines:[{start:1000,text:'One'},{start:2500,text:'Two'}]});
  await timed.nodes.find(n=>n.textContent==='Two').handlers.click();assert.equal(seek,2.5);
  const event=new Event('time');event.detail=2;events.dispatchEvent(event);assert.ok(timed.nodes.find(n=>n.textContent==='One').classes.has('current'));
  timed.ctx.epoch=2;event.detail=3;events.dispatchEvent(event);assert.ok(!timed.nodes.find(n=>n.textContent==='Two').classes.has('current'),'obsolete page listener must detach');
  const commented=await make(['comments'],null);await commented.nodes.find(n=>n.textContent==='评论').handlers.click();assert.equal(navigated.at(-1).method,'comments');assert.equal(navigated.at(-1).source,'fixture');
  const radioPage=await make([],null,{source:'fixture',id:'station',label:'Night Drive'});await radioPage.nodes.find(n=>n.textContent==='Night Drive').handlers.click();assert.equal(navigated.at(-1).view,'stations');await radioPage.nodes.find(n=>n['aria-label']==='退出电台').handlers.click();assert.equal(radioPage.ctx.radio,null);
  console.log('PASS actual now page: missing lyrics keeps quality/video actions; undeclared lyrics not requested; timed lyric click/highlight and obsolete-page removal');
}
