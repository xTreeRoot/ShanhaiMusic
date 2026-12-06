/** 桌面式设置分类、即时搜索和外观偏好；只装载当前页面，不预读插件账号。 */
import { el, button, navigate, stateApi, toast } from "./api.mjs";

export const applyAppearance = (settings, root = document.documentElement) => {
  const mode = ["light", "dark"].includes(settings?.appearance) ? settings.appearance : "system";
  root.setAttribute("data-appearance", mode);
};

export const generalSettings = (ctx, parent) => {
  const group = el("section", "settings-group general-settings");
  const field = el("label", "field", "外观"), select = el("select");
  select.setAttribute("aria-label", "外观");
  for (const [value, title] of [["system", "跟随系统"], ["light", "浅色"], ["dark", "深色"]]) {
    const option = el("option", "", title);
    option.value = value;
    select.append(option);
  }
  select.value = ["light", "dark"].includes(ctx.state.settings.appearance) ? ctx.state.settings.appearance : "system";
  select.addEventListener("change", async () => {
    if (select.disabled) return;
    const previous = ctx.state.settings.appearance || "system", value = select.value;
    select.disabled = true;
    try {
      const state = await stateApi({ operation: "settings", settings: { appearance: value } });
      // A settings response must not roll an advancing queue or playback clock back.
      ctx.state.settings.appearance = state.settings.appearance;
      applyAppearance(ctx.state.settings);
    } catch (error) {
      select.value = previous;
      toast(error.message);
    } finally {
      select.disabled = false;
    }
  });
  field.append(select);
  group.append(field);
  parent.append(group);
};

export const settingsShell = async (ctx, target, sections) => {
  const shell = el("div", "settings-shell"), sidebar = el("aside", "settings-navigation");
  sidebar.setAttribute("aria-label", "设置分类");
  const search = el("input", "settings-search");
  search.type = "search";
  search.placeholder = "搜索设置";
  search.setAttribute("aria-label", "搜索设置");
  const nav = el("nav"), content = el("div", "settings-content");
  const selected = sections.find(section => section.id === ctx.route.settingsPage)
    || sections.find(section => section.id === (ctx.route.plugin ? "plugins" : "general")) || sections[0];
  const epoch = ctx.epoch;
  let generation = 0;
  for (const section of sections) {
    const entry = button(section.title, () => navigate({ view: "settings", source: ctx.source, settingsPage: section.id }), section === selected ? "active" : "");
    entry.setAttribute("aria-label", section.title);
    entry.setAttribute("aria-current", section === selected ? "page" : "false");
    nav.append(entry);
  }
  sidebar.append(search, nav);
  shell.append(sidebar, content);
  target.append(shell);
  const current = id => id === generation && epoch === ctx.epoch && ctx.route.view === "settings";
  const draw = async () => {
    const id = ++generation, query = search.value.trim().toLocaleLowerCase();
    const matches = query ? sections.filter(section => (section.title + " " + section.keywords).toLocaleLowerCase().includes(query)) : [selected];
    content.replaceChildren();
    if (!matches.length) { content.append(el("div", "empty", "未找到设置")); return; }
    // Reserve ordered panels immediately. Slow account or node requests cannot hide navigation.
    await Promise.all(matches.map(async section => {
      const panel = el("section", "settings-panel"), title = el("h1", "settings-title", section.title);
      panel.dataset.settingsPage = section.id;
      content.append(panel);
      panel.append(title);
      const body = el("div", "settings-list");
      try {
        await section.build(body, Boolean(query));
        if (current(id)) panel.append(body);
      } catch (error) {
        if (!current(id)) return;
        panel.append(el("p", "inline-error", error.message), button("重试", draw));
      }
    }));
  };
  search.addEventListener("input", draw);
  shell.addEventListener("keydown", event => {
    if ((event.metaKey || event.ctrlKey) && event.key?.toLowerCase() === "f") {
      event.preventDefault();
      search.focus();
    }
  });
  await draw();
};
