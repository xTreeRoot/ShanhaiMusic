/** 对照桌面真实歌曲行：来源喜欢、作者/专辑路由、当前项、不可用保护与视图清理。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import {fileURLToPath} from 'node:url';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
class Node {
 constructor(tag='',className='',text=''){Object.assign(this,{tag,className,textContent:text,children:[],handlers:{},classes:new Set()});this.classList={add:k=>this.classes.add(k),remove:k=>this.classes.delete(k),toggle:(k,on)=>on?this.classes.add(k):this.classes.delete(k)};}
 append(...n){this.children.push(...n);}replaceChildren(...n){this.children=n;}setAttribute(k,v){this[k]=v;}getAttribute(k){return this[k]??null;}addEventListener(k,f){(this.handlers[k]||=[]).push(f);}get firstChild(){return this.children[0];}get lastChild(){return this.children.at(-1);}async fire(k,e={}){for(const f of this.handlers[k]||[])await f({target:this,preventDefault(){},stopPropagation(){},...e});}closest(selector){return selector.includes('button')&&this.tag==='button'?this:null;}
}
const flatten=n=>[n,...n.children.flatMap(flatten)],tick=async()=>{for(let i=0;i<14;i++)await Promise.resolve();};
const calls=[],routes=[],plays=[],notices=[],writes=[];let liked={},rows=[],modal,readGate,writeGate,readBad=false,writeError,current;
const events=new EventTarget(),api={sourceApi:async(source,method,args={})=>{calls.push({source,method,args});if(method==='search')return{tracks:rows};if(method==='isLiked'){if(readGate)return readGate;if(readBad)return{};return Object.fromEntries(args.ids.map(id=>[id,!!liked[id]]));}if(method==='like'||method==='likeEpisode'){if(writeGate)await writeGate;if(writeError)throw writeError;liked[args.id]=args.on;}return{};},requestApi:async()=>({}),stateApi:async input=>{writes.push(input);return{queue:[{id:'obsolete-reply'}],favorites:input.on?[input.track]:[]};},events,navigate:r=>routes.push(r),el:(...a)=>new Node(...a),button:(title,fn,className='')=>{const n=new Node('button',className,title);n.addEventListener('click',fn);return n;},toast:t=>notices.push(t),artists:t=>(t.artists||[]).map(a=>a.name).join(' / '),formatTime:()=>'',image:()=>new Node('img'),showModal:n=>modal=n,ask:async()=>null,confirmAction:async()=>false,copyText:async()=>{}};
const context=vm.createContext({console,Promise,Event,CustomEvent:class extends Event{constructor(type,init){super(type);this.detail=init.detail;}},document:{querySelector:s=>s==='#modal-content'?{firstChild:modal}:{close(){}}}});
const module=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web/views.mjs'),'utf8'),{context});await module.link(spec=>{const values=spec==='./api.mjs'?api:spec==='./collection-header.mjs'?{collectionHeader(){}}:spec==='./catalog-pages.mjs'?{createTrackPageFeed:()=>null}:spec==='./resources.mjs'?{resourceView(){}}:spec==='./browse-pages.mjs'?{createBrowseCollection(){},createBrowseTrackPageFeed(){},browseTracks(){}}:{editDiscovery(){}};return new vm.SyntheticModule(Object.keys(values),function(){for(const[k,v]of Object.entries(values))this.setExport(k,v);},{context});});await module.evaluate();
const track=(id,extra={})=>({source:'actual',id,name:id,artists:[{id:'author',name:'作者'}],album:{id:'album',name:'专辑'},duration:24000,...extra});
let view;
async function make(capabilities,items=[track('one'),track('two')]){
 view?.controller.dispose?.();rows=items;const target=new Node(),source={info:{id:'actual'},context:'a'.repeat(64),enabled:true,can:capabilities};const ctx={source:'aggregate',epoch:1,boot:{sources:[{info:{id:'aggregate'},can:['search']},source]},state:{favorites:[],queue:[{id:'latest'}]},player:{current:()=>current,play:(tracks,index)=>plays.push({tracks,index}),enqueue:t=>plays.push({enqueue:t})}};const controller=module.namespace.createViews(ctx,target,1);view={target,ctx,source,controller};await controller.render({method:'search',source:'aggregate',query:'owned'});await tick();return view;
}
const find=label=>flatten(view.target).find(n=>n['aria-label']===label),row=id=>flatten(view.target).find(n=>n.className==='track'&&flatten(n).some(x=>x['aria-label']==='播放 '+id));
await make(['artist','album','isLiked','like','likeEpisode'],[track('one'),track('two',{unavailable:true})]);
if(process.argv.includes('--probe')){
 const before=plays.length;await find('播放 two').fire('click');console.log('ROW_SOURCE_LIKE='+Boolean(find('源内喜欢 one')));console.log('ROW_ARTIST_LINK='+Boolean(find('查看歌手 作者')));console.log('ROW_ALBUM_LINK='+Boolean(find('查看专辑 专辑')));console.log('UNAVAILABLE_PLAY_CALLS='+(plays.length-before));
}else{
 assert.equal(calls.filter(x=>x.method==='isLiked').length,1,'batch the same-source rows rather than one request per row');
 await find('查看歌手 作者').fire('click');assert.equal(routes.at(-1).source,'actual');assert.equal(routes.at(-1).method,'artist');await find('查看专辑 专辑').fire('click');assert.equal(routes.at(-1).method,'album');assert.equal(plays.length,0);
 const heart=find('源内喜欢 one');assert.equal(heart['aria-pressed'],'false');await heart.fire('click');assert.equal(liked.one,true);assert.equal(writes.length,0);assert.equal(calls.filter(x=>x.method==='like').at(-1).args.context,view.source.context);assert.equal(heart['aria-pressed'],'true');
 events.dispatchEvent(new context.CustomEvent('source-like',{detail:{source:'actual',id:'one',on:false,context:view.source.context}}));assert.equal(heart['aria-pressed'],'false');
 events.dispatchEvent(new context.CustomEvent('source-like',{detail:{source:'other',id:'one',on:true,context:view.source.context}}));assert.equal(heart['aria-pressed'],'false');
 console.log('PASS batched real Source read; explicit like uses actual track source/context; menu/bar notifications sync without library writes');
 const before=plays.length;await find('播放 two').fire('click');await row('two').fire('click');assert.equal(plays.length,before);await find('播放 one').fire('click');assert.equal(plays.at(-1).index,0);
 assert.equal(row('two')['aria-disabled'],undefined,'unavailable playback must not disable the row metadata/menu accessibility subtree');await flatten(row('two')).find(n=>n['aria-label']==='查看歌手 作者').fire('click');assert.equal(routes.at(-1).method,'artist');
 current=track('one');events.dispatchEvent(new Event('track'));assert.equal(row('one')['aria-current'],'true');current=track('one',{source:'other'});events.dispatchEvent(new Event('track'));assert.equal(row('one')['aria-current'],'false');
 console.log('PASS metadata navigation never starts playback; unavailable row cannot play; current highlight uses source and id');
 await find('更多 one').fire('click');const buttons=flatten(modal);await buttons.find(n=>n.textContent==='加入队列').fire('click');assert.equal(plays.at(-1).enqueue.id,'one');await buttons.find(n=>n.textContent==='收藏到资料库').fire('click');assert.equal(writes.at(-1).operation,'favorite');assert.equal(view.ctx.state.queue[0].id,'latest');
 console.log('PASS queue/library operations remain in actual menu and local favorite response cannot rewind current queue');
 readBad=true;const prior=calls.filter(x=>x.method==='like').length;await assert.rejects(heart.fire('click'),/喜欢状态/);assert.equal(calls.filter(x=>x.method==='like').length,prior);assert.equal(heart['aria-pressed'],'mixed');readBad=false;
 writeError=Object.assign(Error('owned refusal'),{status:409});await assert.rejects(heart.fire('click'),/owned refusal/);writeError=null;assert.equal(heart.disabled,false);
 await make(['likeEpisode','isLiked'],[track('episode',{showId:'show'})]);await find('源内喜欢 episode').fire('click');assert.equal(calls.at(-1).method,'likeEpisode');
 console.log('PASS incomplete read never guesses/writes; failed write recovers; episodes use declared likeEpisode only');
 let finish;readGate=new Promise(r=>finish=r);await make(['like','isLiked'],[track('stale')]);const stale=find('源内喜欢 stale');view.ctx.epoch=2;finish({stale:true});readGate=null;await tick();const priorWrite=calls.filter(x=>x.method==='like').length;await stale.fire('click');assert.equal(calls.filter(x=>x.method==='like').length,priorWrite);
 await make(['like','isLiked'],[track('account')]);let query;readGate=new Promise(r=>query=r);const pending=find('源内喜欢 account').fire('click');await tick();view.source.context='b'.repeat(64);query({account:false});await pending;readGate=null;assert.equal(calls.filter(x=>x.method==='like').length,priorWrite);
 console.log('PASS retired view or changed account/code context cannot send a late source write');
 let finishBackground;readGate=new Promise(r=>finishBackground=r);await make(['like','isLiked'],[track('background')]);const background=find('源内喜欢 background');readGate=null;await background.fire('click');assert.equal(background['aria-pressed'],'true');finishBackground({background:false});await tick();assert.equal(background['aria-pressed'],'true');
 const readCount=calls.filter(x=>x.method==='isLiked').length;await make(['like'],[track('write-only')]);const oneWay=find('源内喜欢 write-only');assert.equal(oneWay.disabled,false);await oneWay.fire('click');assert.equal(liked['write-only'],true);await oneWay.fire('click');assert.equal(liked['write-only'],false);assert.equal(calls.filter(x=>x.method==='isLiked').length,readCount);
 console.log('PASS stale background read cannot overwrite successful action; write-only capability starts with explicit like without undeclared reads');
 await make([], [track('local-only')]);assert.equal(find('源内喜欢 local-only'),undefined);const star=find('资料库收藏 local-only');assert.ok(star);await star.fire('click');assert.equal(writes.at(-1).operation,'favorite');assert.equal(view.ctx.state.queue[0].id,'latest');assert.equal(find('查看歌手 作者'),undefined);assert.equal(find('查看专辑 专辑'),undefined);
 const old=star;view.controller.dispose();const beforeDisposed=writes.length;await old.fire('click');assert.equal(writes.length,beforeDisposed);
 console.log('PASS no undeclared source capability or metadata route; local-only star preserved; dispose detaches actions');
}
view.controller.dispose?.();
