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
  ask,
  confirmAction,
} from "./api.mjs";
const section = (target, title) => {
  const node = el("section", "section");
  node.append(el("h2", "", title));
  target.append(node);
  return node;
};
const review = async (pending) => {
  const content = el("div");
  content.append(
    el("h2", "", `安装 ${pending.manifest.name}`),
    el(
      "p",
      "subtitle",
      `版本 ${pending.manifest.version || "未声明"} · ${pending.manifest.id}`,
    ),
    el("h3", "", "网络与本机权限"),
    el("pre", "", JSON.stringify(pending.manifest.permissions, null, 2)),
    el(
      "p",
      "subtitle",
      "网络请求由 NAS 发出。只安装你信任的插件；此权限不是操作系统隔离。升级不会清除账号和资料库。",
    ),
  );
  const controls = el("div", "actions");
  const install = button(
    "确认权限并安装",
    async () => {
      await requestApi("plugins", {
        operation: "install",
        ticket: pending.ticket,
        permissionsSHA256: pending.permissionsSHA256,
      });
      document.querySelector("#modal").close();
      events.dispatchEvent(new Event("refresh"));
      toast("插件已安装");
    },
    "primary",
  );
  install.disabled = !pending.supported;
  controls.append(
    install,
    button("放弃安装", async () => {
      await requestApi("plugins", {
        operation: "discard",
        ticket: pending.ticket,
      });
      document.querySelector("#modal").close();
    }),
  );
  content.append(controls);
  if (!pending.supported)
    content.append(
      el(
        "p",
        "subtitle",
        "此版本没有打包原生进程 / BT 引擎，拒绝假装具备这些权限。",
      ),
    );
  showModal(content);
};
const signIn = async (source) => {
  const content = el("div");
  content.append(el("h2", "", "登录信息源"));
  const status = el("p", "subtitle", "正在请求登录方式…"),
    qr = el("img");
  qr.width = 240;
  qr.height = 240;
  qr.alt = "信息源登录二维码";
  qr.classList.add("hidden");
  content.append(status, qr);
  showModal(content);
  await requestApi("signin", { source });
  let done = false,
    timer;
  const cancel = () => {
    clearTimeout(timer);
    if (!done)
      void requestApi("signin", { source, cancel: true }).catch((error) =>
        toast(error.message),
      );
  };
  document
    .querySelector("#modal")
    .addEventListener("close", cancel, { once: true });
  const poll = async () => {
    if (!document.querySelector("#modal").open) return;
    try {
      const state = await requestApi(
        `signin?source=${encodeURIComponent(source)}`,
      );
      status.textContent = state.prompt?.text || state.error || state.status;
      if (state.prompt?.qr) {
        qr.src = new URL(
          `./api/signin-qr?source=${encodeURIComponent(source)}&id=${state.id}`,
          document.baseURI,
        ).href;
        qr.classList.remove("hidden");
      }
      if (state.status === "complete") {
        done = true;
        status.textContent = `已登录：${state.account?.name || "账号"}`;
        events.dispatchEvent(new Event("refresh"));
        return;
      }
      if (state.status === "error" || state.status === "canceled") {
        done = true;
        return;
      }
      timer = setTimeout(poll, 1200);
    } catch (error) {
      status.textContent = error.message;
      done = true;
    }
  };
  await poll();
};
export const pluginView = async (ctx, target) => {
  target.append(
    el("div", "eyebrow", "独立信息源 · 权限可审阅"),
    el("h1", "", "插件中心"),
  );
  const actions = el("div", "actions");
  const zip = el("input", "hidden");
  zip.type = "file";
  zip.accept = ".zip";
  zip.setAttribute("aria-label", "选择插件ZIP");
  zip.addEventListener("change", async () => {
    if (!zip.files[0]) return;
    try {
      const form = new FormData();
      form.append("file", zip.files[0]);
      await review(await requestApi("plugins/upload", form));
    } catch (error) {
      toast(error.message);
    } finally {
      zip.value = "";
    }
  });
  actions.append(
    button("安装 ZIP 插件", () => zip.click(), "primary"),
    button("从 GitHub 安装 / 更新", async () => {
      const repo = await ask("GitHub 仓库 owner/repo");
      if (repo)
        await review(await requestApi("plugins", { operation: "fetch", repo }));
    }),
    button("社区目录", async () => {
      const catalog = await requestApi("plugins/community");
      const box = el("div");
      box.append(el("h2", "", "山海社区插件"));
      for (const item of catalog.Listings || []) {
        box.append(
          button(`${item.Name} · ${item.Repo}`, async () =>
            review(
              await requestApi("plugins", {
                operation: "fetch",
                repo: item.Repo,
              }),
            ),
          ),
        );
      }
      showModal(box);
    }),
    zip,
  );
  target.append(actions);
  const grid = el("div", "settings-grid section");
  for (const item of ctx.boot.sources.filter(
    (item) => item.info.id !== "local",
  )) {
    const box = el("article", "panel plugin");
    box.append(
      el("h2", "", item.info.name),
      el(
        "span",
        "badge",
        `${item.info.version || "开发版"} · ${item.enabled ? "已启用" : "已停用"}`,
      ),
      el("p", "subtitle", item.info.id),
    );
    const controls = el("div", "actions");
    controls.append(
      button(item.enabled ? "停用" : "启用", async () => {
        await requestApi("plugins", {
          operation: "enabled",
          id: item.info.id,
          enabled: !item.enabled,
        });
        events.dispatchEvent(new Event("refresh"));
      }),
    );
    if (item.origin?.repo)
      controls.append(
        button("检查更新", async () =>
          review(
            await requestApi("plugins", {
              operation: "fetch",
              repo: item.origin.repo,
            }),
          ),
        ),
      );
    controls.append(
      button("设置 / 账号", () =>
        navigate({ view: "settings", plugin: item.info.id }),
      ),
      button(
        "移除代码",
        async () => {
          if (
            await confirmAction(
              `移除“${item.info.name}”代码？账号、资料库与下载数据保留。`,
            )
          ) {
            await requestApi("plugins", {
              operation: "remove",
              id: item.info.id,
            });
            events.dispatchEvent(new Event("refresh"));
          }
        },
        "danger",
      ),
    );
    box.append(controls, el("details"));
    const permissions = box.lastChild;
    permissions.append(
      el("summary", "", "声明权限"),
      el("pre", "", JSON.stringify(item.permissions, null, 2)),
    );
    grid.append(box);
  }
  if (!grid.children.length)
    grid.append(
      el(
        "div",
        "empty",
        "没有内置远程信息源。安装独立插件后，发现、搜索、视频、播客等会按真实能力出现。",
      ),
    );
  target.append(grid);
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
