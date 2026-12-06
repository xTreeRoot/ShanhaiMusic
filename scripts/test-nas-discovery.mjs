/** Exercise the real discovery editor event handlers; no source data or HTTP success is mocked as live service acceptance. */
import fs from 'node:fs/promises';
import vm from 'node:vm';
import assert from 'node:assert/strict';
class Node {
 constructor(tag,cls='',text=''){Object.assign(this,{tag,className:cls,textContent:text,children:[],handlers:{},classList:{remove(){},add(){},toggle(){}},disabled:false,checked:false});}
 prepend(...nodes){this.children.unshift(...nodes);} append(...nodes){this.children.push(...nodes);} replaceChildren(...nodes){this.children=nodes;} setAttribute(k,v){this[k]=v;} addEventListener(n,f){this.handlers[n]=f;} async fire(n='click'){return this.handlers[n]?.({});}
}
let modal,ends=[],calls=[],refreshes=0,respond=async()=>({ok:true});
const walk=node=>[node,...node.children.flatMap(walk)];const el=(...args)=>new Node(...args);
const find=(label)=>{const node=walk(modal).find(n=>n['aria-label']===label||n.tag==='button'&&n.textContent===label);assert.ok(node,'Missing '+label);return node;};
const dialog={open:false,close(){this.open=false;const old=ends;ends=[];for(const end of old)end();}};
const api={requestApi:async(route,input)=>{calls.push({route,input});return respond(route,input);},events:{dispatchEvent(){refreshes++;}},el,button:(label,action)=>{const node=el('button','',label);node.addEventListener('click',action);return node;},showModal:(content)=>{if(dialog.open)dialog.close();dialog.open=true;modal=content;},onModalEnd:(fn)=>{ends.push(fn);},toast(){}};
const context=vm.createContext({Event,document:{querySelector:()=>dialog}});
const dependency=new vm.SyntheticModule(Object.keys(api),function(){for(const [k,v]of Object.entries(api))this.setExport(k,v);},{context});
const module=new vm.SourceTextModule(await fs.readFile(new URL('../internal/nas/web/discovery.mjs',import.meta.url),'utf8'),{context});await module.link(async spec=>{if(spec==='./api.mjs')return dependency;const helper=new vm.SourceTextModule(await fs.readFile(new URL('../internal/nas/web/'+spec.slice(2),import.meta.url),'utf8'),{context});await helper.link(()=>dependency);return helper;});await module.evaluate();
const source={info:{id:'fixture',name:'Fixture'},discovery:{sections:[{id:'one',title:'One'},{id:'two',title:'Two'},{id:'hidden',title:'Hidden'}],selection:{order:['one','two','hidden'],enabled:{one:true,two:true,hidden:false}},defaults:{order:['one','two','hidden'],enabled:{one:true,two:true,hidden:false}}}};
const original=JSON.stringify(source);
module.namespace.editDiscovery(source);assert.equal(calls.length,0);
find('显示 One').checked=false;await find('显示 One').fire('change');await find('上移 Two').fire();
assert.equal(calls.length,0);assert.equal(JSON.stringify(source),original);
await find('保存栏目').fire();assert.equal(calls.length,1);assert.equal(calls[0].route,'plugins');assert.equal(calls[0].input.operation,'discovery');assert.equal(JSON.stringify(calls[0].input.before),JSON.stringify(source.discovery.selection));assert.equal(JSON.stringify(calls[0].input.draft),JSON.stringify({order:['two','one','hidden'],enabled:{one:false,two:true,hidden:false}}));assert.equal(refreshes,1);assert.equal(dialog.open,false);
console.log('PASS actual discovery editor: opening/toggling/reordering performs no source or HTTP calls; save sends immutable before plus edited draft');
calls=[];module.namespace.editDiscovery(source);find('显示 Hidden').checked=true;await find('显示 Hidden').fire('change');await find('恢复默认').fire();assert.equal(find('显示 Hidden').checked,false);await find('取消').fire();assert.equal(calls.length,0);assert.equal(JSON.stringify(source),original);
console.log('PASS reset modifies draft only; cancel makes no persistent request and keeps source bootstrap immutable');
calls=[];respond=async()=>{throw Error('write failed fixture');};module.namespace.editDiscovery(source);await assert.rejects(()=>find('保存栏目').fire(),/write failed/);assert.equal(dialog.open,true);assert.equal(find('保存栏目').disabled,false);dialog.close();
console.log('PASS failed save keeps editor open and re-enables retry, without emitting a refresh/success');
