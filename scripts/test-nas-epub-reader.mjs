/** 实际 EPUB 阅读器的章节、内链、字号、位置、取消和安全结构行为回归；不读取用户图书。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import {fileURLToPath} from 'node:url';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
const file=path.join(root,'internal/nas/web/epub-reader.mjs');
if(process.argv.includes('--probe')&&!await fs.stat(file).catch(()=>null)){console.log('EPUB_READER=false');process.exit(0);}
class Node{
 constructor(tag='',className='',textContent=''){Object.assign(this,{tag,className,textContent,children:[],style:{},listeners:{},attrs:{},scrollTop:0,scrollHeight:1600,clientHeight:400});}
 append(...nodes){this.children.push(...nodes);}replaceChildren(...nodes){this.children=nodes;}setAttribute(k,v){this.attrs[k]=String(v);}getAttribute(k){return this.attrs[k]??null;}
 addEventListener(k,f){this.listeners[k]=f;}async fire(k,value={}){return this.listeners[k]?.({preventDefault(){},...value});}
 querySelectorAll(selector){return flat(this).filter(n=>selector==='[data-epub-id]'&&n.attrs['data-epub-id']);}
 scrollIntoView(){this.scrolled=true;}
}
const flat=node=>[node,...node.children.flatMap(flat)],el=(...args)=>new Node(...args);
let fetcher,calls,saved,meta,chapter,active;
const context=vm.createContext({console,URL,AbortController,setTimeout,clearTimeout,document:{baseURI:'http://localhost/apps/shanhai/_session/owned/'},fetch:async(url,options)=>{calls.push({url:url.href,options});return fetcher(url,options);}});
const api={el,button:(label,action,className='')=>{const n=el('button',className,label);n.click=action;return n;}};
const m=new vm.SourceTextModule(await fs.readFile(file,'utf8'),{context});await m.link(()=>new vm.SyntheticModule(Object.keys(api),function(){for(const[k,v]of Object.entries(api))this.setExport(k,v);},{context}));await m.evaluate();
const tick=async()=>{for(let n=0;n<40;n++)await Promise.resolve();};
const reset=()=>{active=true;calls=[];saved=[];meta={fingerprint:'a'.repeat(64),chapters:[{title:'海岸',linear:true},{title:'附注',linear:false},{title:'山路',linear:true}]};chapter=i=>({index:i,title:meta.chapters[i].title,nodes:[{tag:'h1',id:'ridge',children:[{text:'正文'+i}]},{tag:'p',children:[{text:'<script>text only</script>'}]},{tag:'a',chapter:2,fragment:'ridge',children:[{text:'内链'}]},{tag:'img',image:0,alt:'自有插画'}]});fetcher=async url=>{const match=url.pathname.match(/\/chapter\/(\d+)$/);return new Response(JSON.stringify(match?chapter(Number(match[1])):meta));};};
let target,r;
const start=options=>{target=el('main');r=m.namespace.createEPUBReader(target,'./media/owned-file/epub',{current:()=>active,onPosition:value=>saved.push(JSON.parse(JSON.stringify(value))),...options});return r.ready;};
const find=label=>flat(target).find(n=>n.getAttribute('aria-label')===label||n.textContent===label);
reset();await start();
if(process.argv.includes('--probe')){console.log('EPUB_READER='+flat(target).some(n=>n.textContent==='正文0'));r.destroy();}
else{
 assert.equal(find('EPUB阅读').getAttribute('data-chapter'),'0');assert.ok(find('<script>text only</script>'));assert.equal(find('上一章').disabled,true);assert.equal(find('下一章').disabled,false);assert.ok(calls.every(c=>c.url.startsWith('http://localhost/apps/shanhai/_session/owned/media/owned-file/epub')));assert.equal(find('EPUB正文').getAttribute('aria-busy'),'false');
 const image=flat(target).find(n=>n.tag==='img');assert.equal(image.src,'./media/owned-file/epub/image/0');assert.equal(image.referrerPolicy,'no-referrer');assert.equal(flat(target).filter(n=>n.tag==='script').length,0);
 await find('下一章').click();await tick();assert.equal(find('EPUB阅读').getAttribute('data-chapter'),'2','linear reading skips note');assert.equal(find('下一章').disabled,true);
 await find('上一章').click();await tick();assert.equal(find('EPUB阅读').getAttribute('data-chapter'),'0');
 const link=flat(target).find(n=>n.className==='epub-link');await link.click();assert.equal(find('EPUB阅读').getAttribute('data-chapter'),'2');assert.equal(find('正文2')?.textContent,'正文2');assert.ok(flat(target).some(n=>n.scrolled));
 const select=find('EPUB章节');select.value='1';await select.fire('change');await tick();assert.equal(find('EPUB阅读').getAttribute('data-chapter'),'1','nonlinear content remains selectable');
 await find('EPUB正文').fire('keydown',{key:'ArrowRight'});await tick();assert.equal(find('EPUB阅读').getAttribute('data-chapter'),'2');
 const paper=find('EPUB正文');paper.scrollTop=600;await paper.fire('scroll');await find('A+').click();assert.equal(find('EPUB字号').textContent,'22');assert.equal(saved.at(-1).ratio,0.5);assert.equal(saved.at(-1).chapter,2);
 for(let i=0;i<10;i++)await find('A+').click();assert.equal(saved.at(-1).fontSize,32);for(let i=0;i<20;i++)await find('A−').click();assert.equal(saved.at(-1).fontSize,14);r.destroy();r.destroy();assert.equal(paper.children.length,0);
 const position={fingerprint:meta.fingerprint,chapter:2,ratio:0.5,fontSize:24};reset();await start({positions:[position]});assert.equal(find('EPUB阅读').getAttribute('data-chapter'),'2');assert.equal(find('EPUB正文').scrollTop,600);assert.equal(find('EPUB正文').style.fontSize,'24px');r.destroy();
 reset();meta.direction='rtl';await start();await find('EPUB正文').fire('keydown',{key:'ArrowLeft'});await tick();assert.equal(find('EPUB阅读').getAttribute('data-chapter'),'2');assert.equal(find('EPUB正文').dir,'rtl');r.destroy();
 reset();await start({positions:[{...position,fingerprint:'b'.repeat(64)}]});assert.equal(find('EPUB阅读').getAttribute('data-chapter'),'0');r.destroy();
 reset();await start();let release;fetcher=async()=>new Promise(resolve=>release=resolve);await find('下一章').click();await tick();const pending=calls.at(-1);r.destroy();assert.equal(pending.options.signal.aborted,true);release(new Response(JSON.stringify(chapter(2))));await tick();assert.equal(find('EPUB正文').children.length,0,'closed chapter cannot publish late content');
 reset();await start();active=false;const before=saved.length;r.destroy();assert.equal(saved.length,before,'retired context never writes progress');
 reset();await start();fetcher=async()=>new Response(JSON.stringify({error:'source changed'}),{status:403});await find('下一章').click();await tick();assert.equal(find('EPUB阅读').getAttribute('data-chapter'),'0');assert.equal(find('EPUB正文').getAttribute('aria-busy'),'false');assert.ok(find('source changed'));r.destroy();
 reset();chapter=i=>({index:i,nodes:[{tag:'iframe',children:[]}]});await start();assert.ok(flat(target).some(n=>n.className==='error'));assert.ok(!flat(target).some(n=>n.tag==='iframe'));r.destroy();
 reset();meta.fingerprint='invalid';await assert.rejects(start(),/目录无效/);r.destroy();
 reset();let releaseMeta;fetcher=async()=>new Promise(resolve=>releaseMeta=resolve);const loading=start();r.destroy();releaseMeta(new Response(JSON.stringify(meta)));await loading;assert.equal(find('EPUB正文').children.length,0);
 for(const value of ['/media/owned/epub','./media/../api/epub','https://other.test/epub','./media/id/epub?token=x'])assert.throws(()=>m.namespace.createEPUBReader(el(),value),/入口无效/);
 console.log('PASS actual EPUB controller: scoped IR/text/raster/internal links, linear+selected chapters, keyboard/RTL, font bounds, restore/scroll/close save, stale/no-save, cancel/late, permission errors and invalid metadata/structure/URL');
}
