/** 执行真实设置页面模块，验证分类导航、懒加载、搜索、外观及迟到响应。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import vm from 'node:vm';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const root=process.env.NAS_SOURCE_ROOT || path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
class Element {
  constructor(tag,cls='',text=''){this.tagName=tag;this.className=cls;this.textContent=text;this.children=[];this.dataset={};this.handlers={};this.value='';this.classList={add(){},remove(){},toggle(){}};}
  append(...nodes){this.children.push(...nodes);}
  prepend(...nodes){this.children.unshift(...nodes);}
  replaceChildren(...nodes){this.children=nodes;}
  setAttribute(k,v){this[k]=String(v);}
  removeAttribute(k){delete this[k];}
  addEventListener(k,f){this.handlers[k]=f;}
  async fire(k='click',event={}){await this.handlers[k]?.({preventDefault(){},...event});}
  focus(){this.focused=true;}
}
const el=(...args)=>new Element(...args),walk=n=>[n,...n.children.flatMap(walk)],text=n=>walk(n).map(x=>x.textContent).join('\n');
const calls=[],routes=[],toasts=[],html=el('html');
let custom, saveError;
const respond=async(route,input)=>{calls.push({route,input});if(custom){const answer=custom(route,input);if(answer!==undefined)return answer;}if(route==='node')return {bound:false};if(route==='network')return {explicitProxy:false};if(route==='folders')return {roots:[],count:0};return {};};
const ctx={epoch:1,source:'local',route:{view:'settings'},boot:{sources:[],limits:{nativeVLC:true}},state:{settings:{quality:'high'},queue:[],index:-1,position:0}};
const api={requestApi:respond,sourceApi:async(id,method)=>{calls.push({source:id,method});return method==='account'?{name:'Existing account'}:'';},stateApi:async(input)=>{calls.push({state:input});if(saveError)throw saveError;return {settings:{...ctx.state.settings,...input.settings},queue:['stale-response']};},events:{dispatchEvent(){}},navigate:r=>routes.push(r),el,button:(label,fn,cls='')=>{const n=el('button',cls,label);n.addEventListener('click',fn);return n;},toast:message=>toasts.push(message),showModal(){},onModalEnd(){return()=>{};},ask:async()=>null,confirmAction:async()=>false};
const context=vm.createContext({console,URL,Event,CustomEvent:class{},FormData,setTimeout,clearTimeout,document:{baseURI:'https://fixture.test/apps/shanhai/',documentElement:html,querySelector:()=>null}});
const a=new vm.SyntheticModule(Object.keys(api),function(){for(const [k,v] of Object.entries(api))this.setExport(k,v);},{context});
const modules=new Map();
async function load(name){if(modules.has(name))return modules.get(name);const mod=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});modules.set(name,mod);await mod.link(spec=>spec==='./api.mjs'?a:load(spec.slice(2)));return mod;}
const mod=await load('plugins.mjs');await mod.evaluate();
const render=async(route={view:'settings'})=>{ctx.route=route;const target=el('div');await mod.namespace.settingsView(ctx,target);return target;};
const byLabel=(target,label)=>{const n=walk(target).find(n=>n['aria-label']===label);assert.ok(n,'missing '+label);return n;};
const drain=async()=>{for(let i=0;i<12;i++)await new Promise(r=>setImmediate(r));};
let target=await render();
if(process.argv.includes('--probe')){console.log('SETTINGS_CLASSIFIED='+walk(target).some(n=>n['aria-label']==='设置分类'));console.log('SETTINGS_SEARCH='+walk(target).some(n=>n.type==='search'));console.log('APPEARANCE_CONTROL='+walk(target).some(n=>n['aria-label']==='外观'));process.exit(0);}
assert.equal(calls.length,0,'opening general settings must not fetch network, node, folders, or accounts');
const appearance=byLabel(target,'外观');appearance.value='dark';await appearance.fire('change');assert.equal(html['data-appearance'],'dark');assert.equal(ctx.state.settings.appearance,'dark');assert.deepEqual(ctx.state.queue,[],'settings response must not replace live queue');
console.log('PASS general has no side-effecting RPC; explicit dark appearance persists without replacing queue');
saveError=Error('save failed');appearance.value='light';await appearance.fire('change');assert.equal(html['data-appearance'],'dark');assert.equal(appearance.value,'dark');assert.equal(appearance.disabled,false);assert.equal(toasts.at(-1),'save failed');saveError=null;
const shell=walk(target).find(n=>n.className==='settings-shell');await shell.fire('keydown',{ctrlKey:true,key:'f'});assert.equal(byLabel(target,'搜索设置').focused,true);
console.log('PASS failed preference save restores control and existing appearance; keyboard search focuses actual input');
await byLabel(target,'网络').fire();assert.equal(routes.at(-1).settingsPage,'network');
calls.length=0;target=await render({view:'settings',settingsPage:'network'});assert.deepEqual(calls.map(c=>c.route),['network']);byLabel(target,'启用应用代理');
console.log('PASS page navigation retains source and network opens only its existing network API');
calls.length=0;target=await render();const search=byLabel(target,'搜索设置');search.value='代理';await search.fire('input');await drain();byLabel(target,'启用应用代理');assert.equal(walk(target).filter(n=>n['aria-label']==='外观').length,0);assert.deepEqual(calls.map(c=>c.route),['network']);
search.value='没有这个设置';await search.fire('input');await drain();assert.match(text(target),/未找到设置/);search.value='';await search.fire('input');await drain();byLabel(target,'外观');
console.log('PASS search filters real controls, no-match is explicit, clearing restores selected page');
ctx.boot.sources=[{info:{id:'fixture',name:'Fixture',settings:[{key:'greeting',label:'问候语',type:'text'}]},can:['account','signIn'],enabled:true}];
calls.length=0;target=await render({view:'settings',plugin:'fixture'});assert.equal(calls.filter(c=>c.method==='account').length,1);byLabel(target,'Fixture 问候语');assert.equal(calls.some(c=>c.route==='node'||c.route==='network'),false);
console.log('PASS source setup deep-link preserves account and existing plugin setting controls without unrelated RPC');
calls.length=0;target=await render({view:'settings',settingsPage:'backup'});assert.deepEqual(calls.map(c=>c.route),['node']);assert.match(text(target),/导出备份/);assert.doesNotMatch(text(target),/MB Server 地址/);
console.log('PASS backup retains review/export contract without rendering node credential fields');
target=await render({view:'settings',settingsPage:'playback'});byLabel(target,'音频音质');byLabel(target,'视频画质');byLabel(target,'解码方式');
console.log('PASS playback keeps all existing quality and packaged VLC choices');
let finish;custom=(route)=>route==='network'?new Promise(r=>finish=r):undefined;target=await render();const input=byLabel(target,'搜索设置');input.value='代理';const old=input.fire('input');await drain();input.value='外观';await input.fire('input');await drain();finish({explicitProxy:false});await old;await drain();byLabel(target,'外观');assert.equal(walk(target).filter(n=>n['aria-label']==='启用应用代理').length,0);
console.log('PASS late section response after new search cannot replace current results');
custom=route=>{if(route==='network')throw Error('network settings failed');};target=await render({view:'settings',settingsPage:'network'});assert.match(text(target),/network settings failed/);const retry=walk(target).find(n=>n.textContent==='重试');custom=null;await retry.fire();byLabel(target,'启用应用代理');
console.log('PASS failed section retains navigation and retries only on explicit action');
