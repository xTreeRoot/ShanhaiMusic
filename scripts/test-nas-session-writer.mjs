/** 用真实session writer覆盖卸载检查点、64KiB预算、乱序落盘与跨页面栅栏。 */
import assert from 'node:assert/strict';
import {createSessionWriter} from '../internal/nas/web/session.mjs';
const until=async check=>{for(let i=0;i<20&&!check();i++)await new Promise(resolve=>setImmediate(resolve));assert.ok(check(),'expected controlled send entered');};
const copy=value=>structuredClone(value),error=code=>Object.assign(Error(code),{details:{code}});
let state={queue:[],index:-1,order:[],position:0,settings:{}},records=[],held,released,revision=0,published=[],retired=[];
const send=async(input,options)=>{
 records.push({input:copy(input),options:copy(options)});
 if(held&&!options?.keepalive){held=false;await new Promise(resolve=>released=resolve);}
 const write=input.write,lease=state.sessionWrite;
 if(lease?.id===write.id){if(write.sequence<=lease.sequence)return copy(state);}
 else if(input.operation==='sessionProgress'||write.base!==(lease?.revision||''))throw error('playback_session_changed');
 if(input.operation==='sessionProgress'){
  assert.equal(input.index,state.index);assert.equal(input.track.id,state.queue[state.index].id);state.position=input.position;
 }else{state={...state,queue:copy(input.queue),order:copy(input.order),index:input.index,position:input.position,settings:{...state.settings,...input.settings},continuation:input.continuation};}
 state.sessionWrite={id:write.id,revision:lease?.id===write.id?lease.revision:String(++revision).padStart(64,'a'),sequence:write.sequence};return copy(state);
};
let snapshot={operation:'session',queue:[{id:'a',source:'owned'}],order:[0],index:0,position:7,settings:{shuffle:'false',repeat:'off'},continuation:null};
const make=initial=>createSessionWriter({initial:copy(initial),snapshot:()=>copy(snapshot),send,publish:s=>published.push(s),retireCatalog:p=>retired.push(p)});
let writer=make(state);await writer.save();snapshot.position=13;await writer.flush();assert.equal(state.position,13);assert.equal(records.at(-1).options.keepalive,true);assert.equal(records.at(-1).input.operation,'session');
held=true;released=null;snapshot.position=14;const old=writer.save();await until(()=>released);snapshot.position=19;await writer.flush();released();await old;assert.equal(state.position,19,'late older full save must not overwrite newer unload checkpoint');assert.equal(published.at(-1).position,19);
const queue=Array.from({length:2000},(_,i)=>({source:'owned',id:String(i),name:'n'.repeat(160)}));snapshot={...snapshot,queue,order:queue.map((_,i)=>i),index:400,position:3};await writer.save();snapshot.position=21;await writer.flush();const compact=records.at(-1);assert.equal(compact.input.operation,'sessionProgress');assert.equal(compact.options.keepalive,true);assert.ok(new TextEncoder().encode(JSON.stringify(compact.input)).length<1024);assert.equal(state.position,21);assert.equal(state.queue.length,2000);
// A structurally new large queue cannot safely use a progress-only patch until acknowledged.
snapshot={...snapshot,queue:[...queue,{source:'owned',id:'extra'}],order:Array.from({length:2001},(_,i)=>i),position:5};await writer.flush();assert.equal(records.at(-1).options,undefined);assert.equal(records.at(-1).input.operation,'session');
// Another page claims the same saved revision; old page writes cannot reclaim it.
const nextWriter=make(state);snapshot.position=30;await nextWriter.save();const before=copy(state);snapshot.position=1;await assert.rejects(writer.flush(),e=>e.details.code==='playback_session_changed');assert.deepEqual(state,before);writer.dispose();writer=nextWriter;
// Disposing a page never publishes late responses or sends more checkpoint writes.
held=true;released=null;const pending=writer.save();await until(()=>released);writer.dispose();released();await pending;const count=records.length;await writer.flush();await writer.save();assert.equal(records.length,count);
console.log('PASS actual session writer: hidden full keepalive, late lower sequence ignored,2000entry compact progress<1KiB, unconfirmed structural change regular-save fallback, cross-page fencing, disposed-page no publication/write');
