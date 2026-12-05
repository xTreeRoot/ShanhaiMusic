/** 通用资源文件附件/有界文本和位图预览的实际前端模块回归；不接触用户数据。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import vm from 'node:vm';
class Node{
 constructor(tag='',className='',textContent=''){Object.assign(this,{tag,className,textContent,children:[],listeners:{}});}
 append(...n){this.children.push(...n);}replaceChildren(...n){this.children=n;}addEventListener(e,f){this.listeners[e]=f;}
}
let modal,end,reply,request,fetcher,fetchCalls,created=[],revoked=[];
const el=(...a)=>new Node(...a);
const api={stateApi:async()=>({}),toast(){},el,button:(label,action)=>{const n=el('button','',label);n.click=action;return n;},showModal:n=>modal=n,onModalEnd:f=>end=f,requestApi:async(route,input)=>{request={route,input};return typeof reply==='function'?await reply():reply;}};
class TestURL extends URL{static createObjectURL(b){created.push(b);return'blob:owned';}static revokeObjectURL(u){revoked.push(u);}}
const context=vm.createContext({console,URL:TestURL,AbortController,Blob,fetch:(...args)=>{fetchCalls.push(args);return fetcher(...args);},document:{baseURI:'http://localhost/apps/shanhai/_session/scoped/'}});
const sourceRoot=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
const m=new vm.SourceTextModule(await fs.readFile(path.join(sourceRoot,'internal/nas/web/resource-file.mjs'),'utf8'),{context});
await m.link(()=>new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context}));await m.evaluate();
const flat=n=>[n,...n.children.flatMap(flat)],find=text=>flat(modal).find(n=>n.textContent===text),last=()=>flat(modal).at(-1);
const reset=()=>{modal=null;reply={url:'./media/local-file',name:'说明.txt',size:20,preview:'text'};fetchCalls=[];fetcher=async()=>new Response('<script>unsafe</script>',{headers:{'Content-Type':'text/plain; charset=utf-8'}});};
if(process.argv.includes('--heif-probe')){reset();reply.preview='heif';reply.name='authored.heic';fetcher=async()=>new Response(new Uint8Array([1,2,3]),{headers:{'Content-Type':'image/png'}});await m.namespace.openResourceFile({epoch:1},1,'owned','resource',23);const available=Boolean(find('预览'));if(available){await find('预览').click();assert.ok(fetchCalls[0][0].pathname.endsWith('/image'));assert.equal(find('保存文件').href,'./media/local-file');assert.equal(last().tag,'img');end();}console.log('HEIF_PREVIEW='+available);process.exit(0);}
reset();let ctx={epoch:1};await m.namespace.openResourceFile(ctx,1,'owned','resource',7);assert.equal(request.route,'resource-file');assert.deepEqual(JSON.parse(JSON.stringify(request.input)),{source:'owned',id:'resource',index:7});assert.equal(find('保存文件').href,'./media/local-file');assert.equal(find('保存文件').download,'说明.txt');await find('预览').click();assert.equal(last().tag,'pre');assert.equal(last().textContent,'<script>unsafe</script>');assert.equal(find('保存文件').href,'blob:owned','authorized bounded preview reused as current opaque-origin download');assert.equal(fetchCalls[0][0].href,'http://localhost/apps/shanhai/_session/scoped/media/local-file');end();
reset();reply.preview='';await m.namespace.openResourceFile(ctx,1,'owned','resource',8);assert.ok(!find('预览'));assert.ok(find('保存文件'));assert.equal(fetchCalls.length,0,'download uses streaming navigation, no full-file JS buffering');
reset();reply.preview='image';fetcher=async()=>new Response(new Uint8Array([1,2,3]),{headers:{'Content-Type':'image/png'}});await m.namespace.openResourceFile(ctx,1,'owned','resource',9);await find('预览').click();assert.equal(last().tag,'img');assert.equal(last().src,'blob:owned');end();assert.deepEqual(revoked,['blob:owned','blob:owned']);
reset();reply.preview='image';fetcher=async()=>new Response('<svg/>',{headers:{'Content-Type':'image/svg+xml'}});await m.namespace.openResourceFile(ctx,1,'owned','resource',9);await find('预览').click();assert.equal(last().className,'error');assert.equal(created.length,2,'SVG must never create image/document URL');end();
reset();let finish;fetcher=()=>new Promise(resolve=>finish=resolve);await m.namespace.openResourceFile(ctx,1,'owned','resource',7);const pending=find('预览').click();end();assert.equal(fetchCalls[0][1].signal.aborted,true);finish(new Response('late'));await pending;assert.ok(!flat(modal).some(n=>n.tag==='pre'),'cancelled preview cannot publish late body');
reset();let resolve;reply=()=>new Promise(r=>resolve=r);const opening=m.namespace.openResourceFile(ctx,1,'owned','resource',7);ctx.epoch=2;resolve({url:'./media/late',name:'late',size:1});await opening;assert.equal(modal,null,'retired page cannot reopen a modal');ctx.epoch=1;
for(const url of ['https://evil.test/file','/apps/other/file','./media/id?token=x','./media/../api/state']){reset();reply.url=url;await assert.rejects(m.namespace.openResourceFile(ctx,1,'owned','resource',7));assert.equal(modal,null);}
reset();fetcher=async()=>new Response(new Uint8Array((1<<20)+1),{headers:{'Content-Type':'text/plain'}});await m.namespace.openResourceFile(ctx,1,'owned','resource',7);await find('预览').click();assert.equal(last().className,'error');assert.match(last().textContent,/大小限制/);end();
reset();fetcher=async()=>new Response('',{status:403});await m.namespace.openResourceFile(ctx,1,'owned','resource',7);await find('预览').click();assert.match(last().textContent,/403/);end();
reset();reply.preview='heif';reply.name='authored.heic';fetcher=async()=>new Response(new Uint8Array([1,2,3]),{headers:{'Content-Type':'image/png'}});await m.namespace.openResourceFile(ctx,1,'owned','resource',23);await find('预览').click();assert.equal(fetchCalls[0][0].href,'http://localhost/apps/shanhai/_session/scoped/media/local-file/image');assert.equal(last().tag,'img');assert.equal(find('保存文件').href,'./media/local-file','converted PNG must not replace original HEIF download');assert.equal(find('保存文件').download,'authored.heic');end();assert.equal(revoked.at(-1),'blob:owned');
console.log('PASS actual resource-file module: scoped relative attachment/no buffering, textContent not HTML, raster-only blob/revoke, no SVG, cancel/stale, bounded streaming, permission error, HEIF converted subresource preserves original download');
