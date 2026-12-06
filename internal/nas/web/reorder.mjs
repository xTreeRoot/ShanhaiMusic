/** 仅同一列表中的拖拽排序；键盘及触屏按钮走相同提交函数，不解析外部拖拽数据。 */
import { button, toast } from "./api.mjs";
export const bindReorder = ({ entries, move, current = () => true }) => {
  let dragged = null, busy = false, disposed = false;
  const valid = () => !disposed && current();
  const clear = () => { dragged = null; for (const item of entries) item.row.classList.remove("drop-target", "dragging"); };
  const commit = async (from, to) => {
    if (!valid() || busy || from === to || !entries.some(item => item.id === from) || !entries.some(item => item.id === to)) return;
    busy = true; clear();
    try { await move(from, to); } finally { busy = false; }
  };
  for (const [index, item] of entries.entries()) {
    const handle = button("⠿", () => {}, "reorder-handle");
    handle.draggable = true;
    handle.setAttribute("aria-label", `排序 ${item.name}`);
    const start = event => {
      const control = event.target?.closest?.("button,input,select,textarea,a,summary");
      if (control && control !== handle) { event.preventDefault(); return; }
      if (!valid() || busy) { event.preventDefault(); return; }
      dragged = item.id; item.row.classList.add("dragging");
      if (event.dataTransfer) { event.dataTransfer.effectAllowed = "move"; event.dataTransfer.setData("text/plain", "shanhai-order"); }
      event.stopPropagation();
    };
    handle.addEventListener("dragstart", start);
    item.row.draggable = true;
    item.row.addEventListener("dragstart", start);
    handle.addEventListener("dragend", clear);
    item.row.addEventListener("dragend", clear);
    handle.addEventListener("keydown", event => {
      if (!event.altKey || !["ArrowUp", "ArrowDown"].includes(event.key)) return;
      event.preventDefault(); event.stopPropagation();
      const target = entries[index + (event.key === "ArrowUp" ? -1 : 1)];
      if (target) void commit(item.id, target.id).catch(error => toast(error.message));
    });
    item.row.addEventListener("dragover", event => {
      if (!valid() || busy || dragged === null || dragged === item.id) return;
      event.preventDefault(); if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
      for (const entry of entries) entry.row.classList.toggle("drop-target", entry === item);
    });
    item.row.addEventListener("drop", event => {
      if (dragged === null || !valid()) return;
      event.preventDefault(); event.stopPropagation();
      void commit(dragged, item.id).catch(error => toast(error.message));
    });
    item.row.prepend(handle);
  }
  return () => { disposed = true; clear(); };
};
