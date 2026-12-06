/** 嵌入式附件保存：只向当前父窗口委托既有附件能力，不传账号、grant、URL或文件字节。 */
const types={hello:'nas-app:download:hello',capabilities:'nas-app:download:capabilities',request:'nas-app:download:request',cancel:'nas-app:download:cancel',result:'nas-app:download:result'};
const exact=(value,keys)=>value&&typeof value==='object'&&!Array.isArray(value)&&Object.keys(value).length===keys.length&&keys.every(key=>Object.hasOwn(value,key));
const originAllowed=value=>{try{const u=new URL(value);return ['http:','https:'].includes(u.protocol)&&u.origin===value;}catch{return false;}};

export const createAttachmentSave=(view=globalThis.window,{handshakeMs=500,resultMs=65000}={})=>{
 const fallback={ready:Promise.resolve(false),bind:()=>({destroy(){}}),destroy(){}};
 if(!view||!view.parent||view.parent===view||!view.crypto?.getRandomValues)return fallback;
 const id=()=>[...view.crypto.getRandomValues(new Uint8Array(16))].map(n=>n.toString(16).padStart(2,'0')).join('');
 let dead=false,settled=false,supported=false,parentOrigin='',finishReady,timer;
 const bindings=new Set(),pending=new Map(),hello=id();
 const ready=new Promise(resolve=>finishReady=resolve);
 const post=(data,origin=parentOrigin)=>{try{view.parent.postMessage(data,origin);return true;}catch{return false;}};
 const settle=value=>{if(settled)return;settled=true;supported=value;view.clearTimeout(timer);finishReady(value);};
 const clear=entry=>{pending.delete(entry.id);view.clearTimeout(entry.timer);if(entry.owner.pending===entry)entry.owner.pending=null;entry.owner.anchor.removeAttribute('aria-busy');};
 const cancel=entry=>{if(!entry)return;clear(entry);if(parentOrigin)post({type:types.cancel,version:1,requestId:entry.id});};
 const receive=event=>{
  if(dead||event.source!==view.parent||!originAllowed(event.origin))return;
  const data=event.data;
  if(!settled&&exact(data,['type','version','requestId','supported'])&&data.type===types.capabilities&&data.version===1&&data.requestId===hello&&typeof data.supported==='boolean'){
   parentOrigin=event.origin;settle(data.supported);return;
  }
  if(!supported||event.origin!==parentOrigin||!exact(data,['type','version','requestId','state'])||data.type!==types.result||data.version!==1||!['requested','canceled','rejected'].includes(data.state))return;
  const entry=pending.get(data.requestId);if(!entry)return;clear(entry);
  if(data.state==='rejected'&&entry.owner.current())entry.owner.onError(new Error('保存请求已拒绝'));
  // requested只表示父层已派发；不能提示“文件已保存”。
 };
 view.addEventListener('message',receive);
 timer=view.setTimeout(()=>settle(false),handshakeMs);
 if(!post({type:types.hello,version:1,requestId:hello},'*'))settle(false);
 const suspend=()=>{for(const entry of [...pending.values()])cancel(entry);};
 view.addEventListener('pagehide',suspend);
 return {
  ready,
  bind(anchor,{path,name,size},{current=()=>true,onError=()=>{}}={}){
   if(dead)return{destroy(){}};
   if(typeof path!=='string'||path.length>145||!path.endsWith('/download')||!/^\.\/media\/[A-Za-z0-9_-]{1,128}\/download$/.test(path)||typeof name!=='string'||!Number.isSafeInteger(size)||size<0)throw Error('附件保存入口无效');
   const owner={anchor,current,onError,pending:null,dead:false};bindings.add(owner);
   const click=event=>{
    if(owner.dead||dead||!current()){event.preventDefault();return;}
    if(!settled||!supported)return; // ready应在呈现文件弹窗前完成；旧宿主保持原生链接。
    event.preventDefault();if(owner.pending)return;
    const entry={id:id(),owner,timer:null};owner.pending=entry;pending.set(entry.id,entry);anchor.setAttribute('aria-busy','true');
    entry.timer=view.setTimeout(()=>{if(!pending.has(entry.id))return;cancel(entry);if(current())onError(new Error('保存请求未响应'));},resultMs);
    if(!post({type:types.request,version:1,requestId:entry.id,path,name,size})){
     clear(entry);if(current())onError(new Error('保存请求无法发送'));
    }
   };
   owner.click=click;anchor.addEventListener('click',click);
   return {destroy(){if(owner.dead)return;owner.dead=true;cancel(owner.pending);anchor.removeEventListener('click',click);bindings.delete(owner);}};
  },
  destroy(){if(dead)return;suspend();dead=true;settle(false);view.removeEventListener('message',receive);view.removeEventListener('pagehide',suspend);for(const owner of bindings){owner.dead=true;owner.anchor.removeEventListener('click',owner.click);}bindings.clear();}
 };
};
