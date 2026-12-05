/** 插件权限审阅、账号登录和 NAS 用户设置；所有操作复用桌面真实宿主。 */
import {
  requestApi,
  sourceApi,
  stateApi,
  events,
  navigate,
  el,
  button,
  toast,
  showModal,
  onModalEnd,
  ask,
  confirmAction,
} from "./api.mjs";
import { editDiscovery } from "./discovery.mjs";
const section = (target, title) => {
  const node = el("section", "section");
  node.append(el("h2", "", title));
  target.append(node);
  return node;
};
const capabilityNames = [
  ["home", "首页"], ["browse", "目录"], ["search", "搜索"],
  ["stream", "播放"], ["video", "视频"], ["playlists", "歌单"],
  ["liked", "收藏"], ["lyrics", "歌词"], ["comments", "评论"],
  ["shows", "播客"], ["stations", "电台"], ["resourceLibrary", "资源库"],
  ["signIn", "账号"],
];
export const review = async (pending, onInstalled) => {
  const content = el("div");
  content.append(el("h2", "", `安装 ${pending.manifest.name}`),
    el("p", "subtitle", `版本 ${pending.manifest.version || "未声明"} · ${pending.manifest.id}`),
    el("h3", "", "请求的权限"),
    el("pre", "", JSON.stringify({ permissions: pending.manifest.permissions, requestHeaders: pending.requestHeaderScopes || [] }, null, 2)),
    el("p", "subtitle", pending.manifest.permissions?.network?.includes("*") ? "该插件申请访问任意网络主机，只安装你信任的插件。" : "网络主机：" + ((pending.manifest.permissions?.network || []).join("、") || "无额外网络域")),
    pending.processPermissionRequiresOptIn ? el("p", "subtitle", "声明的程序：" + pending.manifest.permissions.process.join("、") + "。安装不会授权执行，需另行明确允许。") : el("p", "subtitle", "插件在运行山海的设备上安装和执行，账号与设置保存在独立插件数据中。"),
    pending.manifest.permissions?.torrent ? el("p", "danger", "当前包未提供 BT 引擎，不能安装需要 torrent 的插件。") : el("p", "subtitle", "升级保留插件账号和数据。"));
  let finished = false, installing = false, closed = false, discard;
  const abandon = () => discard ||= requestApi("plugins", { operation: "discard", ticket: pending.ticket });
  const install = button("确认权限并安装", async () => {
    if (installing || closed) return;
    installing = true; install.disabled = true; cancel.disabled=true; install.textContent="正在安装…";
    try {
      await requestApi("plugins", { operation: "install", ticket: pending.ticket, permissionsSHA256: pending.permissionsSHA256 });
      finished = true;
      if (!closed) document.querySelector("#modal").close();
      events.dispatchEvent(new Event("refresh")); toast("插件已安装");
      if (!closed && onInstalled) onInstalled();
    } catch (error) {
      if (closed) await abandon();
      throw error;
    } finally { installing = false; install.disabled = !pending.supported; cancel.disabled=false; install.textContent="确认权限并安装"; }
  }, "primary");
  install.disabled = !pending.supported;
  const controls = el("div", "actions");
  const cancel = button("放弃安装", async () => { await abandon(); if (!closed) document.querySelector("#modal").close(); });
  controls.append(install, cancel);
  content.append(controls); showModal(content);
  onModalEnd(() => { closed = true; if (!finished && !installing) void abandon().catch((error) => toast(error.message)); });
};

