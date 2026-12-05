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
import { createPlayer } from "./player.mjs";
import { createViews } from "./views.mjs";
import { pluginView, settingsView } from "./plugins.mjs";
const ctx = {
  boot: null,
  state: null,
  source: "local",
  route: { view: "discover" },
  stack: [],
  epoch: 0,
  player: null,
};
const view = document.querySelector("#view");
document
  .querySelector("#modal-close")
  .addEventListener("click", () => document.querySelector("#modal").close());
const sourceInfo = () =>
  ctx.boot.sources.find((item) => item.info.id === ctx.source);
const navigation = () => {
  const nav = document.querySelector("#navigation");
  nav.replaceChildren();
  const items = [
    ["discover", "发现", "home"],
    ["library", "资料库"],
    ["liked", "源内收藏", "liked"],
    ["playlists", "源内歌单", "playlists"],
    ["recent", "最近播放", "recent"],
    ["shows", "播客", "shows"],
    ["stations", "电台", "stations"],
    ["resource", "资源库", "resourceLibrary"],
    ["plugins", "插件中心"],
    ["settings", "设置"],
  ];
  for (const [key, label, cap] of items) {
    if (cap && !sourceInfo()?.can.includes(cap)) continue;
    const node = button(
      label,
      () => navigate({ view: key }),
      ctx.route.view === key ? "active" : "",
    );
    nav.append(node);
  }
  for (const item of sourceInfo()?.info.navigation || []) {
    if (item.page)
      nav.append(
        button(item.title, () =>
          navigate({ method: "browse", page: item.page }),
        ),
      );
    else if (item.builtin && sourceInfo().can.includes(item.builtin))
      nav.append(button(item.title, () => navigate({ method: item.builtin })));
  }
};
const refresh = async () => {
  const boot = await requestApi("bootstrap");
  ctx.boot = boot;
  ctx.state = boot.state;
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
  document.querySelector("#connection").textContent = `NAS · ${boot.version}`;
  navigation();
};
const render = async (route = ctx.route, push = true) => {
  const epoch = ++ctx.epoch;
  if (push && ctx.route !== route) ctx.stack.push(ctx.route);
  ctx.route = route;
  navigation();
  view.replaceChildren(el("div", "empty", "正在读取…"));
  const next = el("div");
  try {
    if (route.view === "plugins") await pluginView(ctx, next, refresh);
    else if (route.view === "settings") await settingsView(ctx, next);
    else await createViews(ctx, next, epoch).render(route);
    if (epoch !== ctx.epoch) return;
    view.replaceChildren(next);
  } catch (error) {
    if (epoch !== ctx.epoch) return;
    next.replaceChildren(
      el("div", "empty", error.message),
      button("重试", () => render(route, false)),
    );
    view.replaceChildren(next);
  }
};
events.addEventListener("navigate", (event) => {
  void render(event.detail).catch((error) => toast(error.message));
});
events.addEventListener("refresh", () =>
  refresh()
    .then(() => render(ctx.route, false))
    .catch((error) => toast(error.message)),
);
document.querySelector("#source").addEventListener("change", async (event) => {
  ctx.source = event.target.value;
  ctx.stack = [];
  await render({ view: "discover" }, false);
});
document.querySelector("#back").addEventListener("click", () => {
  const previous = ctx.stack.pop();
  if (previous) void render(previous, false);
});
document.querySelector("#refresh").addEventListener("click", () => {
  void refresh()
    .then(() => render(ctx.route, false))
    .catch((error) => toast(error.message));
});
document.querySelector("#search-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const query = document.querySelector("#query").value.trim();
  if (query)
    navigate({
      method: "search",
      query,
      kind: document.querySelector("#search-kind").value,
      offset: 0,
    });
});
try {
  await refresh();
  ctx.player = createPlayer(ctx);
  await render({ view: "discover" }, false);
  await ctx.player.restore();
} catch (error) {
  view.replaceChildren(el("div", "empty", error.message));
  toast(error.message);
}
