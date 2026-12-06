/** 山海 Web 应用入口：真实能力导航、用户状态和过期响应抑制。 */
import {
  requestApi,
  sourceApi,
  stateApi,
  events,
  el,
  button,
  toast,
  navigate,
} from "./api.mjs";
import { createHistory } from "./history.mjs";
import { createSuggestions } from "./suggestions.mjs";
import { icon } from "./icons.mjs";
import { sourceNavigation, sourceDefaultRoute, availableRoute, initialSource, createSourceSelection } from "./navigation.mjs";
import { createPlayer } from "./player.mjs";
import { createViews } from "./views.mjs";
import { pluginView, communityView, settingsView } from "./plugins.mjs";
import { applyAppearance } from "./settings-pages.mjs";
const ctx = {
  boot: null,
  state: null,
  source: "local",
  route: { view: "discover" },
  history: createHistory({ view: "discover", source: "local" }),
  epoch: 0,
  player: null,
  searches: new Map(),
};
const view = document.querySelector("#view");
document
  .querySelector("#modal-close")
  .addEventListener("click", () => document.querySelector("#modal").close());
const sourceInfo = () =>
  ctx.boot.sources.find((item) => item.info.id === ctx.source);
const rememberSource = createSourceSelection({
  write: source => stateApi({operation:'settings',settings:{source}},{keepalive:true}),
  onError: error => toast('信息源选择未保存：'+error.message),
});
const navigation = () => {
  const nav = document.querySelector("#navigation");
  nav.replaceChildren();
  for (const item of sourceNavigation(sourceInfo())) {
    const active = item.route.view
      ? ctx.route.view === item.route.view
      : ctx.route.method === item.route.method && ctx.route.page === item.route.page;
    const entry = button("", () => navigate(item.route), active ? "active" : "");
    entry.append(icon(item.key), el("span", "", item.title));
    entry.setAttribute("aria-current", active ? "page" : "false");
    nav.append(entry);
  }
  const lastSearch = ctx.searches.get(ctx.source);
  if (lastSearch) {
    const entry = button("", () => navigate(lastSearch), ctx.route.method === "search" ? "active" : "");
    entry.append(icon("search"), el("span", "", "搜索结果")); nav.append(entry);
  }
  const tabs = document.querySelector("#source-tabs");
  tabs.replaceChildren();
  for (const item of ctx.boot.sources) {
    if (!item.enabled) continue;
    const tab = button(item.info.name, () => navigate({ ...sourceDefaultRoute(item), source: item.info.id }), ctx.source === item.info.id ? "active" : "");
    tab.setAttribute("role", "tab");
    tab.setAttribute("aria-selected", String(ctx.source === item.info.id));
    tabs.append(tab);
  }
  document.querySelector("#back").disabled = !ctx.history.canBack;
  document.querySelector("#forward").disabled = !ctx.history.canForward;
  for (const [id, active] of [["open-plugins", ["plugins", "community"].includes(ctx.route.view)], ["open-settings", ctx.route.view === "settings"]]) document.querySelector("#" + id).classList.toggle("active", active);
  const searchable = Boolean(sourceInfo()?.can.includes("search"));
  for (const selector of ["#query", "#search-kind", "#search-form button"]) document.querySelector(selector).disabled = !searchable;
};
let playlistGeneration = 0;
const refreshPlaylists = async () => {
  const epoch = ++playlistGeneration, source = ctx.source, target = document.querySelector("#sidebar-playlists");
  target.replaceChildren();
  if (!sourceInfo()?.can.includes("playlists")) return;
  try {
    const lists = await sourceApi(source, "playlists");
    if (epoch !== playlistGeneration || source !== ctx.source) return;
    for (const [name, selected] of [["我的歌单", (lists || []).filter(item => item.mine)], ["收藏歌单", (lists || []).filter(item => !item.mine)]]) {
      if (!selected.length) continue;
      const group = el("details", "sidebar-group"); group.open = true;
      group.append(el("summary", "", name));
      for (const item of selected) {
        const entry = button(item.name, () => navigate({ source, method: "playlist", id: item.id }));
        entry.setAttribute("title", item.name); group.append(entry);
      }
      target.append(group);
    }
  } catch (error) { if (epoch === playlistGeneration) target.append(button("重新读取歌单", refreshPlaylists)); }
};
const refresh = async () => {
  const boot = await requestApi("bootstrap");
  if(!ctx.boot)ctx.source=initialSource(boot.sources,boot.state.settings)?.info.id||'local';
  ctx.boot = boot;
  ctx.state = boot.state;
  applyAppearance(ctx.state.settings);
  ctx.player?.refreshSources();
  const source = document.querySelector("#source");
  source.replaceChildren();
  for (const item of boot.sources) {
    if (!item.enabled) continue;
    const option = el("option", "", item.info.name);
    option.value = item.info.id;
    source.append(option);
  }
  if (!boot.sources.some((item) => item.enabled && item.info.id === ctx.source))
    ctx.source = "local";
  source.value = ctx.source;
  const searchable=sourceInfo()?.can.includes("search");
  document.querySelector("#query").disabled=!searchable;
  document.querySelector("#search-kind").disabled=!searchable;
  document.querySelector("#search-form button").disabled=!searchable;
  document.querySelector("#connection").textContent = boot.version;
  navigation();
  void refreshPlaylists();
};
let disposeView = () => {};
const render = async (route = ctx.route, push = true) => {
  disposeView(); disposeView = () => {};
  const epoch = ++ctx.epoch;
  route = availableRoute({ ...route, source: route.source || ctx.source }, ctx.boot.sources);
  if (push) ctx.history.open(route);
  const sourceChanged = route.source !== ctx.source;
  ctx.source = route.source;
  ctx.route = route;
  if(sourceChanged){ctx.state.settings.source=ctx.source;void rememberSource(ctx.source);}
  if (route.method === "search") ctx.searches.set(ctx.source, route);
  if (route.method === "search" || sourceChanged) document.querySelector("#query").value = route.query || "";
  document.querySelector("#source").value = ctx.source;
  if (sourceChanged) { suggestions.dismiss(); void refreshPlaylists(); }
  navigation();
  document.body.classList.remove("sidebar-open");
  document.querySelector("#sidebar-toggle").setAttribute("aria-expanded", "false");
  view.replaceChildren(el("div", "empty", "正在读取…"));
  const next = el("div");
  try {
    if (route.view === "plugins") await pluginView(ctx, next, refresh);
    else if (route.view === "community") await communityView(ctx, next);
    else if (route.view === "settings") {
      view.replaceChildren(next);
      await settingsView(ctx, next);
    }
    else {
      const controller = createViews(ctx, next, epoch);
      disposeView = () => controller.dispose?.();
      await controller.render(route);
    }
    if (epoch !== ctx.epoch) return;
    view.replaceChildren(next);
  } catch (error) {
    if (epoch !== ctx.epoch) return;
    disposeView(); disposeView = () => {};
    next.replaceChildren(
      el("div", "empty", error.message),
      button("重试", () => render(route, false)),
    );
    if (ctx.source !== "local" && (sourceInfo()?.can.includes("signIn") || sourceInfo()?.info.settings?.length))
      next.append(button("设置 / 登录", () => navigate({view:"settings",plugin:ctx.source})));
    view.replaceChildren(next);
  }
};
events.addEventListener("navigate", (event) => {
  void render(event.detail).catch((error) => toast(error.message));
});
events.addEventListener("track-menu", event => {
  void createViews(ctx, view, ctx.epoch).moreTrack(event.detail).catch(error => toast(error.message));
});
events.addEventListener("source-like", event => {
  if (ctx.route.source === event.detail.source && ctx.route.method === "liked")
    void render(ctx.route, false).catch(error => toast(error.message));
});
events.addEventListener("track", () => {
  if (ctx.route.view === "now") void render(ctx.route, false).catch(error => toast(error.message));
});
events.addEventListener("radio", () => {
  if (ctx.player && ctx.route.view === "now") void render(ctx.route, false).catch(error => toast(error.message));
});
events.addEventListener("refresh", () =>
  refresh()
    .then(() => render(ctx.route, false))
    .catch((error) => toast(error.message)),
);
document.querySelector("#source").addEventListener("change", (event) => {
  const item = ctx.boot.sources.find(item => item.info.id === event.target.value);
  navigate({ ...sourceDefaultRoute(item), source: item.info.id });
});
document.querySelector("#sidebar-toggle").addEventListener("click", () => {
  const open = document.body.classList.toggle("sidebar-open");
  document.querySelector("#sidebar-toggle").setAttribute("aria-expanded", String(open));
});
document.querySelector("#sidebar-scrim").addEventListener("click", () => {
  document.body.classList.remove("sidebar-open");
  document.querySelector("#sidebar-toggle").setAttribute("aria-expanded", "false");
});
document.querySelector("#open-plugins").addEventListener("click", () => navigate({ view: "plugins" }));
document.querySelector("#open-settings").addEventListener("click", () => navigate({ view: "settings" }));
document.querySelector("#back").addEventListener("click", () => { if (ctx.history.canBack) void render(ctx.history.back(), false); });
document.querySelector("#forward").addEventListener("click", () => { if (ctx.history.canForward) void render(ctx.history.forward(), false); });
document.querySelector("#refresh").addEventListener("click", () => {
  void refresh()
    .then(() => render(ctx.route, false))
    .catch((error) => toast(error.message));
});
const queryInput = document.querySelector("#query"), suggestionsList = document.querySelector("#suggestions");
let suggestionIndex = -1, suggestionValues = [];
const search = (query = queryInput.value.trim()) => {
  suggestions.dismiss();
  if (query) { queryInput.value = query; navigate({ method: "search", query, kind: document.querySelector("#search-kind").value, offset: 0 }); }
};
const suggestions = createSuggestions({
  request: (source, query) => sourceApi(source, "suggest", { query }),
  publish: (items) => {
    suggestionValues = items; suggestionIndex = -1; suggestionsList.replaceChildren();
    queryInput.setAttribute("aria-expanded", String(Boolean(items.length))); queryInput.removeAttribute("aria-activedescendant");
    items.forEach((value, index) => {
      const item = button(value, () => search(value)); item.id = "suggestion-" + index; item.setAttribute("role", "option"); item.setAttribute("aria-selected", "false"); suggestionsList.append(item);
    });
    suggestionsList.classList.toggle("hidden", !items.length);
  },
});
queryInput.addEventListener("input", () => {
  if (sourceInfo()?.can.includes("suggest")) suggestions.change(ctx.source, queryInput.value);
  else suggestions.dismiss();
});
queryInput.addEventListener("keydown", (event) => {
  if (event.key === "Escape") { suggestions.dismiss(); return; }
  if (event.key === "Enter" && suggestionIndex >= 0) { event.preventDefault(); search(suggestionValues[suggestionIndex]); return; }
  if (!["ArrowDown", "ArrowUp"].includes(event.key) || !suggestionValues.length) return;
  event.preventDefault(); suggestionIndex = (suggestionIndex + (event.key === "ArrowDown" ? 1 : -1) + suggestionValues.length) % suggestionValues.length;
  [...suggestionsList.children].forEach((item, index) => item.setAttribute("aria-selected", String(index === suggestionIndex)));
  queryInput.setAttribute("aria-activedescendant", "suggestion-" + suggestionIndex);
});
document.addEventListener("pointerdown", (event) => { if (!document.querySelector("#search-form").contains(event.target)) suggestions.dismiss(); });
document.querySelector("#search-form").addEventListener("submit", (event) => { event.preventDefault(); search(); });
document.addEventListener("keydown", (event) => {
  if (event.defaultPrevented) return;
  const editable = event.target.closest("input, textarea, select, [contenteditable=true]");
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "f") { event.preventDefault(); queryInput.focus(); queryInput.select(); }
  else if ((event.metaKey || event.altKey) && ["[", "]", "ArrowLeft", "ArrowRight"].includes(event.key) && !editable) {
    event.preventDefault(); document.querySelector(["[", "ArrowLeft"].includes(event.key) ? "#back" : "#forward").click();
  } else if (event.code === "Space" && !editable && !event.target.closest("button, a, summary, [role=button], [role=menuitem]") && !document.querySelector("dialog[open]")) { event.preventDefault(); document.querySelector("#play-pause").click(); }
});
try {
  await refresh();
  ctx.player = createPlayer(ctx);
  const initial={ ...sourceDefaultRoute(sourceInfo()), source: ctx.source };
  ctx.history=createHistory(initial);
  await render(initial, false);
  await Promise.resolve(ctx.player.restore()).catch((error) => toast("播放位置未恢复：" + error.message));
} catch (error) {
  view.replaceChildren(el("div", "empty", error.message));
  toast(error.message);
}
