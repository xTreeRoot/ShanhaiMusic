/** 实际PDF阅读控制器的分页/缩放/取消/密码/边界回归；解析与画面另由官方引擎IAB实测。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import {fileURLToPath} from 'node:url';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
class Node{
 constructor(tag='',className='',textContent=''){Object.assign(this,{tag,className,textContent,children:[],style:{},listeners:{},clientWidth:400,value:'',disabled:false});}
 append(...n){this.children.push(...n);}replaceChildren(...n){this.children=n;}setAttribute(k,v){this[k]=v;}focus(){}addEventListener(e,f){this.listeners[e]=f;}async fire(e,event={}){return this.listeners[e]?.({preventDefault(){},...event});}
}
const flat=n=>[n,...n.children.flatMap(flat)],el=(...a)=>new Node(...a);
let factory,loading,doc,getPage,options,rendered=[],cleaned=[],passwordCallback,destroyed=0;
const jobs=[];
const page=number=>({cleanup:()=>cleaned.push(number),getViewport:({scale})=>({width:200*scale,height:300*scale}),getTextContent:async()=>({items:[{str:'Authored page '+number}]}),render:args=>{rendered.push({number,args});const job={promise:Promise.resolve(),cancel(){this.cancelled=true;}};jobs.push(job);return job;}});
const api={el,button:(label,action)=>{const n=el('button','',label);n.click=action;return n;}};
const lib={GlobalWorkerOptions:{},AnnotationMode:{DISABLE:0},PasswordResponses:{INCORRECT_PASSWORD:2},getDocument:input=>{if(factory)return factory(input);options=input;loading={promise:Promise.resolve(doc),destroy:async()=>{destroyed++;}};return loading;}};
const context=vm.createContext({URL,Uint8Array,window:{devicePixelRatio:1},console});
const makeModule=values=>new vm.SyntheticModule(Object.keys(values),function(){for(const[k,v]of Object.entries(values))this.setExport(k,v);},{context});
const file=path.join(root,'internal/nas/web/pdf-reader.mjs');
if(process.argv.includes('--probe')&&!await fs.stat(file).catch(()=>null)){console.log('PDF_READER=false');process.exit(0);}
const m=new vm.SourceTextModule(await fs.readFile(file,'utf8'),{context,initializeImportMeta:meta=>meta.url='https://app.test/apps/shanhai/_session/owned/pdf-reader.mjs'});
await m.link(spec=>spec==='./api.mjs'?makeModule(api):spec.endsWith('pdf.worker.min.mjs')?makeModule({}):makeModule(lib));await m.evaluate();
const tick=async()=>{for(let i=0;i<30;i++)await Promise.resolve();};
const reset=()=>{factory=null;doc={numPages:2,getPage:async n=>getPage?getPage(n):page(n)};getPage=null;rendered=[];cleaned=[];destroyed=0;};
reset();let target=el('main'),active=true,r=m.namespace.createPDFReader(target,new Uint8Array([1,2]),()=>active);await r.ready;
if(process.argv.includes('--probe'))console.log('PDF_READER='+flat(target).some(n=>n.tag==='canvas'));
else{
 assert.equal(rendered[0].number,1);assert.equal(options.data.byteLength,2);assert.equal(options.useWasm,false);assert.equal(options.enableXfa,false);assert.equal(options.disableFontFace,true);assert.equal(options.useWorkerFetch,false);assert.ok(options.standardFontDataUrl.startsWith('https://app.test/apps/shanhai/_session/owned/'));assert.equal(rendered[0].args.annotationMode,0);assert.ok(flat(target).some(n=>n.tag==='article'&&n.textContent==='Authored page 1'));
 const find=label=>flat(target).find(n=>n['aria-label']===label||n.textContent===label),next=find('下一页'),prev=find('上一页');assert.equal(prev.disabled,true);await next.click();assert.equal(rendered.at(-1).number,2);assert.equal(next.disabled,true);
 const input=find('PDF页码');input.value='999';await input.fire('change');assert.equal(input.value,'2');
 const zoom=find('PDF缩放');zoom.value='1.5';await zoom.fire('change');await tick();assert.equal(rendered.at(-1).args.viewport.width,300);assert.ok(flat(target).some(n=>n.tag==='canvas'&&n.width===300));
 await find('PDF页面').fire('keydown',{key:'ArrowLeft'});await tick();assert.equal(rendered.at(-1).number,1);
 r.destroy();r.destroy();assert.equal(destroyed,1);assert.ok(jobs.at(-1).cancelled||flat(target).find(n=>n.className==='pdf-paper').children.length===0);
 reset();target=el();let late;getPage=()=>new Promise(resolve=>late=resolve);r=m.namespace.createPDFReader(target,new Uint8Array([1]));await tick();r.destroy();late(page(1));await r.ready;assert.ok(!flat(target).some(n=>n.tag==='canvas'),'destroyed pending document cannot publish');
 reset();target=el();getPage=async()=>({...page(1),getViewport:()=>({width:100000,height:100000})});r=m.namespace.createPDFReader(target,new Uint8Array([1]));await r.ready;assert.equal(rendered.length,0,'huge canvas never allocated');assert.ok(flat(target).some(n=>n.className==='error'));r.destroy();
 reset();doc.numPages=2001;target=el();r=m.namespace.createPDFReader(target,new Uint8Array([1]));await assert.rejects(r.ready,/页数/);r.destroy();
 reset();target=el();let release;factory=input=>{options=input;loading={promise:new Promise(resolve=>release=resolve),destroy:async()=>destroyed++};return loading;};r=m.namespace.createPDFReader(target,new Uint8Array([1]));let password;loading.onPassword(value=>password=value,2);const field=flat(target).find(n=>n['aria-label']==='PDF密码');field.value='owned-test-only';await flat(target).find(n=>n.textContent==='解锁').click();assert.equal(password,'owned-test-only');assert.equal(field.value,'');release(doc);await r.ready;r.destroy();
 console.log('PASS actual PDF controller: first/next/prev/page bounds/zoom/keyboard/text, no document script/annotation HTML, fixed scoped assets, cancel/late, canvas/page limits, password memory-only/cleared');
}
