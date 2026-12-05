/** 相对入口的认证 API 与安全 DOM 工具；适配 NAS opaque sandbox grant 路径。 */
export const events = new EventTarget();
export const navigate = (detail) =>
  events.dispatchEvent(new CustomEvent("navigate", { detail }));
export const el = (tag, className = "", text = "") => {
  const node = document.createElement(tag);
  node.className = className;
  node.textContent = text;
  return node;
};
export const button = (text, action, className = "") => {
  const node = el("button", className, text);
  node.type = "button";
  node.addEventListener("click", () => {
    // Clipboard, fullscreen and media activation must start in the trusted click.
    try { Promise.resolve(action()).catch((error) => toast(error.message)); }
    catch (error) { toast(error.message); }
  });
  return node;
};
let toastTimer;
export const toast = (text) => {
  const node = document.querySelector("#toast");
  node.textContent = text;
  node.classList.remove("hidden");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => node.classList.add("hidden"), 5500);
};
export const showModal = (content) => {
  const dialog = document.querySelector("#modal");
  // 关闭事件可能尚在队列里；替换内容前始终释放上一份任务。
  dialog.dispatchEvent(new Event("replace"));
  document.querySelector("#modal-content").replaceChildren(content);
  if (!dialog.open) dialog.showModal();
};
/** 对话框关闭或被下一项内容替换时释放本次任务；不误取消后来打开的任务。 */
export const onModalEnd = (callback) => {
  const dialog = document.querySelector("#modal");
  const detach = () => { dialog.removeEventListener("close", end); dialog.removeEventListener("replace", end); };
  const end = (event) => {
    if (event.type === "close" && dialog.open) return;
    detach(); callback();
  };
  dialog.addEventListener("close", end);
  dialog.addEventListener("replace", end);
  return detach;
};
export const formatTime = (seconds) => {
  if (!Number.isFinite(seconds)) return "0:00";
  seconds = Math.max(0, Math.floor(seconds));
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
};
export const artists = (track) =>
  (track.artists || []).map((item) => item.name).join(" / ") || "未知作者";
/** 复制公开文本；opaque iframe 无 Clipboard 权限时使用用户点击内的原生复制，恢复焦点与选择。 */
export const copyText = async (text) => {
  const policy = document.permissionsPolicy || document.featurePolicy;
  if (policy?.allowsFeature("clipboard-write") !== false && navigator.clipboard?.writeText) {
    try { await navigator.clipboard.writeText(text); return; } catch { /* 保留无权限 iframe 的用户手势复制回退。 */ }
  }
  const active = document.activeElement;
  const selection = document.getSelection();
  const ranges = [];
  for (let i = 0; selection && i < selection.rangeCount; i++) ranges.push(selection.getRangeAt(i).cloneRange());
  const inputSelection = active && typeof active.selectionStart === "number"
    ? [active.selectionStart, active.selectionEnd, active.selectionDirection] : null;
  const field = document.createElement("textarea");
  field.value = text; field.readOnly = true; field.tabIndex = -1;
  field.className = "clipboard-copy";
  const container = active?.closest?.("dialog[open]") || document.body;
  container.append(field);
  const write = (event) => {
    if (!event.clipboardData) return;
    event.clipboardData.setData("text/plain", text);
    event.preventDefault();
  };
  document.addEventListener("copy", write, true);
  let copied = false;
  try {
    field.focus({ preventScroll: true }); field.select();
    copied = document.execCommand?.("copy") === true;
  } finally {
    document.removeEventListener("copy", write, true);
    field.remove();
    if (active?.isConnected) {
      active.focus({ preventScroll: true });
      if (inputSelection) active.setSelectionRange(...inputSelection);
    }
    if (selection) { selection.removeAllRanges(); for (const range of ranges) selection.addRange(range); }
  }
  if (!copied) throw new Error("复制失败");
};
/** 请求真实后台；媒体和平台凭据绝不通过这里回传。 */
export const requestApi = async (route, input, options = {}) => {
  const headers = { "X-Shanhai-Request": "1", ...(options.headers || {}) };
  let body;
  if (input instanceof FormData) body = input;
  else if (input !== undefined) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(input);
  }
  const response = await fetch(new URL(`./api/${route}`, document.baseURI), {
    method: input === undefined ? "GET" : "POST",
    credentials: "same-origin",
    headers,
    body,
    ...options,
  });
  const result = await response
    .json()
    .catch(() => ({ error: `HTTP ${response.status}` }));
  if (!response.ok) {
    if (response.status === 401)
      toast("授权已失效");
    const error=new Error(result.code === "catalog_context_changed" ? "列表来源或账号已变更" : result.code === "playback_session_changed" ? "播放会话已在其他页面更新，请刷新" : result.error || `HTTP ${response.status}`);error.status=response.status;error.details=result;throw error;
  }
  return result;
};
export const sourceApi = (source, method, params = {}) =>
  requestApi("source", { source, method, ...params });
export const stateApi = (input, options) => requestApi("state", input, options);
export const image = (href, className = "") => {
  const img = el("img", className);
  if (href) {
    try {
      const url = new URL(href, document.baseURI);
      const base = new URL(document.baseURI);
      if (
        url.origin === base.origin &&
        url.pathname.startsWith(base.pathname)
      ) {
        img.src = url.href;
        img.loading = "lazy";
        img.addEventListener("error", () => img.remove());
      }
    } catch {
      /* 无效封面保持占位。 */
    }
  }
  return img;
};
/** 用应用内对话框取代 sandbox 禁用的系统 prompt/confirm。 */
export const ask = (label, initial = "") =>
  new Promise((resolve) => {
    const dialog = el("dialog"),
      form = el("form");
    form.method = "dialog";
    form.append(el("h3", "", label));
    const field = el("input");
    field.value = initial;
    field.setAttribute("aria-label", label);
    const actions = el("div", "actions");
    const ok = el("button", "primary", "确定");
    ok.type = "submit";
    actions.append(
      ok,
      button("取消", () => dialog.close()),
    );
    form.append(field, actions);
    dialog.append(form);
    document.body.append(dialog);
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      dialog.returnValue = "ok";
      dialog.close();
    });
    dialog.addEventListener(
      "close",
      () => {
        resolve(dialog.returnValue === "ok" ? field.value : null);
        dialog.remove();
      },
      { once: true },
    );
    dialog.showModal();
    field.focus();
  });
export const confirmAction = (label) =>
  new Promise((resolve) => {
    const dialog = el("dialog");
    dialog.append(
      el("p", "", label),
      button(
        "确认",
        () => {
          dialog.returnValue = "ok";
          dialog.close();
        },
        "primary",
      ),
      button("取消", () => dialog.close()),
    );
    document.body.append(dialog);
    dialog.addEventListener(
      "close",
      () => {
        resolve(dialog.returnValue === "ok");
        dialog.remove();
      },
      { once: true },
    );
    dialog.showModal();
  });
