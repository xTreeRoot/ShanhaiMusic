/** 真实附件保存子模块的协商、父身份、取消、迟到响应和原生降级行为；不把请求当落盘。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import vm from 'node:vm';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {webcrypto} from 'node:crypto';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
const context=vm.createContext({URL,Uint8Array,Promise,Error,Map,Set});
const module=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web/attachment-save.mjs'),'utf8'),{context});
await module.link(()=>{throw Error('unexpected import')});await module.evaluate();
const create=module.namespace.createAttachmentSave;
const type=name=>'nas-app:download:'+name;
const clone=value=>JSON.parse(JSON.stringify(value));
function setup(){
 const posts=[],listeners=new Map(),timers=new Map();let sequence=0,throws=false;
 const parent={postMessage(data,origin){if(throws)throw Error('gone');posts.push({data:clone(data),origin})}};
 const view={parent,crypto:webcrypto,addEventListener:(name,fn)=>listeners.set(name,fn),removeEventListener:(name,fn)=>{if(listeners.get(name)===fn)listeners.delete(name)},setTimeout(fn){const id=++sequence;timers.set(id,fn);return id},clearTimeout:id=>timers.delete(id)};
 const save=create(view);const hello=posts[0].data;
 const receive=(data,{source=parent,origin='https://host.test'}={})=>listeners.get('message')?.({data,source,origin});
 const capability=(supported=true,options)=>receive({type:type('capabilities'),version:1,requestId:hello.requestId,supported},options);
 const result=(state,requestId=posts.filter(p=>p.data.type===type('request')).at(-1)?.data.requestId,options)=>receive({type:type('result'),version:1,requestId,state},options);
 const expire=()=>{const pending=[...timers.values()];timers.clear();for(const fn of pending)fn()};
 const anchor=()=>{const events=new Map(),attributes=new Map();return {events,attributes,addEventListener:(name,fn)=>events.set(name,fn),removeEventListener:(name,fn)=>{if(events.get(name)===fn)events.delete(name)},setAttribute:(name,value)=>attributes.set(name,value),removeAttribute:name=>attributes.delete(name),click(){const event={defaultPrevented:false,preventDefault(){this.defaultPrevented=true}};events.get('click')?.(event);return event}}};
 const bind=(options={})=>{const a=anchor(),errors=[];let current=true;const registration=save.bind(a,{path:'./media/owned/download',name:'自有文件.txt',size:62},{current:()=>current,onError:e=>errors.push(e.message),...options});return {a,errors,registration,retire(){current=false}}};
 return {save,posts,listeners,timers,view,parent,hello,receive,capability,result,expire,bind,setThrows(){throws=true}};
}
assert.equal(await create(undefined).ready,false);const standalone={};standalone.parent=standalone;assert.equal(await create(standalone).ready,false);
{
 const t=setup();assert.equal(t.posts[0].origin,'*');assert.match(t.hello.requestId,/^[a-f0-9]{32}$/);
 t.capability(true,{source:{}});t.capability(true,{origin:'null'});t.capability(true,{origin:'https://host.test/path'});
 t.receive({...t.hello,type:type('capabilities'),supported:true,extra:1});assert.equal(t.timers.size,1);
 t.capability();assert.equal(await t.save.ready,true);assert.equal(t.timers.size,0);
 const b=t.bind();assert.equal(b.a.click().defaultPrevented,true);assert.equal(b.a.attributes.get('aria-busy'),'true');const request=t.posts.at(-1);assert.equal(request.origin,'https://host.test');assert.deepEqual(Object.keys(request.data),['type','version','requestId','path','name','size']);
 b.a.click();assert.equal(t.posts.filter(p=>p.data.type===type('request')).length,1);
 t.result('requested',undefined,{origin:'https://other.test'});t.result('saved');assert.equal(b.a.attributes.get('aria-busy'),'true');
 t.result('requested');assert.equal(b.a.attributes.has('aria-busy'),false);assert.deepEqual(b.errors,[]);t.result('rejected');assert.deepEqual(b.errors,[],'late result ignored');
 b.a.click();t.result('rejected');assert.deepEqual(b.errors,['保存请求已拒绝']);b.a.click();t.result('canceled');assert.equal(b.errors.length,1);
 b.a.click();b.registration.destroy();assert.equal(t.posts.at(-1).data.type,type('cancel'));assert.equal(b.a.events.size,0);t.result('rejected');assert.equal(b.errors.length,1);t.save.destroy();assert.equal(t.listeners.size,0);assert.equal(t.timers.size,0);
}
{
 const t=setup();t.expire();assert.equal(await t.save.ready,false);t.capability();assert.equal(t.bind().a.click().defaultPrevented,false,'old host retains native download link');t.save.destroy();
}
{
 const t=setup();t.capability(false);assert.equal(await t.save.ready,false);assert.equal(t.bind().a.click().defaultPrevented,false);t.save.destroy();
}
{
 const t=setup();t.capability();await t.save.ready;const b=t.bind();b.a.click();t.expire();assert.equal(t.posts.at(-1).data.type,type('cancel'));assert.deepEqual(b.errors,['保存请求未响应']);t.result('requested');assert.equal(b.errors.length,1);
 b.a.click();t.listeners.get('pagehide')();assert.equal(b.a.attributes.size,0);assert.equal(t.posts.at(-1).data.type,type('cancel'));b.a.click();t.result('requested');assert.equal(b.errors.length,1,'pagehide cancellation does not break future bfcache clicks');b.retire();assert.equal(b.a.click().defaultPrevented,true);t.save.destroy();
}
{
 const t=setup();t.capability();await t.save.ready;const b=t.bind();t.setThrows();b.a.click();assert.deepEqual(b.errors,['保存请求无法发送']);assert.equal(b.a.attributes.size,0);t.save.destroy();assert.equal(b.a.events.size,0);
}
{
 const t=setup();for(const path of ['./media/owned/download\n','./media/../download','./media/owned/download?x=1','https://evil.test/media/id/download','./media/'+ 'x'.repeat(129)+'/download'])assert.throws(()=>t.save.bind({}, {path,name:'x',size:1}));
 t.save.destroy();assert.equal(await t.save.ready,false);
}
console.log('PASS actual attachment child: authenticated parent/origin handshake, native fallback, exact request/result, requested-not-saved, duplicate/cancel/reject/timeout/late, bfcache, destroy, stale state, malicious paths');
