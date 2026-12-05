/** 复用桌面资源库协议；目录、文件选择和下载任务只操作当前插件的独立资料。 */
import {sourceApi,el,button,navigate,confirmAction,showModal,copyText,formatTime} from './api.mjs';
import {openResourceFile} from './resource-file.mjs';
const tabs=[['discover','发现'],['folders','文件夹'],['favorites','收藏'],['downloads','下载'],['history','播放历史']];
const active=state=>['metadata','restoring','checking','downloading'].includes(state?.state);
const statuses={metadata:'读取元数据',restoring:'恢复中',checking:'校验中',downloading:'下载中',paused:'已暂停',complete:'已完成',error:'失败',removed:'已移除'};
const size=n=>{if(!Number.isFinite(n)||n<0)return'—';const units=['B','KiB','MiB','GiB'];let i=0;while(n>=1024&&i<3){n/=1024;i++;}return n.toFixed(i?1:0)+' '+units[i];};
export const resourceView=async(ctx,target,epoch,route)=>{
 const source=route.source||ctx.source,info=ctx.boot.sources.find(s=>s.info.id===source),can=name=>info?.enabled!==false&&info?.can.includes(name),current=()=>ctx.epoch===epoch;
 let data={},detail,revision=0,busy=false,poll,filter='',selected=new Set(),focusIntent=null,error='',searchRequest=route.resource?.action==='search'?{...route.resource}:null,nextSearchOffset=0;
 const tab=route.resourceTab|| (route.resource?.action==='downloads'?'downloads':'discover');
 const go=(resourceTab,extra={})=>navigate({view:'resource',source,resourceTab,...extra});
 const call=(method,args)=>sourceApi(source,method,args);
 const matches=t=>(t.name||'').toLocaleLowerCase().includes(filter.toLocaleLowerCase());
 const control=(label,fn,aria=label)=>{const n=button(label,fn);n.setAttribute('aria-label',aria);n.disabled=busy;return n;};
 const title=(parent,text)=>parent.append(el('h2','',text));
 const empty=parent=>parent.append(el('div','empty','暂无内容'));
 const rows=(parent,items,render)=>{const filtered=(items||[]).filter(matches);if(!filtered.length)empty(parent);else for(const item of filtered)render(item);};
 const merge=next=>{data={...data,...next};};
 const stopPoll=()=>{if(poll!==undefined)clearTimeout(poll);poll=undefined;};
 const library=async(input,append=false)=>{
  if(busy||!current())return;busy=true;stopPoll();const version=++revision;error='';draw();
  try {const next=await call('resourceLibrary',{resource:input});if(!current()||version!==revision)return;
   if(next.searchResult){const offset=Number(input.offset||0),count=next.searchResult.tracks?.length||0;nextSearchOffset=next.searchResult.nextOffset>offset?next.searchResult.nextOffset:offset+count;}
   if(append&&next.searchResult){const known=new Set((data.searchResult?.tracks||[]).map(t=>t.id));next.searchResult.tracks=[...(data.searchResult?.tracks||[]),...(next.searchResult.tracks||[]).filter(t=>!known.has(t.id)&&known.add(t.id))];}
   merge(next);return next;
  } catch(err){if(current()&&version===revision)error=err.message;throw err;}
  finally {if(current()&&version===revision){busy=false;draw();schedule();}}
 };
 const transfer=async(track,action)=>{
  if(busy||!current())return; if(action==='remove'&&!await confirmAction('移除下载任务并保留已下载文件？'))return;if(!current())return;
  busy=true;stopPoll();const version=++revision;error='';draw();
  try {const state=await call('resourceAction',{id:track.resourceParentId||track.id,action});if(!current()||version!==revision)return;
   if(action==='remove'){data.downloads=(data.downloads||[]).filter(e=>e.resource.id!==track.id);if(detail?.track.id===track.id)detail=null;}
   else {if(detail?.track.id===track.id)detail.state=state;data.downloads=(data.downloads||[]).map(e=>e.resource.id===track.id?{...e,state}:e);}
  } catch(err){if(current())error=err.message;throw err;}finally{if(current()&&version===revision){busy=false;draw();schedule();}}
 };
 const schedule=()=>{
  stopPoll();if(!current()||busy||error||!(tab==='downloads'&&(data.downloads||[]).some(e=>active(e.state))||detail&&active(detail.state)))return;
  poll=setTimeout(async()=>{poll=undefined;if(!current())return;try{if(detail)await transfer(detail.track,'status');else await library({action:'downloads'});}catch{ /* 实际错误留在当前视图，等待用户显式重试。 */ }},1500);
 };
 const play=async(resourceId,fileIndex,position=0)=>{
  const result=await library({action:'playFile',resourceId,...(fileIndex===undefined?{}:{fileIndex})});if(!current()||!result?.playable)return;
  const queue=(result.queue?.length?result.queue:[result.playable]).map(t=>({...t,source:t.source||source})),index=queue.findIndex(t=>t.id===result.playable.id);
  return ctx.player.play(queue,Math.max(0,index),undefined,null,Math.max(0,position)/1000);
 };
 const editor=(track,indices,folder)=>{
  if(!current())return;const form=el('form','resource-editor');title(form,folder?'重命名文件夹':'新建文件夹');
  const name=el('input');name.value=folder?.name||'';name.required=true;name.maxLength=120;name.setAttribute('aria-label','文件夹名称');form.append(name);
  const url=el('input');if(!folder&&!track){url.type='text';url.setAttribute('aria-label','磁力或 HTTPS 媒体链接');url.placeholder='磁力或 HTTPS 媒体链接';form.append(url);}
  const save=control('保存',async()=>{const label=name.value.trim();if(!label)return;const result=await library(folder?{action:'renameFolder',id:folder.id,name:label}:{action:'createFolder',name:label,...(track?{resourceId:track.id}:url.value.trim()?{url:url.value.trim()}:{}),...(indices===undefined?{}:{fileIndices:indices})});if(current()&&result&&document.querySelector('#modal-content').firstChild===form){document.querySelector('#modal').close();if(!folder)go('folders');}});
  form.append(save);form.addEventListener('submit',event=>{event.preventDefault();save.click();});showModal(form);
 };
 const addFolder=(track,indices)=>{
  if(!current())return;const content=el('div','resource-folder-picker');for(const folder of data.folders||[])content.append(control(folder.name,async()=>{const result=await library({action:'addToFolder',id:folder.id,resourceId:track.id,...(indices===undefined?{}:{fileIndices:indices})});if(current()&&result&&document.querySelector('#modal-content').firstChild===content)document.querySelector('#modal').close();}));content.append(control('新建文件夹',()=>editor(track,indices)));showModal(content);
 };
 const favorite=async(track,on)=>{if(busy||!current())return;busy=true;const version=++revision;draw();try{await call('like',{id:track.id,on});if(current()&&version===revision)merge(await call('resourceLibrary',{resource:{action:'snapshot'}}));}catch(err){if(current())error=err.message;throw err;}finally{if(current()&&version===revision){busy=false;draw();}}};
 const open=track=>navigate({view:'resource-detail',source,track:{...track,source}});
 const item=(parent,track,remove)=>{
  const row=el('div','resource-row'),main=control(track.name||track.id,()=>track.resourceParentId?play(track.id):open(track),'查看资源 '+track.name);main.className='resource-name';row.append(main);
  const actions=el('div','resource-actions');if(can('like'))actions.append(control((data.favorites||[]).some(t=>t.id===track.id)?'取消收藏':'收藏',()=>favorite(track,!(data.favorites||[]).some(t=>t.id===track.id)),'切换资源收藏 '+track.name));actions.append(control('存入文件夹',()=>addFolder(track),'存入文件夹 '+track.name));if(remove)actions.append(control('移出',remove,'移出文件夹 '+track.name));row.append(actions);parent.append(row);
 };
 const progress=(parent,state)=>{
  const preparing=['metadata','restoring','checking'].includes(state.state);const bar=el('progress');bar.max=1;if(state.state==='checking')bar.value=state.checkProgress||0;else if(!preparing)bar.value=Math.max(0,Math.min(1,state.progress||0));bar.setAttribute('aria-label','下载进度');parent.append(bar);
  parent.append(el('span','resource-status',statuses[state.state]||state.state||'等待中'));if(!preparing)parent.append(el('span','resource-status',`${Math.round((state.progress||0)*100)}% · ${size(state.downloaded)} / ${size(state.size)} · ${size(state.downloadRate)}/s`));if(state.message)parent.append(el('div','resource-status',state.message));if(state.error)parent.append(el('div','error',state.error));
 };
 const transferControls=(parent,track,state)=>{
  if(!can('resourceAction'))return;
  if(state?.state!=='complete'){const action=detail&&state?.state==='metadata'?'start':active(state)?'pause':state?.state==='paused'?'resume':'start';const label={pause:'暂停下载',resume:'继续下载',start:'开始下载'}[action];const toggle=control(label,()=>transfer(track,action),label+' '+track.name);toggle.setAttribute('data-resource-key','transfer:'+track.id);parent.append(toggle);}
  parent.append(control('刷新',()=>transfer(track,'status'),'刷新下载 '+track.name),control('移除任务',()=>transfer(track,'remove'),'移除下载任务 '+track.name));
 };
 const files=(parent,track,state,selectable=false)=>{
  for(const file of state.files||[]){const row=el('div','resource-file');if(selectable){const pick=el('input');pick.type='checkbox';pick.checked=selected.has(file.index);pick.setAttribute('aria-label','选择文件 '+file.name);pick.addEventListener('change',()=>{if(pick.checked)selected.add(file.index);else selected.delete(file.index);draw();});row.append(pick);}
   row.append(el('span','resource-name',file.name),el('span','resource-status',size(file.size)));const ready=Boolean(file.available||file.path||file.url||file.streamable),complete=file.available&&(!(file.size>0)||file.downloaded>=file.size||state.state==='complete'),av=['music','video'].includes(file.mediaType);if(av&&ready&&can('resourceLibrary'))row.append(control('播放',()=>play(track.resourceParentId||track.id,file.index),'播放文件 '+file.name));else if(!av&&complete&&can('resourceAction'))row.append(control('打开文件',()=>openResourceFile(ctx,epoch,source,track.resourceParentId||track.id,file.index),'打开文件 '+file.name));else if((!ready||!av&&!complete)&&can('resourceAction'))row.append(control('下载',()=>transfer(track,'start'),'下载文件 '+file.name));parent.append(row);
  }if(!state.files?.length)empty(parent);
 };
 const drawDetail=()=>{
  const track=detail.track;target.append(el('h1','page-title',track.name));const actions=el('div','resource-actions');
  if(can('resourceLibrary')){actions.append(control('存为文件夹',()=>editor(track)),control('存入文件夹',()=>addFolder(track)));if(can('like'))actions.append(control((data.favorites||[]).some(t=>t.id===track.id)?'取消收藏':'收藏',()=>favorite(track,!(data.favorites||[]).some(t=>t.id===track.id))));}
  if(track.resourceUrl)actions.append(control('复制链接',()=>copyText(track.resourceUrl)));target.append(actions);if(!detail.state)return;
  if(can('resourceLibrary')&&data.supportsFileSelection&&!track.resourceParentId){const selectedFiles=[...selected].sort((a,b)=>a-b);const choices=el('div','resource-actions');for(const[label,fn]of [['收藏所选文件',()=>library({action:'favoriteFiles',resourceId:track.id,fileIndices:selectedFiles})],['所选文件存为文件夹',()=>editor(track,selectedFiles)],['所选文件加入文件夹',()=>addFolder(track,selectedFiles)]]){const b=control(label,fn);b.disabled=busy||!selectedFiles.length;choices.append(b);}target.append(choices);}
  files(target,track,detail.state,can('resourceLibrary')&&data.supportsFileSelection&&!track.resourceParentId);progress(target,detail.state);const controls=el('div','resource-actions');transferControls(controls,track,detail.state);target.append(controls);
 };
 const rememberFocus=()=>{const node=document.activeElement;if(node&&target.contains?.(node))focusIntent={key:node.getAttribute('data-resource-key'),aria:node.getAttribute('aria-label'),tag:node.tagName,text:node.textContent,start:node.selectionStart,end:node.selectionEnd};};
 const restoreFocus=()=>{const active=document.activeElement;if(!focusIntent||active&&active!==document.body&&!target.contains?.(active))return;const controls=[...target.querySelectorAll('button,input,select')];const node=controls.find(n=>focusIntent.key?n.getAttribute('data-resource-key')===focusIntent.key:n.tagName===focusIntent.tag&&(focusIntent.aria?n.getAttribute('aria-label')===focusIntent.aria:n.textContent===focusIntent.text))||(!busy?controls.find(n=>n.getAttribute('aria-selected')==='true'):null);if(node&&!node.disabled){node.focus({preventScroll:true});if(typeof focusIntent.start==='number')node.setSelectionRange?.(focusIntent.start,focusIntent.end);focusIntent=null;}};
 const draw=()=>{
  if(!current())return;rememberFocus();target.replaceChildren();if(error)target.append(el('div','error',error));if(detail){drawDetail();restoreFocus();return;}
  const nav=el('div','resource-tabs');nav.setAttribute('role','tablist');nav.setAttribute('aria-label','资源库');for(const[key,label]of tabs){const b=control(label,()=>go(key));b.setAttribute('role','tab');b.setAttribute('aria-selected',String(tab===key));nav.append(b);}nav.append(control('新建文件夹',()=>editor()));if(data.undoAvailable)nav.append(control('撤销',()=>library({action:'undo'})));target.append(nav);
  const tools=el('form','resource-toolbar'),query=el('input');query.setAttribute('aria-label',tab==='discover'?'搜索资源':'筛选资源');query.placeholder=tab==='discover'?'搜索资源':'筛选资源';query.value=tab==='discover'?searchRequest?.query||'':filter;tools.append(query);
  if(tab==='discover'){
   const selectors={};for(const[key,label,options]of [['mediaType','资源类型',[['all','全部'],['music','音乐'],['video','视频'],['mixed','混合'],['other','其他']]],['sort','资源排序',[['seeders','做种数'],['size','大小'],['name','名称']]],['source','资源索引',[['all','全部来源'],...(data.searchResult?.resourceSources||[]).map(s=>[s.name,s.name])]]]){const select=el('select');select.setAttribute('aria-label',label);for(const[value,text]of options){const n=el('option','',text);n.value=value;select.append(n);}select.value=searchRequest?.[key]||options[0][0];selectors[key]=select;tools.append(select);}
   const seeded=el('input');seeded.type='checkbox';seeded.checked=searchRequest?.hideNoSeeders===true;seeded.setAttribute('aria-label','隐藏零做种');const wrap=el('label','','隐藏零做种');wrap.prepend?.(seeded);if(!wrap.prepend)wrap.append(seeded);tools.append(wrap);const search=()=>{const term=query.value.trim();if(term)go('discover',{resource:{action:'search',query:term,offset:0,...Object.fromEntries(Object.entries(selectors).map(([k,n])=>[k,n.value])),hideNoSeeders:seeded.checked}});};tools.append(control('搜索',search));tools.addEventListener('submit',event=>{event.preventDefault();search();});
  }else{query.addEventListener('input',()=>{filter=query.value;drawBody();});tools.addEventListener('submit',event=>event.preventDefault());tools.append(control('刷新',()=>library({action:tab==='downloads'?'downloads':'snapshot'})));}
  target.append(tools);body=el('div','resource-body');target.append(body);drawBody();restoreFocus();
 };
 let body;
 const drawBody=()=>{
  if(!body||!current())return;body.replaceChildren();
  if(tab==='folders'){
   const folder=(data.folders||[]).find(f=>f.id===route.folderID);if(folder){const head=el('div','resource-actions');head.append(control('全部文件夹',()=>go('folders')),el('h2','',folder.name),control('重命名',()=>editor(null,undefined,folder),'重命名文件夹'),control('删除',async()=>{if(await confirmAction('删除文件夹并保留下载文件？'))await library({action:'removeFolder',id:folder.id});},'删除文件夹'));body.append(head);rows(body,folder.resources,t=>item(body,t,()=>library({action:'removeFromFolder',id:folder.id,resourceId:t.id})));}
   else rows(body,data.folders,f=>{const tile=control(f.name,()=>go('folders',{folderID:f.id}));tile.className='resource-folder';body.append(tile);});
  }else if(tab==='favorites')rows(body,data.favorites,t=>item(body,t));
  else if(tab==='downloads'){
   const entries=(data.downloads||[]).filter(e=>matches(e.resource));if(entries.some(e=>active(e.state)))body.append(control('全部暂停',async()=>{for(const e of entries){if(!current())return;if(active(e.state))await transfer(e.resource,'pause');}}));if(!entries.length)empty(body);
   for(const entry of entries){const box=el('section','resource-download');box.append(control(entry.resource.name,()=>open(entry.resource)));progress(box,entry.state);const actions=el('div','resource-actions');transferControls(actions,entry.resource,entry.state);box.append(actions);body.append(box);}
  }else if(tab==='history'){
   if(data.playbackHistory?.length)body.append(control('清空播放历史',async()=>{if(await confirmAction('清空资源播放历史？'))await library({action:'clearPlaybackHistory'});}));
   rows(body,(data.playbackHistory||[]).map(e=>({...e,name:e.track?.name||e.id})),entry=>{const row=el('div','resource-row');row.append(control(entry.name,()=>play(entry.resourceId,entry.fileIndex,entry.position),'继续播放 '+entry.name),el('span','resource-status',`${formatTime(entry.position/1000)} / ${formatTime(entry.duration/1000)}`),control('移除',()=>library({action:'removePlaybackHistory',id:entry.id}),'移除播放记录 '+entry.name));body.append(row);});
  }else if(data.searchResult){
   for(const warning of data.searchResult.warnings||[])body.append(el('div','error',warning));rows(body,data.searchResult.tracks,t=>item(body,t));const result=data.searchResult,offset=Number(searchRequest?.offset||0),next=nextSearchOffset;
   if(result.more&&Number.isSafeInteger(next)&&next>offset&&next<=10000000)body.append(control('更多',async()=>{const request={...searchRequest,offset:next};const result=await library(request,true);if(current()&&result){searchRequest=request;draw();}},'读取后续资源'));
  }else{
   if(data.searchHistory?.length){const history=el('div','resource-actions');for(const e of data.searchHistory)history.append(control(e.label||e.query,()=>go('discover',{resource:{action:'search',query:e.query,offset:0}})),control('移除',()=>library({action:'removeSearchHistory',id:e.id}),'移除搜索记录 '+(e.label||e.query)));history.append(control('清空搜索历史',async()=>{if(await confirmAction('清空资源搜索历史？'))await library({action:'clearSearchHistory'});}));body.append(history);}
   if(data.playbackHistory?.length){title(body,'继续播放');const e=data.playbackHistory[0];body.append(control(e.track?.name||e.id,()=>play(e.resourceId,e.fileIndex,e.position)));}
   title(body,'我的文件夹');for(const f of (data.folders||[]).slice(0,3))body.append(control(f.name,()=>go('folders',{folderID:f.id})));title(body,'最近收藏');for(const t of (data.favorites||[]).slice(0,3))item(body,t);
  }
 };
 if(route.view==='resource-detail'){
  detail={track:route.track};if(can('resourceLibrary'))data=await call('resourceLibrary',{resource:{action:'snapshot'}});if(!current())return;
  if(!can('resourceAction')){draw();return;}
  detail.state=await call('resourceAction',{id:route.track.resourceParentId||route.track.id,action:'inspect'});if(!current())return;draw();schedule();return;
 }
 data=await call('resourceLibrary',{resource:searchRequest||{action:tab==='downloads'?'downloads':'snapshot'}});if(data.searchResult){const offset=Number(searchRequest?.offset||0);nextSearchOffset=data.searchResult.nextOffset>offset?data.searchResult.nextOffset:offset+(data.searchResult.tracks?.length||0);}
 if(current()){draw();schedule();}
};
