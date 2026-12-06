/** 真实详情/排序模块行为回归；DOM/API 是专属契约夹具，不充当真实平台或浏览器证据。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import vm from 'node:vm';
import path from 'node:path';
const root=process.env.NAS_SOURCE_ROOT||path.resolve(new URL('..',import.meta.url).pathname);
const tick=async()=>{for(let i=0;i<8;i++)await Promise.resolve()};
class Node {
 constructor(tag='',className='',text=''){Object.assign(this,{tag,className,textContent:text,children:[],handlers:{},dataset:{},classes:new Set()});this.classList={add:(...a)=>a.forEach(k=>this.classes.add(k)),remove:(...a)=>a.forEach(k=>this.classes.delete(k)),toggle:(k,on)=>on?this.classes.add(k):this.classes.delete(k)};}
 append(...a){this.children.push(...a)} prepend(...a){this.children.unshift(...a)} replaceChildren(...a){this.children=a} setAttribute(k,v){this[k]=v} addEventListener(k,f){(this.handlers[k]||=[]).push(f)}
 async fire(k,e={}){for(const f of this.handlers[k]||[])await f({target:this,preventDefault(){},stopPropagation(){},...e})} get firstChild(){return this.children[0]}
}
const walk=n=>[n,...n.children.flatMap(walk)],text=n=>walk(n).map(x=>x.textContent).join('|');
let responses={},calls=[],plays=[],routes=[];
const api={el:(...a)=>new Node(...a),button:(label,fn,cls='')=>{const n=new Node('button',cls,label);n.addEventListener('click',fn);return n},image:url=>{const n=new Node('img');n.src=url;return n},sourceApi:async(source,method,args)=>{calls.push({source,method,args});return responses[method]||{}},requestApi:async()=>({}),stateApi:async()=>({}),events:new EventTarget(),navigate:r=>routes.push(r),toast(){},artists:()=>'',formatTime:()=>'',showModal(){},onModalEnd(){},ask:async()=>null,confirmAction:async()=>false,copyText:async()=>{}};
const context=vm.createContext({console,Event,CustomEvent:class extends Event{constructor(type,init){super(type);this.detail=init.detail}},document:{querySelector:()=>null}}),mods=new Map();
const synthetic=values=>new vm.SyntheticModule(Object.keys(values),function(){for(const[k,v]of Object.entries(values))this.setExport(k,v)},{context});
async function load(name){if(mods.has(name))return mods.get(name);const m=new vm.SourceTextModule(await fs.readFile(path.join(root,'internal/nas/web',name),'utf8'),{context});mods.set(name,m);await m.link(spec=>spec==='./api.mjs'?synthetic(api):spec==='./resources.mjs'?synthetic({resourceView(){}}):load(spec.slice(2)));return m}
const views=await load('views.mjs');await views.evaluate();
const track={id:'one',source:'owned',name:'Owned',duration:120000};
async function render(method,data,can){responses[method]=data;const target=new Node(),source={info:{id:'owned'},context:'a'.repeat(64),can:[method,...can]},ctx={source:'owned',epoch:1,boot:{sources:[source]},state:{favorites:[]},player:{current:()=>null,play:(...args)=>plays.push(args)}};const control=views.namespace.createViews(ctx,target,1);await control.render({method,id:'collection'});return{target,ctx,source,control}}
if(process.argv.includes('--probe')) {
 let count=0;
 for(const kind of ['album','playlist']) {const r=await render(kind,kind==='album'?{album:{id:'collection',name:'Owned'},tracks:[track]}:{id:'collection',name:'Owned',tracks:[track]},[]);count+=walk(r.target).filter(n=>n.className==='collection-header').length;r.control.dispose?.()}
 let commits=0,rowDraggable=false;
 try {const reorder=await load('reorder.mjs');await reorder.evaluate();const entries=['a','b'].map(id=>({id,name:id,row:new Node('div')}));reorder.namespace.bindReorder({entries,move:async()=>commits++});rowDraggable=entries.every(item=>item.row.draggable===true);await entries[0].row.firstChild.fire('dragstart');await entries[1].row.fire('drop');await tick()}catch(error){if(error.code!=='ENOENT')throw error}
 console.log('COLLECTION_HEADERS='+count+' DRAG_COMMITS='+commits+' ROW_DRAGGABLE='+rowDraggable);process.exit(0);
}
const album=await render('album',{album:{id:'collection',name:'真实专辑',imageUrl:'./media/art',released:'2026-12-06',artists:[{id:'artist',name:'作者'}]},tracks:[track]},['artist','saveAlbum']);
let header=walk(album.target).find(n=>n.className==='collection-header');assert.ok(header);assert.ok(text(header).includes('2026-12-06'));assert.ok(text(header).includes('1 首'));assert.ok(text(header).includes('2 分钟'));assert.equal(walk(header).find(n=>n.tag==='img').src,'./media/art');
await walk(header).find(n=>n.textContent==='播放').fire('click');assert.equal(plays.length,1);await walk(header).find(n=>n.textContent==='收藏专辑').fire('click');assert.equal(calls.at(-1).method,'saveAlbum');assert.equal(calls.at(-1).args.context,'a'.repeat(64));
album.source.context='b'.repeat(64);await assert.rejects(walk(header).find(n=>n.textContent==='收藏专辑').fire('click'),/账号已变化/);album.control.dispose();
const list=await render('playlist',{id:'collection',name:'分页歌单',owner:'所有者',imageUrl:'./media/list',tracks:[track],trackCount:45,more:true,nextOffset:707,mine:true},['renamePlaylist','deletePlaylist']);header=walk(list.target).find(n=>n.className==='collection-header');assert.ok(text(header).includes('所有者'));assert.ok(text(header).includes('45 首'));assert.ok(!text(header).includes('分钟'));assert.ok(walk(header).some(n=>n.textContent==='改名'));assert.ok(walk(header).some(n=>n.textContent==='删除歌单'));await walk(header).find(n=>n.textContent==='播放').fire('click');assert.equal(typeof plays.at(-1)[2],'function');list.control.dispose();
const lastPage=await render('playlist',{id:'collection',name:'Last',tracks:[track],trackCount:45,more:false},[]);assert.ok(!text(walk(lastPage.target).find(n=>n.className==='collection-header')).includes('分钟'));lastPage.control.dispose();
console.log('PASS actual views: album artwork/artist/release/count/time, unified play/save, playlist owner/total/actions and continuation; stale account prevents write');
const reorder=await load('reorder.mjs');await reorder.evaluate();
const entries=['a','b','c'].map(id=>({id,name:id,row:new Node('div')})),moves=[];let active=true;
const dispose=reorder.namespace.bindReorder({entries,current:()=>active,move:async(...args)=>moves.push(args)});
await entries[0].row.fire('drop');assert.equal(moves.length,0);
await entries[0].row.firstChild.fire('dragstart',{dataTransfer:{setData(){}}});await entries[2].row.fire('dragover');assert.ok(entries[2].row.classes.has('drop-target'));await entries[2].row.fire('drop');await tick();assert.deepEqual(moves,[['a','c']]);
await entries[1].row.firstChild.fire('keydown',{altKey:true,key:'ArrowUp'});await tick();assert.deepEqual(moves.at(-1),['b','a']);
await entries[0].row.firstChild.fire('dragstart');active=false;await entries[2].row.fire('drop');assert.equal(moves.length,2);active=true;dispose();await entries[0].row.firstChild.fire('keydown',{altKey:true,key:'ArrowDown'});assert.equal(moves.length,2);
const cardEntries=['x','y'].map(id=>({id,name:id,row:new Node('article')})),cardMoves=[];reorder.namespace.bindReorder({entries:cardEntries,move:async(...args)=>cardMoves.push(args)});assert.ok(cardEntries.every(item=>item.row.draggable));await cardEntries[0].row.fire('dragstart',{target:new Node('h2')});await cardEntries[1].row.fire('drop');await tick();assert.deepEqual(cardMoves,[['x','y']]);
console.log('PASS actual reorder: local drag/drop, external drop refused, Alt+arrow alternative, stale context/disposed drag cannot commit');
