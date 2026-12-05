/** 按真实来源能力生成导航：内建项有名称兜底，自定义目录保留且不重复内建入口。 */
export const sourceNavigation = (source) => {
  const builtins = [
    ["home", "发现", { view: "discover" }],
    ["liked", "源内收藏", { view: "liked" }],
    ["playlists", "源内歌单", { view: "playlists" }],
    ["recent", "最近播放", { view: "recent" }],
    ["savedAlbums", "收藏专辑", { method: "savedAlbums" }],
    ["shows", "播客", { view: "shows" }],
    ["stations", "电台", { view: "stations" }],
    ["resourceLibrary", "资源库", { view: "resource" }],
  ];
  const declared = source?.info.navigation || [];
  const can = new Set(source?.can || []);
  const entries = [];
  for (const [key, title, route] of builtins) {
    if (can.has(key)) entries.push({ key, title: declared.find((item) => item.builtin === key)?.title || title, route });
  }
  const pages = new Set();
  for (const item of declared) {
    if (!item.page || !can.has("browse") || pages.has(item.page)) continue;
    pages.add(item.page);
    entries.push({ key: "page:" + item.page, title: item.title || item.page, route: { method: "browse", page: item.page } });
  }
  entries.splice(Math.min(1, entries.length), 0, { key: "library", title: "资料库", route: { view: "library" } });
  entries.push({ key: "plugins", title: "插件中心", route: { view: "plugins" } }, { key: "settings", title: "设置", route: { view: "settings" } });
  return entries;
};

/** 来源没有首页时进入它真实声明的目录或可用页面，不伪装成未安装插件。 */
export const sourceDefaultRoute = (source) => {
  if (source?.can.includes("home")) return { view: "discover" };
  const entries=sourceNavigation(source);
  return entries.find((item)=>item.key.startsWith("page:"))?.route || entries.find((item)=>!["library","plugins","settings"].includes(item.key))?.route || { view: "library" };
};
