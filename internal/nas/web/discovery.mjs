/** 编辑来源独立首页栏目；只保存真实差异，取消不写入，未开启栏目不会因打开编辑器而加载。 */
import { requestApi, events, el, button, showModal, onModalEnd, toast } from "./api.mjs";
import { bindReorder } from "./reorder.mjs";
const copy = (selection) => ({ order: [...selection.order], enabled: { ...selection.enabled } });
export const editDiscovery = (source) => {
  const config=source.discovery;
  if (!config?.sections?.length) return;
  const before=copy(config.selection);
  let draft=copy(before),busy=false,closed=false;
  const content=el("div"),list=el("div","section"),actions=el("div","actions");
  content.append(el("h2","",`${source.info.name} · 首页栏目`));
  const save=button("保存栏目",async()=>{
    if (busy||closed) return;
    busy=true;save.disabled=true;reset.disabled=true;save.textContent="正在保存…";render();
    try {
      await requestApi("plugins",{operation:"discovery",id:source.info.id,...(source.context?{context:source.context}:{}),before,draft:copy(draft)});
      if (!closed) document.querySelector("#modal").close();
      events.dispatchEvent(new Event("refresh"));toast("首页栏目已保存");
    } finally {busy=false;save.disabled=false;reset.disabled=false;save.textContent="保存栏目";if(!closed)render();}
  },"primary");
  const reset=button("恢复默认",()=>{if(busy)return;draft=copy(config.defaults);render();});
  let disposeOrder;
  const render=()=>{
    disposeOrder?.();
    list.replaceChildren();
    const entries=[];
    for (const [index,id] of draft.order.entries()) {
      const section=config.sections.find((item)=>item.id===id);if(!section)continue;
      const row=el("div","discovery-row"),label=el("label","discovery-label"),toggle=el("input");
      toggle.type="checkbox";toggle.checked=Boolean(draft.enabled[id]);toggle.disabled=busy;
      toggle.setAttribute("aria-label",`显示 ${section.title}`);
      toggle.addEventListener("change",()=>{draft.enabled[id]=toggle.checked;});
      label.append(toggle,el("span","",section.title));
      const move=(offset)=>{const next=index+offset;if(busy||next<0||next>=draft.order.length)return;[draft.order[index],draft.order[next]]=[draft.order[next],draft.order[index]];render();};
      const up=button("↑",()=>move(-1)),down=button("↓",()=>move(1));
      up.setAttribute("aria-label",`上移 ${section.title}`);down.setAttribute("aria-label",`下移 ${section.title}`);
      up.disabled=busy||index===0;down.disabled=busy||index===draft.order.length-1;
      row.append(label,up,down);list.append(row);
      entries.push({id,name:section.title,row});
    }
    disposeOrder=bindReorder({entries,current:()=>!busy&&!closed,move:(from,to)=>{
      const a=draft.order.indexOf(from),b=draft.order.indexOf(to);
      if(a<0||b<0)return;
      draft.order.splice(b,0,...draft.order.splice(a,1));render();
    }});
  };
  actions.append(reset,save,button("取消",()=>document.querySelector("#modal").close()));
  content.append(list,actions);render();showModal(content);onModalEnd(()=>{closed=true;disposeOrder?.();});
};
