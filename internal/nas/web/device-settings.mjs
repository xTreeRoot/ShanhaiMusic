/** 桌面同款节点、插件账号迁移、设备备份和应用网络控件。 */
import { requestApi, el, button, events, toast, confirmAction } from "./api.mjs";

export const deviceSettings = async (ctx, parent, page = "all") => {
  const state = page === "network" ? { bound: false } : await requestApi("node");
  if (page === "all" || page === "service") {
    const node = el("section", "settings-group node-settings");
    parent.append(node);
    const status = el("span", "node-status", state.bound ? state.address : "未绑定");
    node.append(el("h2", "", "服务"), status);
    const address = el("input");
    address.placeholder = "MB Server 地址";
    address.value = state.address || "";
    address.setAttribute("aria-label", "MB Server 地址");
    const password = el("input");
    password.type = "password";
    password.autocomplete = "off";
    password.placeholder = "节点密码";
    password.setAttribute("aria-label", "节点密码");
    const nodeActions = el("div", "actions");
    nodeActions.append(address, password, button(state.bound ? "重新绑定" : "绑定", async () => {
      const secret = password.value;
      password.value = "";
      try {
        await requestApi("node", { operation: "join", address: address.value.trim(), password: secret });
      } catch (error) {
        if (error.status !== 409 || !error.details?.key) throw error;
        if (!await confirmAction(`节点签名公钥已变更：${error.details.key}。仍要绑定吗？`)) return;
        await requestApi("node", { operation: "join", address: address.value.trim(), password: secret, approvedKey: error.details.key });
      }
      toast("已绑定");
      events.dispatchEvent(new Event("refresh"));
    }));
    if (state.bound) {
      nodeActions.append(
        button("同步", async () => { await requestApi("node", { operation: "sync" }); toast("已同步"); events.dispatchEvent(new Event("refresh")); }),
        button("解除绑定", async () => {
          if (!await confirmAction("解除本机绑定？云端和本机资料均保留。")) return;
          await requestApi("node", { operation: "unbind" });
          events.dispatchEvent(new Event("refresh"));
        }),
      );
    }
    node.append(nodeActions);

    if (state.bound) {
      const migrations = el("div", "account-migrations");
      for (const source of ctx.boot.sources.filter((item) => item.info.id !== "local")) {
        const row = el("div", "account-migration");
        row.append(el("strong", "", source.info.name));
        row.append(button("加密上传账号", async () => {
          if (!await confirmAction(`将 ${source.info.name} 当前账号加密上传到绑定节点？`)) return;
          await requestApi("node", { operation: "publishAccount", source: source.info.id });
          toast("已上传密文");
        }));
        row.append(button("恢复账号", async () => {
          const result = await requestApi("node", { operation: "restoreAccount", source: source.info.id });
          if (result.account) { toast("账号已验证并恢复"); events.dispatchEvent(new Event("refresh")); return; }
          const choices = el("div", "actions");
          for (const item of result.choices || []) choices.append(button(item.Label || item.Ref, async () => {
            await requestApi("node", { operation: "restoreAccount", source: source.info.id, ref: item.Ref });
            events.dispatchEvent(new Event("refresh"));
          }));
          row.append(choices);
        }));
        migrations.append(row);
      }
      node.append(migrations);
    }

  }
  if (page === "all" || page === "backup") {
    const backup = el("section", "settings-group backup-settings");
    parent.append(backup);
    backup.append(el("h2", "", "备份"));
    const download = el("a", "button", "导出备份");
    download.href = new URL("./api/backup/export", document.baseURI).href;
    download.download = "shanhai-device.zip";
    const upload = el("input", "file-input");
    upload.type = "file";
    upload.accept = ".zip";
    upload.setAttribute("aria-label", "选择设备备份 ZIP");
    const review = el("div", "backup-review");
    const displayReview = (pending) => {
      review.replaceChildren();
      review.append(el("span", "backup-digest", pending.sha256));
      for (const item of pending.plugins) {
        const row = el("div", "backup-plugin");
        row.append(el("strong", "", item.name), el("span", "", item.id), el("code", "", JSON.stringify(item.permissions)));
        review.append(row);
      }
      const actions = el("div", "actions");
      actions.append(button("合并恢复", async () => {
        if (!await confirmAction(`确认合并 ${pending.tracks} 首本地音频和 ${pending.plugins.length} 个插件？`)) return;
        await requestApi("backup", { operation: "restore", ticket: pending.ticket, sha256: pending.sha256, confirm: true });
        toast("已恢复");
        events.dispatchEvent(new Event("refresh"));
      }, "primary"), button("取消", async () => {
        await requestApi("backup", { operation: "discard", ticket: pending.ticket });
        review.replaceChildren();
      }));
      review.append(actions);
    };
    upload.addEventListener("change", async () => {
      const file = upload.files[0];
      if (!file) return;
      upload.disabled = true;
      try { const form = new FormData(); form.append("file", file); displayReview(await requestApi("backup/upload", form)); }
      catch (error) { toast(error.message); }
      finally { upload.disabled = false; upload.value = ""; }
    });
    backup.append(download, upload, review);
    if (state.bound) {
      const cloud = el("div", "actions"), devices = el("div", "cloud-devices");
      cloud.append(button("加密上传", async () => {
        if (!await confirmAction("将完整本机备份加密上传到绑定节点？节点只接收密文。")) return;
        const result = await requestApi("backup/cloud", { operation: "upload" });
        toast(`已上传 ${result.backup.bytes} 字节密文`);
      }), button("其他设备", async () => {
        const list = await requestApi("backup/cloud");
        devices.replaceChildren();
        for (const item of list) {
          const row = el("div", "actions");
          row.append(el("span", "", item.device.name));
          if (item.backup) row.append(button("审阅恢复", async () => displayReview(await requestApi("backup/cloud", { operation: "reviewDownload", device: item.device.key }))));
          devices.append(row);
        }
      }));
      backup.append(cloud, devices);
    }

  }
  if (page !== "all" && page !== "network") return;
  const network = el("section", "settings-group network-settings");
  parent.append(network);
  network.append(el("h2", "", "网络"));
  const proxy = await requestApi("network"), enabled = el("input");
  enabled.type = "checkbox";
  enabled.checked = proxy.explicitProxy;
  enabled.setAttribute("aria-label", "启用应用代理");
  const toggle = el("label", "toggle-row", "应用代理");
  toggle.prepend(enabled);
  network.append(toggle);
  const fields = {};
  for (const [key, label] of [["http", "HTTP 代理"], ["https", "HTTPS 代理"], ["noProxy", "直连域名 / CIDR"]]) {
    const input = el("input");
    input.setAttribute("aria-label", label);
    input.placeholder = key === "noProxy" ? label : "http://127.0.0.1:PORT";
    input.value = proxy[key] || "";
    const field = el("label", "field", label);
    field.append(input);
    network.append(field);
    fields[key] = input;
  }
  network.append(button("保存代理", async () => {
    await requestApi("network", { enabled: enabled.checked, http: fields.http.value.trim(), https: fields.https.value.trim(), noProxy: fields.noProxy.value.trim() });
    toast("已保存");
  }));
};
