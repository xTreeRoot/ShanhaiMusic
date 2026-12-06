/** Regression for the real NAS plugin view event handlers using a tiny DOM harness.
 * Catalog responses here are contract fixtures, not evidence that GitHub works.
 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import vm from 'node:vm';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const sourceRoot = process.env.NAS_SOURCE_ROOT || root;
const source = await fs.readFile(path.join(sourceRoot, 'internal/nas/web/plugins.mjs'), 'utf8');
class Element {
  constructor(tag, cls='', text='') { this.classList={add(){},remove(){}}; this.tagName=tag; this.className=cls; this.textContent=text; this.children=[]; this.dataset={}; this.handlers={}; this.disabled=false; this.value=''; }
  prepend(...nodes) { this.children.unshift(...nodes); }
  append(...nodes) { this.children.push(...nodes); }
  replaceChildren(...nodes) { this.children=nodes; }
  setAttribute(name,value) { this[name]=value; }
  removeAttribute(name) { delete this[name]; }
  addEventListener(name,fn) { this.handlers[name]=fn; }
  async fire(name='click') { return this.handlers[name]?.({preventDefault(){}}); }
}
const walk = node => [node,...node.children.flatMap(walk)];
const text = node => walk(node).map(n=>n.textContent).join('\n');
const find = (node,label) => {const found=walk(node).find(n=>n.tagName==='button'&&n.textContent===label);assert.ok(found,`missing action: ${label}`);return found;};
const drain = async()=>{for(let i=0;i<10;i++)await new Promise(r=>setImmediate(r));};
let respond=async()=>({Listings:[],More:false}),calls=[],modal,refreshes=0,ends=[];
const dialog={open:false,close(){this.open=false;const prior=ends;ends=[];for(const end of prior)end();}};
const closeModal=()=>dialog.close();
const el=(tag,cls='',text='')=>new Element(tag,cls,text);
const button=(label,fn,cls='')=>{const e=el('button',cls,label);e.addEventListener('click',fn);return e;};
const exports={requestApi:async(route,input)=>{calls.push({route,input});return respond(route,input);},sourceApi:async()=>null,stateApi:async()=>({}),events:{dispatchEvent(){refreshes++;}},navigate(){},el,button,toast(){},showModal(n){if(dialog.open)closeModal();modal=n;dialog.open=true;},onModalEnd(fn){ends.push(fn);return()=>{ends=ends.filter(end=>end!==fn);};},ask:async()=>null,confirmAction:async()=>false};
const context=vm.createContext({console,Event,FormData,URL,setTimeout,clearTimeout,document:{baseURI:'https://test/app/',querySelector(){return dialog;}}});
const api=new vm.SyntheticModule(Object.keys(exports),function(){for(const [k,v]of Object.entries(exports))this.setExport(k,v);},{context});
const helpers=new Map();
async function loadHelper(spec){
 if(spec==='./api.mjs')return api;
 if(helpers.has(spec))return helpers.get(spec);
 const helper=new vm.SourceTextModule(await fs.readFile(path.join(sourceRoot,'internal/nas/web',spec.slice(2)),'utf8'),{context});helpers.set(spec,helper);await helper.link(loadHelper);return helper;
}
const mod=new vm.SourceTextModule(source,{context});await mod.link(loadHelper);await mod.evaluate();
const {communityView,pluginView}=mod.namespace;
if (process.argv.includes('--probe')) {
 if (!communityView) console.log('COMMUNITY_SEARCH_PAGING=missing');
 else {
  const target=el('div');
  await communityView({route:{view:'community',query:'probe & query',page:2},boot:{sources:[]}},target);
  await drain();
  assert.equal(calls.at(-1).route,'plugins/community?query=probe%20%26%20query&page=2');
  console.log('COMMUNITY_SEARCH_PAGING=available');
 }
 process.exit(0);
}

const ctx={route:{view:'community'},boot:{sources:[]}};
let target=el('div');
respond=async(route)=>{const u=new URL('https://test/'+route);return {Listings:[{Repo:u.searchParams.get('page')==='2'?'owner/two':'owner/one',Name:'Sample'}],More:u.searchParams.get('page')==='1'};};
await communityView(ctx,target);await drain();
assert.equal(calls.at(-1).route,'plugins/community?query=&page=1');assert.match(text(target),/owner\/one/);
await find(target,'加载更多').fire();await drain();assert.equal(calls.at(-1).route,'plugins/community?query=&page=2');assert.match(text(target),/owner\/two/);assert.equal(walk(target).filter(n=>n.tagName==='article').length,2);
const form=walk(target).find(n=>n.tagName==='form'),input=walk(target).find(n=>n.type==='search');input.value='new & query';await form.fire('submit');await drain();assert.equal(calls.at(-1).route,'plugins/community?query=new%20%26%20query&page=1');assert.equal(walk(target).filter(n=>n.tagName==='article').length,1);
console.log('PASS community first page, append page two, search resets page and escapes query');
let attempts=0;respond=async()=>{if(!attempts++)throw Error('offline fixture');return {Listings:[],More:false};};target=el('div');await communityView(ctx,target);await drain();assert.match(text(target),/offline fixture/);await find(target,'重试').fire();await drain();assert.match(text(target),/暂无插件/);assert.equal(walk(target).find(n=>n.type==='search').disabled,false);
console.log('PASS catalog error, explicit retry, empty/manual-repository recovery, input reenabled');
let finish;respond=()=>new Promise(r=>finish=r);target=el('div');await communityView(ctx,target);ctx.route={view:'plugins'};finish({Listings:[{Repo:'stale/response'}],More:false});await drain();assert.doesNotMatch(text(target),/stale\/response/);
console.log('PASS stale community response ignored after route change');
ctx.boot.sources=[{info:{id:'fixture',name:'Fixture'},can:['search'],enabled:false,processGranted:true,permissions:{process:['helper']},permissionsSHA256:'server-exact-digest',requestHeaderScopes:[{hosts:['media.test'],kinds:['audio'],headerNames:['Cookie']}]}];respond=async()=>({});target=el('div');await pluginView(ctx,target);assert.match(text(target),/media.test/);assert.match(text(target),/Cookie/);await find(target,'停止允许运行本机程序').fire();assert.equal(calls.at(-1).input.permissionsSHA256,'server-exact-digest');assert.equal(calls.at(-1).input.enabled,false);assert.equal(refreshes,1);
console.log('PASS disabled plugin can revoke process grant using server digest; safe header scopes displayed');
ctx.boot.sources=[];target=el('div');await pluginView(ctx,target);assert.match(text(target),/尚未安装插件/);find(target,'发现社区插件');find(target,'从 GitHub 安装');find(target,'安装 ZIP');
console.log('PASS clean profile exposes community, GitHub and ZIP install actions; no bundled source');

// Closing before the start POST returns must cancel the exact returned attempt.
const {signIn,review}=mod.namespace;
calls=[];let resolveStart;
respond=async(route,input)=>{if(route==='signin'&&!input?.cancel)return new Promise(r=>resolveStart=r);return {ok:true};};
const login=signIn('fixture');await drain();closeModal();resolveStart({id:'old-attempt'});await login;
assert.equal(calls.filter(c=>c.input?.cancel).length,1);assert.equal(calls.find(c=>c.input?.cancel).input.id,'old-attempt');assert.ok(!calls.some(c=>c.route.startsWith('signin?')));
console.log('PASS closing before login-start response cancels exact attempt and never polls/reopens');
calls=[];let resolvePoll;const previousRefresh=refreshes;
respond=async(route,input)=>{if(route==='signin'&&!input?.cancel)return {id:'poll-attempt'};if(route.startsWith('signin?'))return new Promise(r=>resolvePoll=r);return {ok:true};};
const polling=signIn('fixture');await drain();closeModal();resolvePoll({id:'poll-attempt',status:'complete',account:{name:'late account'}});await polling;
assert.equal(refreshes,previousRefresh);assert.ok(calls.some(c=>c.input?.cancel&&c.input.id==='poll-attempt'));
console.log('PASS late login completion after close is ignored and cannot update current account UI');
calls=[];respond=async()=>({ok:true});
await review({ticket:'review-only',supported:true,manifest:{id:'fixture',name:'Fixture',permissions:{network:[]}}});closeModal();await drain();assert.equal(calls.filter(c=>c.input?.operation==='discard').length,1);
console.log('PASS closing permission review discards staged package exactly once');
calls=[];let finishInstall;
respond=async(route,input)=>input?.operation==='install'?new Promise(r=>finishInstall=r):({ok:true});
await review({ticket:'confirmed',supported:true,manifest:{id:'fixture',name:'Fixture',permissions:{network:[]}}});
const installing=find(modal,'确认权限并安装').fire();await drain();closeModal();assert.ok(!calls.some(c=>c.input?.operation==='discard'));finishInstall({ok:true});await installing;assert.ok(!calls.some(c=>c.input?.operation==='discard'));
console.log('PASS confirmed install is not discarded mid-write; closing cannot close or navigate a later dialog');
