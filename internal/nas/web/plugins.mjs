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
import { deviceSettings } from "./device-settings.mjs";
import { settingsShell, generalSettings } from "./settings-pages.mjs";
import { showWebLogin } from "./web-login.mjs";
import { editDiscovery } from "./discovery.mjs";
import { bindReorder } from "./reorder.mjs";
const section = (target, title) => {
  const node = el("section", "section");
  node.append(el("h2", "", title));
  target.append(node);
  return node;
};
export const review = async (pending, onInstalled) => {
  const content = el("div");
  const permissions = pending.manifest.permissions || {};
  content.append(el("h2", "", pending.manifest.name));
  const network = el("div", "permission-scope");
  network.append(el("strong", "", "网络"), el("span", "", permissions.network?.length ? permissions.network.join(" · ") : "无"));
  content.append(network);
  for (const [name, values] of Object.entries(permissions).filter(([name]) => name !== "network")) {
    const row = el("div", "permission-scope");
    row.append(el("strong", "", name), el("span", "", Array.isArray(values) ? values.join(" · ") : String(values)));
    content.append(row);
  }
  for (const scope of pending.requestHeaderScopes || []) {
    const row = el("div", "permission-scope");
    row.append(el("strong", "", "请求头"), el("span", "", `${scope.hosts.join(" · ")} · ${scope.headerNames.join(" · ")}`));
    content.append(row);
  }
  if (permissions.network?.includes("*")) content.append(el("p", "danger", "此插件申请访问任意网络主机。"));
  if (permissions.process?.length) content.append(el("p", "danger", `本机程序：${permissions.process.join(" · ")}`));
  if (permissions.torrent && !pending.torrentEngineAvailable) content.append(el("p", "danger", "当前构建未提供 BT 引擎。"));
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
  const content = el("div"), status = el("p", "signin-status", "…"), qr = el("img");
  qr.width = qr.height = 240; qr.alt = "信息源登录二维码"; qr.classList.add("hidden");
  content.append(el("h2", "", "登录信息源"), status, qr); showModal(content);
  let closed = false, done = false, timer, id, webID, endWeb;
  const cancel = () => id && requestApi("signin", { source, cancel: true, id });
  const detach = onModalEnd(() => { closed = true; clearTimeout(timer); endWeb?.(); if (!done) void Promise.resolve(cancel()).catch((error) => toast(error.message)); });
  const poll = async () => {
    if (closed || done) return;
    try {
      const state = await requestApi(`signin?source=${encodeURIComponent(source)}&id=${encodeURIComponent(id)}`);
      if (closed || done) return;
      if (state.id !== id) { done = true; status.textContent = "本次登录已被替换，请重新开始。"; detach(); return; }
      status.textContent = state.prompt?.text || state.error || state.status;
if(state.web && webID!==state.web.id){endWeb?.();webID=state.web.id;endWeb=showWebLogin(source,id,state.web,content);}
      if (state.prompt?.qr) { qr.src = new URL(`./api/signin-qr?source=${encodeURIComponent(source)}&id=${encodeURIComponent(id)}`, document.baseURI).href; qr.classList.remove("hidden"); }
      else { qr.classList.add("hidden"); qr.removeAttribute("src"); }
      if (state.status === "complete") { endWeb?.(); done = true; status.textContent = `已登录：${state.account?.name || "账号"}`; events.dispatchEvent(new Event("refresh")); detach(); }
      else if (["error", "canceled"].includes(state.status)) { endWeb?.(); done = true; detach(); }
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
  const epoch=ctx.epoch;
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
    const empty = el("section", "empty plugin-empty", "尚未安装插件");
    target.append(empty);
  }
  const grid = el("div", "settings-grid section");
  const orderEntries=[];
  for (const [index,item] of installed.entries()) {
    const box = el("article", "panel plugin");
    orderEntries.push({id:item.info.id,name:item.info.name,row:box});
    box.append(el("h2", "", item.info.name),
      el("span", "badge", (item.info.version || "—") + " · " + (item.enabled ? "已启用" : "已停用")));
    box.dataset.origin = item.origin?.repo || "ZIP";
    const controls = el("div", "actions");
    controls.append(button(item.enabled ? "停用" : "启用", async () => {
      await requestApi("plugins", { operation: "enabled", id: item.info.id, enabled: !item.enabled });
      events.dispatchEvent(new Event("refresh"));
    }));
    if (item.origin?.repo) controls.append(button("检查更新", async () =>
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
    controls.append(up,down,button("改名",async()=>{
      const name=await ask("插件显示名称（留空恢复原名）",item.info.name);
      if(name!==null) {await requestApi("plugins",{operation:"name",id:item.info.id,name});events.dispatchEvent(new Event("refresh"));}
    }));
    if (item.can.includes("home") && item.discovery?.sections?.length) controls.append(button("首页栏目",()=>editDiscovery(item)));
    controls.append(
      button("设置", () => navigate({ view: "settings", plugin: item.info.id })),
      button("移除", async () => {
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
  bindReorder({entries:orderEntries,current:()=>ctx.epoch===epoch,move:async(id,targetId)=>{
    await requestApi("plugins",{operation:"move",id,target:targetId});
    if(ctx.epoch===epoch)events.dispatchEvent(new Event("refresh"));
  }});
  if (installed.length) target.append(grid);
};

export const communityView = async (ctx, target) => {
  const search = el("form", "actions");
  const field = el("input");
  field.type = "search"; field.placeholder = "搜索社区插件"; field.setAttribute("aria-label", "搜索社区插件");
  field.value = ctx.route.query || "";
  const submit = el("button", "primary", "搜索"); submit.type = "submit";
  search.append(field, submit, button("返回插件中心", () => navigate({ view: "plugins" })));
  target.append(search);
  const status = el("p", "community-status");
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
    status.textContent = "正在读取…"; footer.replaceChildren();
    field.disabled = true; submit.disabled = true;
    try {
      const result = await requestApi("plugins/community?query=" + encodeURIComponent(query) + "&page=" + String(page));
      if (current !== generation || ctx.route.view !== "community") return;
      const installed = new Set(ctx.boot.sources.map((source) => source.origin?.repo?.toLowerCase()).filter(Boolean));
      for (const item of result.Listings || []) {
        if (!item.Repo || seen.has(item.Repo.toLowerCase())) continue;
        seen.add(item.Repo.toLowerCase());
        const card = el("article", "card plugin-card");
        card.append(el("strong", "", item.Name || item.Repo), el("small", "", item.Repo));
        const controls = el("div", "actions");
        if (installed.has(item.Repo.toLowerCase())) controls.append(el("span", "badge", "已安装"));
        else controls.append(button("查看权限并安装", async () => {
          try {
            status.textContent = "正在下载…";
            await openReview(ctx, () => requestApi("plugins", { operation: "fetch", repo: item.Repo }), () => navigate({ view: "plugins" }));
          } catch (error) { status.textContent = "没有安装：" + error.message; }
        }));
        if (item.URL && /^https:\/\/github\.com\//i.test(item.URL)) { const link = el("a", "", "GitHub 源码"); link.href = item.URL; link.target = "_blank"; link.rel = "noopener noreferrer"; controls.append(link); }
        card.append(controls); grid.append(card);
      }
      status.textContent = seen.size
        ? seen.size + " 个插件"
        : (query ? "没有匹配插件" : "暂无插件");
      if (result.More) footer.append(button("加载更多", async () => { if (busy) return; page += 1; await load(false); }, "primary"));
    } catch (error) {
      if (current !== generation || ctx.route.view !== "community") return;
      status.textContent = "目录不可用：" + error.message;
      footer.append(button("重试", () => load(reset)));
    } finally {
      if (current === generation) { busy = false; field.disabled = false; submit.disabled = false; }
    }
  };
  search.addEventListener("submit", (event) => { event.preventDefault(); query = field.value.trim(); void load(true); });
  void load(false);
};

const playbackSettings = async (ctx, grid) => {
  const playback = el("section", "settings-group playback-settings");
  playback.append(el("h2", "", "播放"));
  for (const [key, label, options] of [
    ["quality", "音频音质", ["standard", "high", "lossless"]],
    ["videoQuality", "视频画质", ["auto", "high", "standard"]],
    ...(ctx.boot.limits?.nativeVLC ? [["engine", "解码方式", ["native", "vlc"]]] : []),
  ]) {
    const field = el("label", "field", label),
      select = el("select");
    select.setAttribute("aria-label", label);
    for (const value of options) {
      const option = el("option", "", ({standard:"标准",high:"高",lossless:"无损",auto:"自动",native:"浏览器",vlc:"VLC"})[value] || value);
      option.value = value;
      select.append(option);
    }
    select.value = ctx.state.settings[key] || (key === "quality" ? "high" : options[0]);
    select.addEventListener("change", async () => {
      const previous = ctx.state.settings[key] || (key === "quality" ? "high" : options[0]);
      ctx.state = await stateApi({
        operation: "settings",
        settings: { [key]: select.value },
      });
      events.dispatchEvent(new CustomEvent("quality-change",{detail:{key,value:select.value,previous}}));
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
};

const folderSettings = async (ctx, grid) => {
  const folders = el("section", "settings-group folder-settings");
  folders.append(el("h2", "", "本地文件"));
  const allowed = await requestApi("folders");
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
    el("p", "index-count", `${allowed.count}${allowed.scanning ? " · 扫描中" : ""}`),
  );
  grid.append(folders);
};

const sourceSettings = async (ctx, grid, searching) => {
  for (const item of ctx.boot.sources.filter(
    (item) =>
      item.info.id !== "local" &&
      (searching || !ctx.route.plugin || item.info.id === ctx.route.plugin),
  )) {
    const box = el("section", "settings-group source-settings");
    box.append(el("h2", "", item.info.name));
    if (!item.enabled) {
      grid.append(box);
      continue;
    }
    const source = item.info.id;
    if (item.info.playback === "remote" && item.can.includes("remoteDevices")) {
      try {
        const devices = await sourceApi(source, "remoteDevices");
        const deviceActions = el("div", "actions");
        for (const device of devices || []) {
          const select = button((device.active ? "当前设备 · " : "切换到 · ") + device.name, async () => {
            await sourceApi(source,"remoteUse",{id:device.id}); toast("播放设备已切换"); events.dispatchEvent(new Event("refresh"));
          });
          select.disabled = Boolean(device.active) || !item.can.includes("remoteUse"); deviceActions.append(select);
        }
        box.append(deviceActions);
      } catch (error) { box.append(el("p","inline-error",error.message)); }
    }
    const controls = el("div", "actions");
    if (item.can.includes("signIn"))
      controls.append(button("登录", () => signIn(source)));
    if (item.can.includes("account")) {
      try {
        const account = await sourceApi(source, "account");
        box.dataset.account = account?.name || "";
        box.append(el("span", "account-name", account?.name || "未登录"));
      } catch (error) {
        box.append(el("p", "inline-error", error.message));
      }
    }
    if (item.can.includes("signOut"))
      controls.append(
        button("退出登录", async () => {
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
      box.append(label);
    }
    grid.append(box);
  }
};


export const settingsView = (ctx, target) => settingsShell(ctx, target, [
  { id: "general", title: "通用", keywords: "外观 跟随系统 浅色 深色", build: parent => generalSettings(ctx, parent) },
  { id: "playback", title: "播放", keywords: "音频音质 视频画质 解码方式 VLC 历史", build: parent => playbackSettings(ctx, parent) },
  { id: "plugins", title: "插件", keywords: "账号 登录 设备 " + ctx.boot.sources.flatMap(item => [item.info.name, ...(item.info.settings || []).map(setting => setting.label)]).join(" "), build: (parent, searching) => sourceSettings(ctx, parent, searching) },
  { id: "service", title: "服务", keywords: "节点 MB Server 同步 绑定 加密 账号迁移", build: parent => deviceSettings(ctx, parent, "service") },
  { id: "backup", title: "备份", keywords: "ZIP 导出 恢复 其他设备 云端", build: parent => deviceSettings(ctx, parent, "backup") },
  { id: "network", title: "网络", keywords: "代理 HTTP HTTPS 直连 CIDR", build: parent => deviceSettings(ctx, parent, "network") },
  { id: "folders", title: "本地文件", keywords: "目录 扫描 授权", build: parent => folderSettings(ctx, parent) },
]);