export const signIn = async (source) => {
  const content = el("div"), status = el("p", "subtitle", "正在请求登录方式…"), qr = el("img");
  qr.width = qr.height = 240; qr.alt = "信息源登录二维码"; qr.classList.add("hidden");
  content.append(el("h2", "", "登录信息源"), status, qr); showModal(content);
  let closed = false, done = false, timer, id;
  const cancel = () => id && requestApi("signin", { source, cancel: true, id });
  const detach = onModalEnd(() => { closed = true; clearTimeout(timer); if (!done) void Promise.resolve(cancel()).catch((error) => toast(error.message)); });
  const poll = async () => {
    if (closed || done) return;
    try {
      const state = await requestApi(`signin?source=${encodeURIComponent(source)}&id=${encodeURIComponent(id)}`);
      if (closed || done) return;
      if (state.id !== id) { done = true; status.textContent = "本次登录已被替换，请重新开始。"; detach(); return; }
      status.textContent = state.prompt?.text || state.error || state.status;
      if (state.prompt?.qr) { qr.src = new URL(`./api/signin-qr?source=${encodeURIComponent(source)}&id=${encodeURIComponent(id)}`, document.baseURI).href; qr.classList.remove("hidden"); }
      else { qr.classList.add("hidden"); qr.removeAttribute("src"); }
      if (state.status === "complete") { done = true; status.textContent = `已登录：${state.account?.name || "账号"}`; events.dispatchEvent(new Event("refresh")); detach(); }
      else if (["error", "canceled"].includes(state.status)) { done = true; detach(); }
      else timer = setTimeout(poll, 1200);
    } catch (error) { if (!closed) status.textContent = error.message; done = true; detach(); await Promise.resolve(cancel()).catch(() => {}); }
  };
  try {
    const started = await requestApi("signin", { source }); id = started.id;
    if (closed) { await cancel(); return; }
    await poll();
  } catch (error) { done = true; detach(); if (!closed) status.textContent = error.message; }
};

const openReview = async (ctx, fetchPending, installed) => {
  const epoch = ctx.epoch;
  const pending = await fetchPending();
  if (ctx.epoch !== epoch) { await requestApi("plugins", {operation:"discard",ticket:pending.ticket}); return; }
  await review(pending, installed);
};
export const pluginView = async (ctx, target) => {
  target.append(el("div", "eyebrow", "外部信息源"), el("h1", "", "插件中心"));
  const installed = ctx.boot.sources.filter((item) => item.info.id !== "local");
  const actions = el("div", "actions");
  const zip = el("input", "hidden");
  zip.type = "file"; zip.accept = ".zip"; zip.setAttribute("aria-label", "选择插件ZIP");
  zip.addEventListener("change", async () => {
    if (!zip.files[0]) return;
    try { const form = new FormData(); form.append("file", zip.files[0]); await openReview(ctx, () => requestApi("plugins/upload", form)); }
    catch (error) { toast(error.message); }
    finally { zip.value = ""; }
  });
  actions.append(
    button("发现社区插件", () => navigate({ view: "community", query: "", page: 1 }), "primary"),
    button("从 GitHub 安装", async () => { const repo = await ask("GitHub 仓库 owner/repo"); if (repo) await openReview(ctx, () => requestApi("plugins", { operation: "fetch", repo })); }),
    button("安装 ZIP", () => zip.click()), zip,
  );
  target.append(actions);
  if (!installed.length) {
    const empty = el("section", "panel section");
    empty.append(
      el("h2", "", "还没有安装信息源"),
      el("p", "subtitle", "先从社区发现外部信息源，查看权限后安装；也可以输入 GitHub 仓库或导入插件 ZIP。"),
      button("浏览社区插件", () => navigate({ view: "community", query: "", page: 1 }), "primary"),
    );
    target.append(empty);
  }
  const grid = el("div", "settings-grid section");
  for (const [index,item] of installed.entries()) {
    const box = el("article", "panel plugin");
    const origin = item.origin?.repo ? "GitHub · " + item.origin.repo : "本地插件 ZIP";
    box.append(el("h2", "", item.info.name),
      el("span", "badge", (item.info.version || "未声明版本") + " · " + (item.enabled ? "已启用" : "已停用")),
      el("p", "subtitle", origin));
    const caps = el("div", "actions");
    for (const pair of capabilityNames) if (item.can.includes(pair[0])) caps.append(el("span", "badge", pair[1]));
    box.append(caps);
    const controls = el("div", "actions");
    controls.append(button(item.enabled ? "停用" : "启用", async () => {
      await requestApi("plugins", { operation: "enabled", id: item.info.id, enabled: !item.enabled });
      events.dispatchEvent(new Event("refresh"));
    }));
    if (item.origin?.repo) controls.append(button("下载并审查更新", async () =>
      openReview(ctx, () => requestApi("plugins", { operation: "fetch", repo: item.origin.repo })),
    ));
    if (item.permissions?.process?.length && (item.enabled || item.processGranted)) {
      const digest = item.permissionsSHA256;
      controls.append(button(item.processGranted ? "停止允许运行本机程序" : "允许运行本机程序…", async () => {
        if (item.processGranted || await confirmAction(
          "在运行山海的设备上启动此插件声明的程序：" + item.permissions.process.join("、") +
          "。程序拥有运行山海的系统用户可访问的权限。只有信任插件及其来源时才允许。",
        )) {
          await requestApi("plugins", { operation: "processPermission", id: item.info.id, enabled: !item.processGranted, permissionsSHA256: digest });
          events.dispatchEvent(new Event("refresh"));
        }
      }, item.processGranted ? "danger" : ""));
    }
    const up = button("上移", async () => {
      await requestApi("plugins", {operation:"move",id:item.info.id,target:installed[index-1].info.id});
      events.dispatchEvent(new Event("refresh"));
    });
    const down = button("下移", async () => {
      await requestApi("plugins", {operation:"move",id:item.info.id,target:installed[index+1].info.id});
      events.dispatchEvent(new Event("refresh"));
    });
    up.disabled=index===0; down.disabled=index===installed.length-1;
    controls.append(up,down,button("本地改名",async()=>{
      const name=await ask("插件显示名称（留空恢复原名）",item.info.name);
      if(name!==null) {await requestApi("plugins",{operation:"name",id:item.info.id,name});events.dispatchEvent(new Event("refresh"));}
    }));
    if (item.can.includes("home") && item.discovery?.sections?.length) controls.append(button("首页栏目",()=>editDiscovery(item)));
    controls.append(
      button("设置 / 账号", () => navigate({ view: "settings", plugin: item.info.id })),
      button("移除代码", async () => {
        if (await confirmAction("移除“" + item.info.name + "”代码？该用户的 host.storage、账号和资料库会保留。")) {
          await requestApi("plugins", { operation: "remove", id: item.info.id });
          events.dispatchEvent(new Event("refresh"));
        }
      }, "danger"),
    );
    box.append(controls);
    const details = el("details");
    details.append(el("summary", "", "能力和声明权限"));
    details.append(el("pre", "", JSON.stringify({
      capabilities: item.can,
      permissions: item.permissions,
      requestHeaders: item.requestHeaderScopes || [],
      processGranted: Boolean(item.processGranted),
    }, null, 2)));
    box.append(details);
    grid.append(box);
  }
  if (installed.length) target.append(grid);
};

