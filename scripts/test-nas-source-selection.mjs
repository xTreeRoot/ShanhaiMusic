/** 实际main入口的来源恢复、历史起点和串行偏好保存；只使用自有内存API。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import vm from 'node:vm';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
class Node{
 constructor(tag='',className='',textContent=''){Object.assign(this,{tag,className,textContent,children:[],listeners:{},value:'',disabled:false,open:false});this.classList={add(){},remove(){},toggle(){}};}
 append(...n){this.children.push(...n);}replaceChildren(...n){this.children=n;}setAttribute(k,v){this[k]=v;}removeAttribute(k){delete this[k];}addEventListener(e,f){(this.listeners[e]||=[]).push(f);}contains(){return false;}close(){this.open=false;}focus(){this.focused=true;}select(){}click(){return this.fire('click');}async fire(e,event={}){for(const f of this.listeners[e]||[])await f({target:this,...event});}
}
const sources=[{info:{id:'local',name:'本地文件'},enabled:true,can:['home']},{info:{id:'owned',name:'自有来源'},enabled:true,can:['home']},{info:{id:'off',name:'停用来源'},enabled:false,can:['home']}];
const copy=d=>JSON.parse(JSON.stringify(d)),tick=async()=>{for(let i=0;i<20;i++)await Promise.resolve();};
async function boot(saved='owned'){
 const nodes=new Map(),listeners={},doc={body:new Node(),documentElement:new Node(),querySelector:s=>{if(s==='dialog[open]')return null;if(!nodes.has(s))nodes.set(s,new Node());return nodes.get(s);},addEventListener:(event,fn)=>(listeners[event]||=[]).push(fn),listeners};
 let settings={source:saved,theme:'dark'},renders=[],writes=[],restores=0,viewDisposals=0,captured;
 const events=new EventTarget();
 const api={events,requestApi:async()=>({version:'owned',sources:copy(sources),state:{settings:copy(settings),queue:[],index:-1,position:0}}),sourceApi:async()=>[],stateApi:async(input,options)=>{writes.push({input:copy(input),options:copy(options)});Object.assign(settings,input.settings);return{settings:copy(settings),queue:[]};},el:(...a)=>new Node(...a),button:(label,action,c)=>{const n=new Node('button',c,label);n.addEventListener('click',action);return n;},toast(){},navigate:detail=>events.dispatchEvent(Object.assign(new Event('navigate'),{detail}))};
 const context=vm.createContext({console,document:doc,Promise,Event,EventTarget}),modules=new Map();
 const synthetic=values=>new vm.SyntheticModule(Object.keys(values),function(){for(const[k,v]of Object.entries(values))this.setExport(k,v);},{context});
 async function load(name){if(modules.has(name))return modules.get(name);const m=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});modules.set(name,m);await m.link(spec=>{
  if(spec==='./api.mjs')return synthetic(api);
  if(spec==='./suggestions.mjs')return synthetic({createSuggestions:()=>({dismiss(){},change(){}})});
  if(spec==='./icons.mjs')return synthetic({icon:()=>new Node('i')});
  if(spec==='./player.mjs')return synthetic({createPlayer:()=>({refreshSources(){},restore(){restores++;}})});
  if(spec==='./views.mjs')return synthetic({createViews:ctx=>{captured=ctx;return{render:async route=>renders.push(copy(route)),dispose:()=>viewDisposals++};}});
  if(spec==='./plugins.mjs')return synthetic({pluginView(){},communityView(){},settingsView(){}});
  return load(spec.slice(2));
 });return m;}
 const main=await load('main.mjs');await main.evaluate();await tick();
 return{nodes,doc,api,modules,renders,writes,ctx:()=>captured,settings:()=>settings,restores:()=>restores,viewDisposals:()=>viewDisposals};
}
let app=await boot();
if(process.argv.includes('--probe'))console.log('RESTORED_SOURCE='+app.renders[0].source);
else{
 assert.equal(app.renders[0].source,'owned');assert.equal(app.renders[0].view,'discover');assert.equal(app.restores(),1);assert.equal(app.writes.length,0,'initial restoration must not reset unrelated state');
 assert.equal(app.viewDisposals(),0);app.api.navigate({source:'local',view:'library'});await tick();assert.equal(app.viewDisposals(),1,'main retires row listeners/actions before replacing the view');assert.equal(app.writes[0].input.settings.source,'local');assert.equal(app.writes[0].options.keepalive,true);assert.equal(app.settings().theme,'dark');
 await app.nodes.get('#back').fire('click');await tick();assert.equal(app.renders.at(-1).source,'owned','Back returns to actual restored source, not imaginary local start');assert.equal(app.settings().source,'owned');
 const ctx=app.ctx();assert.equal(ctx.state.queue.length,0);
 await app.nodes.get('#refresh').fire('click');await tick();assert.equal(app.ctx().source,'owned');assert.equal(app.ctx().route.source,'owned','refresh does not jump away from current route');
 assert.equal((await boot('removed')).renders[0].source,'local');assert.equal((await boot('off')).renders[0].source,'local');
 const nav=app.modules.get('navigation.mjs').namespace;assert.equal(nav.initialSource(copy(sources),null).info.id,'local');
 let pending=[],errors=[],order=[];
 const select=nav.createSourceSelection({write:id=>{order.push(id);return new Promise((resolve,reject)=>pending.push({resolve,reject}));},onError:e=>errors.push(e.message)});
 const a=select('a'),b=select('b'),c=select('c');await tick();assert.equal(order.join(','),'a');pending[0].reject(Error('old failure'));await a.catch(()=>{});await tick();assert.equal(order.join(','),'a,b');assert.equal(errors.length,0);pending[1].resolve();await b;await tick();assert.equal(order.join(','),'a,b,c');pending[2].resolve();await c;
 const bad=select('last');await tick();pending[3].reject(Error('latest failure'));await bad.catch(()=>{});await tick();assert.deepEqual(errors,['latest failure']);
 console.log('PASS actual main bootstrap saved source/default-home/history-start; disabled/missing fallback; no initial write/autoplay; keepalive settings preserve unrelated fields; rapid source writes serial and stale errors suppressed');
 let toggles=0;app.doc.querySelector('#play-pause').addEventListener('click',()=>toggles++);
 const key=target=>({key:' ',code:'Space',target,preventDefault(){this.defaultPrevented=true;}});
 for(const listener of app.doc.listeners.keydown)listener(key({closest:selector=>selector.startsWith('button')?{}:null}));
 assert.equal(toggles,0,'native button Space must not also toggle media');
 for(const listener of app.doc.listeners.keydown)listener(key({closest:()=>null}));
 assert.equal(toggles,1,'background Space remains the player shortcut');
 const query=app.nodes.get('#query');query.focused=false;
 for(const listener of app.doc.listeners.keydown)listener({defaultPrevented:true,ctrlKey:true,key:'f'});
 assert.equal(query.focused,false,'section-handled Ctrl+F must not be stolen by global search');
 console.log('PASS keyboard routing: button Space preserved, background Space toggles, handled section shortcut not stolen');
}
