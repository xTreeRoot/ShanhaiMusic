/** 授权 EPUB 的安全结构阅读；只创建固定标签，图片走同一文件能力，位置不含书文或账号。 */
import {el,button} from './api.mjs';
const allowed=new Set(['p','div','section','article','aside','h1','h2','h3','h4','h5','h6','ul','ol','li','dl','dt','dd','blockquote','pre','code','em','strong','b','i','u','s','small','sup','sub','br','hr','table','thead','tbody','tfoot','tr','th','td','caption','span','figure','figcaption','ruby','rt','rp']);
export const createEPUBReader=(target,base,{current=()=>true,positions=[],onPosition=()=>{}}={})=>{
 if(!/^\.\/media\/[A-Za-z0-9_-]+\/epub$/.test(base))throw Error('EPUB入口无效');
 const root=el('section','epub-reader'),tools=el('div','epub-tools'),chapterSelect=el('select'),paper=el('article','epub-paper'),status=el('div','epub-status'),font=el('span');
 root.setAttribute('aria-label','EPUB阅读');chapterSelect.setAttribute('aria-label','EPUB章节');paper.tabIndex=0;paper.setAttribute('role','region');paper.setAttribute('aria-label','EPUB正文');font.setAttribute('aria-label','EPUB字号');
 const lifetime=new AbortController();let request,meta,index=0,fontSize=20,ratio=0,dead=false,sequence=0,timer;
 const live=()=>!dead&&current();
 const json=async(suffix,signal)=>{const response=await fetch(new URL(base+suffix,document.baseURI),{credentials:'same-origin',signal});const data=await response.json();if(!response.ok)throw Error(data.error||'EPUB读取失败（'+response.status+'）');return data;};
 const step=direction=>{if(!meta)return;let next=index+direction;while(next>=0&&next<meta.chapters.length&&meta.chapters[next].linear===false)next+=direction;if(next>=0&&next<meta.chapters.length)void show(next);};
 const prev=button('上一章',()=>step(-1)),next=button('下一章',()=>step(1));
 const capture=()=>{const distance=paper.scrollHeight-paper.clientHeight;if(distance>0)ratio=Math.max(0,Math.min(1,paper.scrollTop/distance));};
 const save=()=>{if(meta&&live())onPosition({fingerprint:meta.fingerprint,chapter:index,ratio,fontSize});};
 const controls=()=>{let a=index-1,b=index+1;while(a>=0&&meta.chapters[a].linear===false)a--;while(b<meta.chapters.length&&meta.chapters[b].linear===false)b++;prev.disabled=a<0;next.disabled=b>=meta.chapters.length;chapterSelect.value=String(index);font.textContent=String(fontSize);paper.style.fontSize=fontSize+'px';};
 const drawNodes=(nodes,host,go)=>{
  let count=0;
  const append=(node,parent,depth)=>{
   if(++count>30000||depth>64||!node||typeof node!=='object')throw Error('EPUB章节结构超过限制');
   if(!node.tag){if(typeof node.text!=='string')throw Error('EPUB文本无效');parent.append(el('span','',node.text));return;}
   let n;
   if(node.tag==='img'){
    if(!Number.isSafeInteger(node.image)||node.image<0||node.image>4096)throw Error('EPUB图片入口无效');n=el('img');n.src=base+'/image/'+node.image;n.alt=typeof node.alt==='string'?node.alt:'';n.loading='lazy';n.referrerPolicy='no-referrer';n.addEventListener('load',()=>{if(live()&&go===sequence)paper.scrollTop=ratio*Math.max(0,paper.scrollHeight-paper.clientHeight);});n.addEventListener('error',()=>{if(live()&&go===sequence){const fallback=el('span','error',n.alt||'图片无法读取');n.replaceWith?.(fallback);}});
   }else if(node.tag==='a'){
    if(!Number.isSafeInteger(node.chapter)||node.chapter<0||node.chapter>=meta.chapters.length)throw Error('EPUB章节链接无效');n=button('',()=>show(node.chapter,0,typeof node.fragment==='string'?node.fragment:''),'epub-link');
   }else {if(!allowed.has(node.tag))throw Error('EPUB包含不支持的标签');n=el(node.tag);}
   if(typeof node.id==='string'&&node.id.length<=256)n.setAttribute('data-epub-id',node.id);
   if(['rtl','ltr','auto'].includes(node.dir))n.dir=node.dir;
   parent.append(n);for(const child of node.children||[])append(child,n,depth+1);
   if(typeof node.text==='string')n.append(el('span','',node.text));
  };
  for(const node of nodes)append(node,host,0);
 };
 const show=async(wanted,position=0,fragment='')=>{
  if(!live()||!meta||!Number.isSafeInteger(wanted)||wanted<0||wanted>=meta.chapters.length)return;
  if(root.getAttribute('data-chapter')!==null){capture();save();}
  request?.abort();request=new AbortController();const go=++sequence;status.replaceChildren();paper.setAttribute('aria-busy','true');
  try{
   const data=await json('/chapter/'+wanted,request.signal);if(!live()||go!==sequence)return;
   if(data.index!==wanted||!Array.isArray(data.nodes))throw Error('EPUB章节响应无效');
   const body=el('div','epub-body');drawNodes(data.nodes,body,go);index=wanted;ratio=Math.max(0,Math.min(1,position));paper.replaceChildren(body);
   if(typeof data.title==='string'&&data.title.trim()){chapterSelect.children[index].textContent=data.title;}
   controls();paper.scrollTop=ratio*Math.max(0,paper.scrollHeight-paper.clientHeight);
   if(fragment){const marker=[...paper.querySelectorAll('[data-epub-id]')].find(n=>n.getAttribute('data-epub-id')===fragment);marker?.scrollIntoView({block:'start'});capture();}
   root.setAttribute('data-chapter',String(index));save();
  }catch(error){if(live()&&go===sequence&&error.name!=='AbortError'){controls();status.replaceChildren(el('div','error',error.message));}}
  finally{if(live()&&go===sequence)paper.setAttribute('aria-busy','false');}
 };
 chapterSelect.addEventListener('change',()=>{void show(Number(chapterSelect.value));});
 const changeFont=delta=>{if(!meta)return;capture();fontSize=Math.max(14,Math.min(32,fontSize+delta));controls();paper.scrollTop=ratio*Math.max(0,paper.scrollHeight-paper.clientHeight);save();};
 tools.append(prev,chapterSelect,next,button('A−',()=>changeFont(-2)),font,button('A+',()=>changeFont(2)));root.append(tools,status,paper);target.replaceChildren(root);prev.disabled=next.disabled=chapterSelect.disabled=true;
 paper.addEventListener('scroll',()=>{if(!meta||!live()||paper.getAttribute('aria-busy')==='true')return;capture();clearTimeout(timer);timer=setTimeout(save,200);});
 paper.addEventListener('keydown',event=>{if(event.altKey||event.ctrlKey||event.metaKey)return;if(event.key==='ArrowLeft'||event.key==='ArrowRight'){event.preventDefault();const direction=event.key==='ArrowRight'?1:-1;step(meta?.direction==='rtl'?-direction:direction);}});
 const ready=(async()=>{
  meta=await json('',lifetime.signal);if(!live())return;
  if(!/^[0-9a-f]{64}$/.test(meta.fingerprint)||!Array.isArray(meta.chapters)||!meta.chapters.length||meta.chapters.length>4096)throw Error('EPUB目录无效');
  if(meta.direction==='rtl')paper.dir='rtl';
  meta.chapters.forEach((c,n)=>{const option=el('option','',typeof c.title==='string'?c.title:String(n+1));option.value=String(n);chapterSelect.append(option);});chapterSelect.disabled=false;
  const saved=positions.find(p=>p?.fingerprint===meta.fingerprint&&Number.isSafeInteger(p.chapter)&&p.chapter>=0&&p.chapter<meta.chapters.length&&Number.isFinite(p.ratio)&&p.ratio>=0&&p.ratio<=1&&Number.isSafeInteger(p.fontSize)&&p.fontSize>=14&&p.fontSize<=32);
  fontSize=saved?.fontSize||20;index=saved?.chapter??Math.max(0,meta.chapters.findIndex(c=>c.linear!==false));controls();await show(index,saved?.ratio||0);
 })();
 return{ready,destroy(){if(dead)return;clearTimeout(timer);if(meta&&root.getAttribute('data-chapter')!==null){capture();save();}dead=true;sequence++;lifetime.abort();request?.abort();paper.replaceChildren();}};
};