export const communityView = async (ctx, target) => {
  target.append(el("div", "eyebrow", "桌面同一份维护的 GitHub Stars 列表"), el("h1", "", "发现信息源"));
  const search = el("form", "actions");
  const field = el("input");
  field.type = "search"; field.placeholder = "搜索名称、GitHub 仓库或简介"; field.setAttribute("aria-label", "搜索社区插件");
  field.value = ctx.route.query || "";
  const submit = el("button", "primary", "搜索"); submit.type = "submit";
  search.append(field, submit, button("返回插件中心", () => navigate({ view: "plugins" })));
  target.append(search);
  const status = el("p", "subtitle");
  const grid = el("div", "cards");
  const footer = el("div", "actions");
  target.append(status, grid, footer);
  let query = field.value.trim(), page = Number(ctx.route.page || 1), busy = false, generation = 0;
  const seen = new Set();
  const load = async (reset) => {
    if (busy) return;
    busy = true;
    const current = ++generation;
    if (reset) { page = 1; seen.clear(); grid.replaceChildren(); }
    status.textContent = "正在读取社区插件目录…"; footer.replaceChildren();
    field.disabled = true; submit.disabled = true;
    try {
      const result = await requestApi("plugins/community?query=" + encodeURIComponent(query) + "&page=" + String(page));
      if (current !== generation || ctx.route.view !== "community") return;
      const installed = new Set(ctx.boot.sources.map((source) => source.origin?.repo?.toLowerCase()).filter(Boolean));
      for (const item of result.Listings || []) {
        if (!item.Repo || seen.has(item.Repo.toLowerCase())) continue;
        seen.add(item.Repo.toLowerCase());
        const card = el("article", "card plugin-card");
        card.append(el("strong", "", item.Name || item.Repo), el("small", "", item.Repo), el("p", "subtitle", item.Description || "山海维护的外部插件"));
        const controls = el("div", "actions");
        if (installed.has(item.Repo.toLowerCase())) controls.append(el("span", "badge", "已安装"));
        else controls.append(button("查看权限并安装", async () => {
          try {
            status.textContent = "正在从 GitHub 获取独立插件包…";
            await openReview(ctx, () => requestApi("plugins", { operation: "fetch", repo: item.Repo }), () => navigate({ view: "plugins" }));
          } catch (error) { status.textContent = "没有安装：" + error.message; }
        }));
        if (item.URL && /^https:\/\/github\.com\//i.test(item.URL)) { const link = el("a", "", "GitHub 源码"); link.href = item.URL; link.target = "_blank"; link.rel = "noopener noreferrer"; controls.append(link); }
        card.append(controls); grid.append(card);
      }
      status.textContent = seen.size
        ? "第 " + page + " 页 · 已载入 " + seen.size + " 个候选插件；安装前仍需审阅权限。"
        : (query ? "没有匹配插件。仍可从 GitHub 输入 owner/repo。" : "维护目录当前没有可显示项目；可从 GitHub 输入 owner/repo。");
      if (result.More) footer.append(button("加载更多", async () => { if (busy) return; page += 1; await load(false); }, "primary"));
    } catch (error) {
      if (current !== generation || ctx.route.view !== "community") return;
      status.textContent = "社区目录暂不可用：" + error.message + "。不会自动安装；可返回插件中心输入 GitHub owner/repo。";
      footer.append(button("重试", () => load(reset)));
    } finally {
      if (current === generation) { busy = false; field.disabled = false; submit.disabled = false; }
    }
  };
  search.addEventListener("submit", (event) => { event.preventDefault(); query = field.value.trim(); void load(true); });
  void load(false);
};

export const settingsView = async (ctx, target) => {
  target.append(el("div", "eyebrow", "独立用户空间"), el("h1", "", "设置"));
  const grid = el("div", "settings-grid section");
  target.append(grid);
  const playback = el("div", "panel");
  playback.append(el("h2", "", "播放偏好"));
  for (const [key, label, options] of [
    ["quality", "音频音质", ["standard", "high", "lossless"]],
    ["videoQuality", "视频画质", ["auto", "high", "standard"]],
  ]) {
    const field = el("label", "field", label),
      select = el("select");
    select.setAttribute("aria-label", label);
    for (const value of options) {
      const option = el("option", "", value);
      option.value = value;
      select.append(option);
    }
    select.value = ctx.state.settings[key] || options[0];
    select.addEventListener("change", async () => {
      ctx.state = await stateApi({
        operation: "settings",
        settings: { [key]: select.value },
      });
      toast("设置已保存");
    });
    field.append(select);
    playback.append(field);
  }
  playback.append(
    button("清空本用户播放历史", async () => {
      if (await confirmAction("清空本用户播放历史？不影响源内历史。")) {
        ctx.state = await stateApi({ operation: "clearHistory" });
        toast("本用户历史已清空");
      }
    }),
  );
  grid.append(playback);
  const folders = el("div", "panel");
  folders.append(el("h2", "", "NAS 音频目录"));
  const allowed = await requestApi("folders");
  if (!allowed.roots.length)
    folders.append(
      el(
        "p",
        "subtitle",
        "宿主未授权 NAS 目录。可在资料库上传音频；不会默认读取 NAS 磁盘或继承 OpenList 管理权限。",
      ),
    );
  for (const root of allowed.roots) {
    folders.append(
      button(`添加授权目录 · ${root.name}`, async () => {
        const path = await ask(
          "根目录下的相对路径（留空扫描整个已授权根）",
          "",
        );
        if (path !== null) {
          await requestApi("folders", { root: Number(root.id), path });
          toast("正在扫描授权目录");
        }
      }),
    );
  }
  folders.append(
    button("重新扫描", async () => {
      await requestApi("folders", { rescan: true });
      toast("扫描已启动");
    }),
    el(
      "p",
      "subtitle",
      `已索引 ${allowed.count} 首${allowed.scanning ? " · 扫描中" : ""}`,
    ),
  );
  grid.append(folders);
  for (const item of ctx.boot.sources.filter(
    (item) =>
      item.info.id !== "local" &&
      (!ctx.route.plugin || item.info.id === ctx.route.plugin),
  )) {
    const box = el("section", "panel");
    box.append(el("h2", "", item.info.name));
    if (!item.enabled) {
      box.append(el("p", "subtitle", "插件已停用，启用后可配置和登录。"));
      grid.append(box);
      continue;
    }
    const source = item.info.id;
    if (item.info.playback === "remote" && item.can.includes("remoteDevices")) {
      try {
        const devices = await sourceApi(source, "remoteDevices");
        const deviceActions = el("div", "actions");
        if (!devices?.length) box.append(el("p", "subtitle", "来源没有返回在线播放设备。"));
        for (const device of devices || []) {
          const select = button((device.active ? "当前设备 · " : "切换到 · ") + device.name, async () => {
            await sourceApi(source,"remoteUse",{id:device.id}); toast("播放设备已切换"); events.dispatchEvent(new Event("refresh"));
          });
          select.disabled = Boolean(device.active) || !item.can.includes("remoteUse"); deviceActions.append(select);
        }
        box.append(deviceActions);
      } catch (error) { box.append(el("p","subtitle","播放设备读取失败："+error.message)); }
    }
    const controls = el("div", "actions");
    if (item.can.includes("signIn"))
      controls.append(button("登录", () => signIn(source)));
    if (item.can.includes("account")) {
      try {
        const account = await sourceApi(source, "account");
        box.append(
          el("p", "subtitle", account ? `当前账号：${account.name}` : "未登录"),
        );
      } catch (error) {
        box.append(el("p", "subtitle", error.message));
      }
    }
    if (item.can.includes("signOut"))
      controls.append(
        button("退出（保留登录缓存）", async () => {
          await sourceApi(source, "signOut");
          toast("账号已退出，插件私有存储未被宿主删除");
          events.dispatchEvent(new Event("refresh"));
        }),
      );
    box.append(controls);
    for (const setting of item.info.settings || []) {
      const label = el("label", "field", setting.label);
      let input;
      if (setting.type === "select") {
        input = el("select");
        for (const option of setting.options || []) {
          const node = el("option", "", option.label);
          node.value = option.value;
          input.append(node);
        }
      } else {
        input = el("input");
        input.type =
          setting.type === "password"
            ? "password"
            : setting.type === "boolean"
              ? "checkbox"
              : "text";
      }
      input.setAttribute("aria-label", `${item.info.name} ${setting.label}`);
      const value = await sourceApi(source, "setting", { key: setting.key });
      if (setting.type === "boolean") input.checked = value === "true";
      else input.value = value || "";
      const save = button("保存", async () => {
        await sourceApi(source, "setSetting", {
          key: setting.key,
          value:
            setting.type === "boolean" ? String(input.checked) : input.value,
        });
        toast("插件设置已保存");
      });
      label.append(input, save);
      if (setting.help) label.append(el("small", "subtitle", setting.help));
      box.append(label);
    }
    grid.append(box);
  }
  const limits = el("section", "panel");
  limits.append(
    el("h2", "", "当前 Web 能力边界"),
    el(
      "p",
      "subtitle",
      "托盘 / Dock → 页面播放栏与 Media Session；独立视频窗 → 全屏 / 画中画。原生网页登录 Cookie、BT / VLC 引擎、语音模型、桌面 MCP 和节点同步尚未验收，不以列表界面冒充完整支持。",
    ),
  );
  grid.append(limits);
};
