/** 按桌面资料库顺序生成来源导航，工具项固定留在侧边栏底部。 */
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
  entries.splice(0, 0, { key: "library", title: "资料库", route: { view: "library" } });
  return entries;
};

/** 来源没有首页时进入它真实声明的目录或可用页面，不伪装成未安装插件。 */
export const sourceDefaultRoute = (source) => {
  if (source?.can.includes("home")) return { view: "discover" };
  const entries=sourceNavigation(source);
  return entries.find((item)=>item.key.startsWith("page:"))?.route || entries.find((item)=>item.key!=="library")?.route || { view: "library" };
};

/** 来源失效时仅退出它的目录；插件管理等应用页面不应跟着被踢回首页。 */
export const availableRoute = (route, sources) => {
  if (sources.some(item => item.enabled !== false && item.info.id === route.source)) return {...route};
  const independent = ["plugins", "community", "settings", "library", "now"].includes(route.view) || route.method === "fusion";
  const fallback = sources.find(item => item.info.id === "local");
  return {...(independent ? route : sourceDefaultRoute(fallback)), source: "local"};
};

/** 与桌面 settings.Source 一致：重启恢复可用来源及其默认页，不恢复上次详情或自动播放。 */
export const initialSource = (sources, settings = {}) =>
  sources.find(item => item.enabled !== false && item.info.id === settings?.source) ||
  sources.find(item => item.enabled !== false && item.info.id === 'local') ||
  sources.find(item => item.enabled !== false);

/** 来源偏好按选择顺序保存，旧请求失败不能盖住后来的成功选择。 */
export const createSourceSelection = ({write,onError}) => {
  let tail=Promise.resolve(),generation=0;
  return source => {
    const epoch=++generation;
    tail=tail.catch(()=>{}).then(()=>write(source));
    void tail.catch(error=>{if(epoch===generation)onError(error);});
    return tail;
  };
};
