/** 侧栏歌单本地排序：来源/账号上下文绑定；只调用宿主偏好接口，不改平台歌单。 */
import { sourceApi, el, button, navigate } from "./api.mjs";
import { bindReorder } from "./reorder.mjs";
export const renderSidebarPlaylists = ({ target, source, context, lists, current, refresh }) => {
  const dispose = [];
  for (const [name, selected] of [["我的歌单", (lists || []).filter(item => item.mine)], ["收藏歌单", (lists || []).filter(item => !item.mine)]]) {
    if (!selected.length) continue;
    const group = el("details", "sidebar-group"); group.open = true;
    group.append(el("summary", "", name));
    const move = async (id, to) => {
      if (!current()) return;
      await sourceApi(source, "sidebarPlaylistMove", { id, target:to, context });
      if (current()) await refresh();
    };
    const entries = [];
    for (const [index, item] of selected.entries()) {
      const row = el("div", "sidebar-playlist-row");
      const entry = button(item.name, () => { if (current()) navigate({source,method:"playlist",id:item.id}); });
      entry.setAttribute("title", item.name); entry.className = "sidebar-playlist-link";
      const up=button("↑",()=>move(item.id,selected[index-1]?.id),"sidebar-order-button");
      const down=button("↓",()=>move(item.id,selected[index+1]?.id),"sidebar-order-button");
      up.setAttribute("aria-label",`上移歌单 ${item.name}`);down.setAttribute("aria-label",`下移歌单 ${item.name}`);
      up.disabled=index===0;down.disabled=index===selected.length-1;
      row.append(entry,up,down);group.append(row);entries.push({id:item.id,name:item.name,row});
    }
    dispose.push(bindReorder({entries,move,current})); target.append(group);
  }
  return () => dispose.forEach(stop=>stop());
};
