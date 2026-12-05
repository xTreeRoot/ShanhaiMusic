/** 实际对话框工具的关闭事件迟到回归，防止旧预览泄漏或取消后来打开的内容。 */
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import vm from 'node:vm';
const modal=new EventTarget();modal.open=false;modal.showModal=()=>modal.open=true;modal.close=()=>{modal.open=false;queueMicrotask(()=>modal.dispatchEvent(new Event('close')));};
let content;const document={querySelector:s=>s==='#modal'?modal:{replaceChildren:n=>content=n}};
const context=vm.createContext({Event,EventTarget,document,console,setTimeout,clearTimeout});
const m=new vm.SourceTextModule(await fs.readFile(new URL('../internal/nas/web/api.mjs',import.meta.url),'utf8'),{context});await m.link(()=>{});await m.evaluate();
const done=[];m.namespace.showModal('first');m.namespace.onModalEnd(()=>done.push('first'));modal.close();m.namespace.showModal('second');m.namespace.onModalEnd(()=>done.push('second'));await Promise.resolve();await Promise.resolve();
assert.equal(content,'second');assert.deepEqual(done,['first'],'closed content must release even when the next dialog opens before queued close event');modal.close();await Promise.resolve();assert.deepEqual(done,['first','second']);
m.namespace.showModal('third');m.namespace.onModalEnd(()=>done.push('third'));m.namespace.showModal('fourth');assert.equal(done.at(-1),'third');
console.log('PASS actual modal replace/queued-close: old task released exactly once; late close never cancels newly opened content');
