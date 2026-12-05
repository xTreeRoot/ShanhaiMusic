/** 本地授权 PDF 的分页画布阅读；不运行文档脚本、不创建注释 HTML、不访问文件中的网址。 */
import './vendor/pdfjs/pdf.worker.min.mjs';
import {getDocument,GlobalWorkerOptions,AnnotationMode,PasswordResponses} from './vendor/pdfjs/pdf.min.mjs';
import {el,button} from './api.mjs';

// 官方 worker 入口注册 main-thread handler，复用其受支持的回退通道；
// opaque iframe 不新开跨源 Worker，也不要求放宽宿主 CSP/wasm/字体权限。
GlobalWorkerOptions.workerSrc=new URL('./vendor/pdfjs/pdf.worker.min.mjs',import.meta.url).href;
const asset=directory=>new URL('./vendor/pdfjs/'+directory+'/',import.meta.url).href;
const maxPixels=16*1024*1024,maxDimension=8192,maxPages=2000;
export const createPDFReader=(target,bytes,current=()=>true)=>{
 const root=el('section','pdf-reader'),tools=el('div','pdf-tools'),paper=el('div','pdf-paper'),status=el('div','pdf-status'),pageInput=el('input'),total=el('span'),zoom=el('select');
 root.setAttribute('aria-label','PDF阅读');paper.tabIndex=0;paper.setAttribute('aria-label','PDF页面');paper.setAttribute('role','region');
 pageInput.type='number';pageInput.min='1';pageInput.value='1';pageInput.setAttribute('aria-label','PDF页码');
 zoom.setAttribute('aria-label','PDF缩放');for(const [value,label]of [['fit','适合宽度'],['1','100%'],['1.5','150%'],['2','200%']]){const n=el('option','',label);n.value=value;zoom.append(n);}zoom.value='fit';
 let documentPDF,loading,renderTask,dead=false,sequence=0,number=1,shownPage,resize,width=0;
 const live=()=>!dead&&current();
 const prev=button('上一页',()=>show(number-1)),next=button('下一页',()=>show(number+1));
 const controls=()=>{prev.disabled=!documentPDF||number<=1;next.disabled=!documentPDF||number>=documentPDF.numPages;pageInput.disabled=zoom.disabled=!documentPDF;pageInput.value=String(number);};
 const show=async wanted=>{
  if(!live()||!documentPDF)return;
  if(!Number.isSafeInteger(wanted)||wanted<1||wanted>documentPDF.numPages){pageInput.value=String(number);return;}
  number=wanted;const epoch=++sequence;renderTask?.cancel();renderTask=undefined;controls();status.textContent='';
  let page,job;
  try{
   page=await documentPDF.getPage(number);if(!live()||epoch!==sequence)return;
   const natural=page.getViewport({scale:1}),available=Math.max(180,paper.clientWidth||target.clientWidth||480);
   width=available;
   const scale=zoom.value==='fit'?Math.min(3,available/natural.width):Number(zoom.value);
   const viewport=page.getViewport({scale}),dpr=Math.min(2,Math.max(1,window.devicePixelRatio||1));
   if(![viewport.width,viewport.height].every(n=>Number.isFinite(n)&&n>0)||viewport.width*dpr>maxDimension||viewport.height*dpr>maxDimension||viewport.width*viewport.height*dpr*dpr>maxPixels)throw Error('PDF页面尺寸超过限制');
   const canvas=el('canvas');canvas.width=Math.ceil(viewport.width*dpr);canvas.height=Math.ceil(viewport.height*dpr);canvas.style.width=viewport.width+'px';canvas.style.height=viewport.height+'px';canvas.setAttribute('role','img');canvas.setAttribute('aria-label','PDF第'+number+'页');
   // 每个任务使用独立画布，取消后的旧任务不能再画到新页。
   job=page.render({canvas,viewport,transform:dpr===1?null:[dpr,0,0,dpr,0,0],annotationMode:AnnotationMode.DISABLE});renderTask=job;await job.promise;
   const text=await page.getTextContent();if(!live()||epoch!==sequence)return;
   const readable=el('article','visually-hidden',(text.items||[]).filter(item=>typeof item.str==='string').map(item=>item.str).join(' '));readable.setAttribute('aria-label','PDF第'+number+'页文本');
   paper.replaceChildren(canvas,readable);paper.scrollTop=0;paper.scrollLeft=0;
   if(shownPage&&shownPage!==page)shownPage.cleanup();shownPage=page;
   root.setAttribute('data-page',String(number));root.setAttribute('data-scale',String(scale));total.textContent='/ '+documentPDF.numPages;
  }catch(error){if(live()&&epoch===sequence&&error.name!=='RenderingCancelledException')status.replaceChildren(el('div','error',error.message||'PDF读取失败'));}
  finally{if(renderTask===job)renderTask=undefined;if(page&&page!==shownPage)page.cleanup();}
 };
 tools.append(prev,pageInput,total,next,zoom);root.append(tools,status,paper);target.replaceChildren(root);controls();
 pageInput.addEventListener('change',()=>{void show(Number(pageInput.value));});pageInput.addEventListener('keydown',event=>{if(event.key==='Enter'){event.preventDefault();void show(Number(pageInput.value));}});
 zoom.addEventListener('change',()=>{void show(number);});paper.addEventListener('keydown',event=>{if(event.altKey||event.ctrlKey||event.metaKey)return;if(['ArrowRight','PageDown','ArrowLeft','PageUp'].includes(event.key)){event.preventDefault();void show(number+(['ArrowRight','PageDown'].includes(event.key)?1:-1));}});
 const ready=(async()=>{
  loading=getDocument({data:bytes,cMapUrl:asset('cmaps'),cMapPacked:true,standardFontDataUrl:asset('standard_fonts'),wasmUrl:asset('wasm'),useWorkerFetch:false,useWasm:false,disableFontFace:true,useSystemFonts:false,enableXfa:false,disableWorkerRendering:true,maxImageSize:maxPixels,canvasMaxAreaInBytes:maxPixels*4,stopAtErrors:true});
  loading.onPassword=(update,reason)=>{
   if(!live())return;const form=el('form','pdf-password'),field=el('input'),message=el('div','error',reason===PasswordResponses.INCORRECT_PASSWORD?'PDF密码不正确':'');field.type='password';field.autocomplete='off';field.setAttribute('aria-label','PDF密码');
   const unlock=button('解锁',()=>{const password=field.value;field.value='';if(live())update(password);});form.append(message,field,unlock);form.addEventListener('submit',event=>{event.preventDefault();const password=field.value;field.value='';if(live())update(password);});status.replaceChildren(form);field.focus();
  };
  documentPDF=await loading.promise;if(!live()){if(!dead)await loading.destroy();return;}
  if(!Number.isSafeInteger(documentPDF.numPages)||documentPDF.numPages<1||documentPDF.numPages>maxPages)throw Error('PDF页数超过限制');
  pageInput.max=String(documentPDF.numPages);controls();await show(1);
  if(typeof ResizeObserver==='function'){resize=new ResizeObserver(()=>{if(live()&&zoom.value==='fit'&&Math.abs((paper.clientWidth||480)-width)>1)void show(number);});resize.observe(paper);}
 })();
 const destroy=()=>{if(dead)return;dead=true;sequence++;resize?.disconnect();renderTask?.cancel();void Promise.resolve(loading?.destroy()).catch(()=>{});shownPage?.cleanup();paper.replaceChildren();};
 return{ready,destroy};
};
