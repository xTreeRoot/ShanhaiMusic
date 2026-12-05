/** 验证通用真实分页游标、来源快照、去重、错误重试及八页空页边界。 */
import assert from 'node:assert/strict';
import {createTrackPageFeed} from '../internal/nas/web/catalog-pages.mjs';
const track=id=>({id,name:id});
let seen=[],attempts=0;
const params={id:'playlist',query:'original',kind:'tracks',offset:0};
const feed=createTrackPageFeed({source:'owned',method:'search',params,initial:{tracks:[track('a')],more:true,nextOffset:707},load:async(source,method,args)=>{
 seen.push({source,method,args});attempts++;
 if(attempts===1)throw Error('owned network failure');
 if(args.offset===707)return {tracks:[track('a')],more:true,nextOffset:990};
 return {tracks:[track('b'),track('b')],more:false};
}});
params.query='later edited search';await assert.rejects(feed,/owned network failure/);
const result=await feed();assert.equal(result.tracks.length,1);assert.equal(result.tracks[0].id,'b');assert.equal(result.tracks[0].source,'owned');assert.equal(result.more,false);assert.deepEqual(seen.map(r=>r.args.offset),[707,707,990]);assert.ok(seen.every(r=>r.args.query==='original'&&r.source==='owned'&&r.method==='search'));
let finish;let reads=0;
const concurrent=createTrackPageFeed({source:'owned',method:'playlist',params:{id:'p'},initial:{tracks:[track('a')],more:true},load:()=>{reads++;return new Promise(resolve=>finish=resolve);}});
const first=concurrent(),second=concurrent();assert.equal(first,second);assert.equal(reads,1);finish({tracks:[track('b')],more:false});await first;
let empties=0;const bounded=createTrackPageFeed({source:'owned',method:'liked',params:{},initial:{tracks:[track('a')],more:true},load:async()=>{empties++;return{tracks:[],more:true,nextOffset:empties+10};}});assert.equal((await bounded()).more,false);assert.equal(empties,8);
const badCursor=createTrackPageFeed({source:'owned',method:'artist',params:{offset:5},initial:{tracks:[track('a')],more:true,nextOffset:2},load:()=>{throw Error('invalid cursor must not request');}});assert.equal((await badCursor()).more,false);
let showOffset=-1;const show=createTrackPageFeed({source:'owned',method:'show',params:{id:'p',offset:2},initial:{episodes:[track('a'),track('b')],more:true},load:async(_,__,params)=>{showOffset=params.offset;return{episodes:[track('c')],more:false};}});assert.equal((await show()).tracks[0].id,'c');assert.equal(showOffset,4);
assert.equal(createTrackPageFeed({source:'owned',method:'album',params:{},initial:{tracks:[track('a')],more:true},load(){}}),null);
console.log('PASS actual catalog feed: noncontinuous cursor707->990, failed cursor retry, source/query snapshot, de-duplication, shared pending request, eight-empty-page bound, invalid cursor refusal and podcast episodes');
