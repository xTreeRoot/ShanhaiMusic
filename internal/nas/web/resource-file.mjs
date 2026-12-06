/** 仅取回后端核准的插件下载文件；文本、位图、PDF与EPUB有界阅读，其余只作为附件。 */
import {requestApi,el,button,showModal,onModalEnd,stateApi,toast} from './api.mjs';
import {createAttachmentSave} from './attachment-save.mjs';
const attachmentSave=createAttachmentSave();

export const openResourceFile = async (ctx,epoch,source,id,index) => {
 const file=await requestApi('resource-file',{source,id,index});
 await attachmentSave.ready;
 if(ctx.epoch!==epoch)return;
 if(typeof file.url!=='string'||/[\r\n]/.test(file.url)||!/^\.\/media\/[A-Za-z0-9_-]{1,128}$/.test(file.url)||!Number.isSafeInteger(file.size)||file.size<0)throw Error('文件入口无效');
 const panel=el('section','resource-file-dialog'),actions=el('div','resource-actions'),content=el('div','resource-preview');
 panel.append(el('h2','',file.name),actions,content);
 const save=el('a','button','保存文件');save.href=file.url+'/download';save.download=file.name;save.referrerPolicy='no-referrer';actions.append(save);
 let ended=false,objectURL,controller,pdf,epub;
 const current=()=>!ended&&ctx.epoch===epoch;
 const delegated=attachmentSave.bind(save,{path:file.url+'/download',name:file.name,size:file.size},{current,onError:error=>{if(current())toast(error.message);}});
 const preview=async()=>{
  if(!current()||controller)return;
  controller=new AbortController();view.disabled=true;pdf?.destroy();pdf=undefined;epub?.destroy();epub=undefined;content.replaceChildren();
  try {
   if(file.preview==='epub'){
    const {createEPUBReader}=await import('./epub-reader.mjs');if(!current())return;let positions=[];try{const value=JSON.parse(ctx.state?.settings?.epubPositions||'[]');if(Array.isArray(value))positions=value.slice(0,16);}catch{}
    let writes=Promise.resolve();epub=createEPUBReader(content,file.url+'/epub',{current,positions,onPosition:value=>{const entries=[value,...positions.filter(p=>p?.fingerprint!==value.fingerprint)].slice(0,16);positions=entries;const json=JSON.stringify(entries);if(ctx.state?.settings)ctx.state.settings.epubPositions=json;writes=writes.catch(()=>{}).then(()=>stateApi({operation:'settings',settings:{epubPositions:json}},{keepalive:true}));void writes.catch(error=>toast('阅读位置未保存：'+error.message));}});await epub.ready;return;
   }
   const response=await fetch(new URL(file.url+(file.preview==='heif'?'/image':''),document.baseURI),{credentials:'same-origin',signal:controller.signal});
   if(!response.ok)throw Error('读取文件失败（'+response.status+'）');
   const limit=['pdf','heif'].includes(file.preview)?32<<20:file.preview==='text'?1<<20:16<<20;
   if(file.size>limit)throw Error('文件超过预览大小限制');
   const chunks=[];let count=0;const reader=response.body.getReader();
   try{while(true){const {value,done}=await reader.read();if(done)break;count+=value.byteLength;if(count>limit)throw Error('文件超过预览大小限制');chunks.push(value);}}
   finally{await reader.cancel().catch(()=>{});reader.releaseLock();}
   if(!current())return;
   const blob=new Blob(chunks,{type:response.headers.get('content-type')||'application/octet-stream'});
   if(objectURL){URL.revokeObjectURL(objectURL);objectURL=undefined;}
   if(file.preview==='pdf'){const {createPDFReader}=await import('./pdf-reader.mjs');const bytes=new Uint8Array(await blob.arrayBuffer());if(!current())return;pdf=createPDFReader(content,bytes,current);await pdf.ready;}
   else if(file.preview==='text'){const text=await blob.text();if(!current())return;content.append(el('pre','',text));}
   else {
    if(!['image/png','image/jpeg','image/gif','image/webp'].includes(blob.type))throw Error('不支持预览此文件类型');
    objectURL=URL.createObjectURL(blob);const image=el('img');image.alt=file.name;image.src=objectURL;
    image.addEventListener('error',()=>{if(current())content.replaceChildren(el('div','error','图片无法解码'));});content.append(image);
   }
  }catch(error){pdf?.destroy();pdf=undefined;epub?.destroy();epub=undefined;if(current()&&error.name!=='AbortError')content.replaceChildren(el('div','error',error.message));}
  finally{controller=undefined;if(current())view.disabled=false;}
 };
 const view=button('预览',preview);
 if(['text','image','pdf','epub','heif'].includes(file.preview))actions.append(view);
 showModal(panel);
 onModalEnd(()=>{delegated.destroy();epub?.destroy();ended=true;controller?.abort();pdf?.destroy();if(objectURL)URL.revokeObjectURL(objectURL);});
};
