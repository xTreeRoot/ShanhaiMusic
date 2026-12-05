/** 通用桌面能力的网页表现层：目录、分页、歌单、作者、资源、歌词和评论。 */
import {
  requestApi,
  sourceApi,
  stateApi,
  events,
  navigate,
  el,
  button,
  toast,
  artists,
  formatTime,
  image,
  showModal,
  ask,
  confirmAction,
  copyText,
} from "./api.mjs";
import { editDiscovery } from "./discovery.mjs";
import { createTrackPageFeed } from "./catalog-pages.mjs";
import { createBrowseCollection, createBrowseTrackPageFeed, browseTracks } from "./browse-pages.mjs";
export const createViews = (ctx, target, epoch) => {
  let activeSource = ctx.source;
  const info = (id) =>
    ctx.boot.sources.find((item) => item.info.id === (id || activeSource));
  const can = (name, id) => info(id)?.enabled !== false && info(id)?.can.includes(name);
  const call = (method, args = {}) => sourceApi(activeSource, method, args);
  const heading = (title) => target.append(el("h1", "page-title", title));
  const section = (title, action, parent = target) => {
    const wrap = el("section", "section"),
      head = el("div", "section-heading");
    if (title) head.append(el("h2", "", title));
    if (action) head.append(action);
    if (title || action) wrap.append(head);
    parent.append(wrap);
    return wrap;
  };
  const empty = (message) => target.append(el("div", "empty", message));
  const refresh = () => navigate({ ...ctx.route });
  const portable = (track) => ({
    source: track.source,
    id: track.id,
    ...(track.source === "local" ? { device: track.device || ctx.boot.localDevice } : {}),
    title: track.name,
    artist: artists(track),
    kind: track.resourceType === "video" ? "video" : "audio",
    duration: track.duration,
  });
  const addFusion = async (track) => {
    ctx.state = await requestApi("state");
    const content = el("div");
    for (const list of ctx.state.fusion.playlists) {
      content.append(
        button(list.title, async () => {
          ctx.state = await stateApi({
            operation: "fusion",
            fusion: {
              operation: "append",
              playlist: list.id,
              tracks: [portable(track)],
            },
          });
          document.querySelector("#modal").close();
          toast("已加入融合歌单");
        }),
      );
    }
    content.append(
      button("新建歌单", async () => {
        const name = await ask("歌单名称");
        if (!name) return;
        ctx.state = await stateApi({
          operation: "fusion",
          fusion: {
            operation: "create",
            title: name,
            tracks: [portable(track)],
          },
        });
        document.querySelector("#modal").close();
        toast("已新建融合歌单");
      }),
    );
    showModal(content);
  };
  const moreTrack = async (track) => {
    const content = el("div");
    const copy = async (text) => {
      await copyText(text);
      if (document.querySelector("#modal-content").firstChild === content)
        document.querySelector("#modal").close();
    };
    const open = (method, id, extra = {}) => {
      document.querySelector("#modal").close();
      navigate({ method, source: track.source, id, ...extra });
    };
    content.append(button("复制歌名", () => copy(track.name || "")));
    const credits = (track.artists || []).map((artist) => artist.name || "").join(", ");
    if (credits)
      content.append(button("复制歌名和歌手", () => copy(`${track.name || ""} - ${credits}`)));
    if (track.url) content.append(button("复制链接", () => copy(track.url)));
    content.append(button("加入融合歌单", () => addFusion(track)));
    if (can("comments", track.source))
      content.append(button("查看评论", () => open("comments", track.id, { offset: 0, title: track.name })));
    if (track.showId && can("show", track.source))
      content.append(button("查看播客", () => open("show", track.showId)));
    if (can("artist", track.source))
      for (const artist of track.artists || []) {
        if (artist.id)
          content.append(button(`查看歌手：${artist.name}`, () => open("artist", artist.id)));
      }
    if (track.album?.id && can("album", track.source))
      content.append(button(`查看专辑：${track.album.name}`, () => open("album", track.album.id)));
    if (can("addToPlaylist", track.source))
      content.append(
        button("加入源内歌单", async () => {
          const lists = await sourceApi(track.source, "playlists");
          const picker = el("div");
          for (const list of lists.filter(
            (item) => item.mine || item.addable,
          )) {
            picker.append(
              button(list.name, async () => {
                await sourceApi(track.source, "addToPlaylist", {
                  id: list.id,
                  ids: [track.id],
                });
                document.querySelector("#modal").close();
                toast("源内写入成功");
              }),
            );
          }
          showModal(picker);
        }),
      );
    if (can("like", track.source))
      content.append(
        button("切换源内喜欢", async () => {
          const known = await sourceApi(track.source, "isLiked", {
            ids: [track.id],
          });
          if (typeof known[track.id] !== "boolean")
            throw new Error("源没有返回完整喜欢状态，未盲目覆盖");
          await sourceApi(track.source, "like", {
            id: track.id,
            on: !known[track.id],
          });
          toast(known[track.id] ? "已取消源内喜欢" : "源内喜欢成功");
        }),
      );
    showModal(content);
  };
  const trackList = (tracks, parent = target, options = {}) => {
    tracks = (tracks || []).map((item) => ({
      ...item,
      source: item.source || activeSource,
    }));
    if (!tracks.length) {
      parent.append(el("div", "empty", "这里还没有内容"));
      return;
    }
    const list = el("ol", "tracks");
    tracks.forEach((track, index) => {
      const row = el("li", "track"),
        cover = el("span", "track-cover", "♫");
      if (track.album?.imageUrl)
        cover.replaceChildren(image(track.album.imageUrl));
      const text = el("span", "track-text");
      text.append(
        el("strong", "", track.name || track.id),
        el("small", "", artists(track)),
      );
      const main = button(
        "",
        () =>
          track.resourceUrl
            ? navigate({ view: "resource-detail", source: track.source, track })
            : ctx.player.play(options.queueTracks || tracks, (options.queueOffset || 0) + index, options.pages),
        "track-main",
      );
      main.setAttribute("aria-label", `播放 ${track.name}`);
      main.append(cover, text);
      const actions = el("span", "track-actions");
      const favorite = ctx.state.favorites.some(
        (item) => item.id === track.id && item.source === track.source,
      );
      actions.append(
        button(favorite ? "♥" : "♡", async () => {
          ctx.state = await stateApi({
            operation: "favorite",
            track,
            on: !ctx.state.favorites.some(
              (item) => item.id === track.id && item.source === track.source,
            ),
          });
          refresh();
        }),
      );
      actions.firstChild.setAttribute("aria-label", `资料库收藏 ${track.name}`);
      actions.append(
        button("+", () => ctx.player.enqueue(track)),
        button("⋯", () => moreTrack(track)),
      );
      actions.lastChild.setAttribute("aria-label", `更多 ${track.name}`);
      actions.lastChild.setAttribute("aria-haspopup", "dialog");
      const contextMenu = (event) => {
        event.preventDefault();
        void moreTrack(track).catch((error) => toast(error.message));
      };
      row.addEventListener("contextmenu", contextMenu);
      row.addEventListener("keydown", (event) => {
        if (event.key === "ContextMenu" || (event.key === "F10" && event.shiftKey)) {
          event.stopPropagation();
          contextMenu(event);
        }
      });
      if (options.move) {
        const up = button("↑", () => options.move(index, index - 1));
        const down = button("↓", () => options.move(index, index + 1));
        up.disabled = index === 0; down.disabled = index === tracks.length - 1;
        up.setAttribute("aria-label", `上移 ${track.name}`); down.setAttribute("aria-label", `下移 ${track.name}`);
        actions.append(up, down);
      }
      if (options.remove)
        actions.append(button("移除", () => options.remove(track, index)));
      row.append(
        el("span", "track-number", String(index + 1)),
        main,
        el("time", "track-time", formatTime(track.duration / 1000)),
        actions,
      );
      list.append(row);
    });
    parent.append(list);
  };
  const cards = (items, method, parent = target) => {
    if (!items?.length) return;
    const grid = el("div", "cards");
    for (const item of items) {
      const node = button(
        "",
        async () => {
          if (method === "stationNext") {
            await ctx.player.startRadio(activeSource, item);
          } else
            navigate({
              method,
              source: activeSource,
              id: item.id,
              page: item.page,
              offset: 0,
            });
        },
        "card",
      );
      const cover = el("div", "cover", method === "artist" ? "◉" : "♫");
      if (item.imageUrl) cover.replaceChildren(image(item.imageUrl));
      node.append(cover, el("strong", "", item.name || item.title || item.id));
      grid.append(node);
    }
    parent.append(grid);
  };
  const listKinds = (result, options = {}) => {
    if (result.tracks) trackList(result.tracks, target, options);
    if (result.episodes) trackList(result.episodes, target, options);
    cards(result.albums, "album");
    cards(result.artists, "artist");
    cards(result.playlists, "playlist");
    cards(result.shows, "show");
    cards(result.stations, "stationNext");
    cards(result.links, "browse");
  };
  const pagination = (data, route, count) => {
    if (!data.more) return;
    const next = data.nextOffset || (route.offset || 0) + count;
    if (next <= (route.offset || 0)) {
      empty("没有更多内容");
      return;
    }
    target.append(button("下一页", () => navigate({ ...route, offset: next })));
    if (route.offset)
      target.append(
        button("返回第一页", () => navigate({ ...route, offset: 0 })),
      );
  };
  const browse = (data, options = {}, parent = target) => {
    let offset = 0;
    for (const part of data.sections || []) {
      const wrap = section(
        part.title || "",
        part.morePage
          ? button("更多 →", () =>
              navigate({
                method: "browse",
                page: part.morePage,
                source: activeSource,
              }),
            )
          : part.moreBuiltin
            ? button("更多 →", () =>
                navigate({ method: part.moreBuiltin, source: activeSource }),
              )
            : null,
        parent,
      );
      if (part.tracks) trackList(part.tracks, wrap, {...options, queueOffset: offset});
      offset += part.tracks?.length || 0;
      cards(part.albums, "album", wrap);
      cards(part.artists, "artist", wrap);
      cards(part.playlists, "playlist", wrap);
      cards(part.shows, "show", wrap);
      cards(part.stations, "stationNext", wrap);
      cards(part.links, "browse", wrap);
      if (part.empty && !part.tracks?.length && !part.playlists?.length)
        wrap.append(el("p", "empty-inline", "暂无内容"));
    }
  };
  const browseDetail = (data, route, context) => {
    const pageSource = activeSource;
    const current = () => ctx.epoch === epoch && (!context || info(pageSource)?.context === context && info(pageSource)?.enabled !== false);
    const collection = createBrowseCollection({source: pageSource, context, page: route.page || "", initial: data, load: sourceApi, current});
    const body = el("div", "browse-content"), footer = el("div", "actions");
    let busy = false, error = "", stale = false, observer, action;
    target.append(body, footer);
    const pages = () => createBrowseTrackPageFeed({source: pageSource, context, collection, load: sourceApi});
    const read = async () => {
      if (busy || !current()) return;
      const focused = document.activeElement === action;
      busy = true; error = ""; paintFooter();
      try { await collection.read(); }
      catch (failure) { error = failure.message; stale = failure.details?.code === "catalog_context_changed"; }
      finally { busy = false; if (current()) { paint(); if (focused) action?.focus({preventScroll: true}); } }
    };
    const paintFooter = () => {
      observer?.disconnect(); footer.replaceChildren(); action = null;
      if (error) footer.append(el("div", "inline-error", error));
      if (!collection.next) return;
      action = button(busy ? "…" : error ? "重试" : "更多", () => stale ? events.dispatchEvent(new Event("refresh")) : read());
      action.setAttribute("aria-label", error ? "重试读取目录" : "读取后续目录"); action.disabled = busy; footer.append(action);
      if (!busy && !error && typeof IntersectionObserver !== "undefined") {
        observer = new IntersectionObserver(entries => {
          if (!current()) { observer.disconnect(); return; }
          if (entries.some(entry => entry.isIntersecting)) void read();
        }, {root: document.querySelector("main"), rootMargin: "100px 0px"});
        observer.observe(action);
      }
    };
    const paint = () => {
      const active = document.activeElement;
      const key = node => JSON.stringify([node.tagName, node.getAttribute("aria-label") || node.textContent]);
      const focusKey = body.contains?.(active) ? key(active) : null;
      const matching = () => [...body.querySelectorAll("button, a, input, select, textarea, [tabindex]")].filter(node => key(node) === focusKey);
      const focusIndex = focusKey ? matching().indexOf(active) : -1;
      body.replaceChildren();
      const paged = collection.next || collection.visited.length > 1;
      const tracks = browseTracks(collection.data).map(track => ({...track, source: track.source || pageSource}));
      if (paged && tracks.length) {
        const play = button("播放", () => ctx.player.play(tracks, 0, pages), "primary"); play.setAttribute("aria-label", "播放当前列表"); body.append(play);
      }
      browse(collection.data, paged ? {pages, queueTracks: tracks} : {}, body);
      paintFooter();
      if (focusIndex >= 0) matching()[focusIndex]?.focus({preventScroll: true});
    };
    paint();
  };
  const linkLists = async () => {
    const openedAt = ctx.epoch;
    const content = el("div"), choices = [];
    for (const item of ctx.boot.sources.filter(source => source.enabled && source.can.includes("playlists"))) {
      const group = el("section", "section"); group.append(el("h3", "", item.info.name)); content.append(group);
      try {
        const lists = await sourceApi(item.info.id, "playlists");
        for (const list of lists || []) {
          const ref = { source: item.info.id, id: list.id, ...(item.info.id === "local" ? { device: ctx.boot.localDevice } : {}) };
          const field = el("label", "toggle-row"), checkbox = el("input"); checkbox.type = "checkbox";
          checkbox.setAttribute("aria-label", `${item.info.name} · ${list.name}`);
          field.append(checkbox, el("span", "", list.name)); group.append(field); choices.push({ checkbox, ref });
        }
      } catch (error) { group.append(el("p", "inline-error", error.message)); }
    }
    const selected = () => choices.filter(item => item.checkbox.checked).map(item => item.ref);
    const actions = el("div", "actions");
    actions.append(button("关联歌单", async () => {
      const lists = selected(); if (!lists.length) return;
      ctx.state = await stateApi({ operation: "fusion", fusion: { operation: "link", lists } });
      document.querySelector("#modal").close(); refresh();
    }, "primary"), button("合为新歌单", async () => {
      const lists = selected(); if (!lists.length) return;
      const title = await ask("歌单名称"); if (!title) return;
      ctx.state = await stateApi({ operation: "fusion", fusion: { operation: "merge", lists, title } });
      document.querySelector("#modal").close(); refresh();
    }));
    content.append(actions); if (openedAt === ctx.epoch) showModal(content);
  };
  const library = async () => {
    ctx.state = await requestApi("state");
    heading("资料库");
    const actions = el("div", "actions");
    actions.append(button("导入音频", () => document.querySelector("#media-file").click()), button("关联歌单", linkLists));
    const input = el("input", "hidden");
    input.id = "media-file";
    input.type = "file";
    input.accept = ".mp3,.flac,.ogg,.wav,.m4a,.aac";
    input.addEventListener("change", async () => {
      const file = input.files[0];
      if (!file) return;
      const form = new FormData();
      form.append("file", file);
      await requestApi("upload", form);
      toast("文件已导入，正在建立索引");
    });
    actions.append(input);
    target.append(actions);
    const create = button("＋", async () => {
      const title = await ask("歌单名称");
      if (!title) return;
      ctx.state = await stateApi({ operation: "fusion", fusion: { operation: "create", title, tracks: [] } });
      refresh();
    }, "icon-only");
    create.setAttribute("aria-label", "新建融合歌单");
    const grid = section("融合歌单", create);
    cards(
      ctx.state.fusion.playlists.map((item) => ({
        id: item.id,
        name: item.title,
        description: `${item.tracks.length} 首内容`,
      })),
      "fusion",
      grid,
    );
    if (ctx.state.fusion.links.length) {
      const linked = section("平台歌单");
      for (const item of ctx.state.fusion.links) {
        const row = el("div", "linked-playlist");
        row.append(button(item.title, () => navigate({ method: "playlist", source: item.source, id: item.id })), button("取消关联", async () => {
          ctx.state = await stateApi({ operation: "fusion", fusion: { operation: "unlink", lists: [{ source: item.source, id: item.id, ...(item.device ? { device: item.device } : {}) }] } }); refresh();
        }, "quiet"));
        linked.append(row);
      }
    }
    trackList(ctx.state.favorites, section("资料库收藏"));
    trackList(ctx.state.history, section("最近播放"));
  };
  const fusionView = async (route) => {
    ctx.state = await requestApi("state");
    const list = ctx.state.fusion.playlists.find(
      (item) => item.id === route.id,
    );
    if (!list) throw new Error("融合歌单不存在");
    heading(list.title, `${list.tracks.length} 首 · 跨信息源资料库`);
    target.append(
      button("改名", async () => {
        const title = await ask("新的歌单名称", list.title);
        if (title) {
          ctx.state = await stateApi({
            operation: "fusion",
            fusion: { operation: "rename", playlist: list.id, title },
          });
          refresh();
        }
      }),
    );
    const tracks = list.tracks.map((item) => ({
      source: item.source,
      device: item.device,
      id: item.id,
      name: item.title,
      artists: [{ name: item.artist }],
      album: { imageUrl: item.artwork },
      duration: item.duration,
      resourceType: item.kind,
    }));
    for(const item of list.tracks.filter(t=>t.source==='local' && t.device===ctx.boot.localDevice && !t.media)){
      target.append(button(`加密共享本地文件 · ${item.title}`,async()=>{if(!await confirmAction('将这一个本地媒体加密上传到已绑定节点，供同节点设备播放？'))return;ctx.state=await stateApi({operation:'fusion',fusion:{operation:'share',tracks:[item]}});refresh();}));
    }
    trackList(tracks, target, {
      remove: async (track) => {
        ctx.state = await stateApi({
          operation: "fusion",
          fusion: {
            operation: "remove",
            playlist: list.id,
            tracks: [portable(track)],
          },
        });
        refresh();
      },
    });
  };
  const comments = async (route, data) => {
    heading(
      route.title || "评论",
      data.total === undefined ? "" : `${data.total} 条评论`,
    );
    if (can("postComment")) {
      const form = el("form"),
        field = el("textarea");
      field.placeholder = "写下评论";
      field.setAttribute("aria-label", "评论内容");
      const submit = el("button", "primary", "发送评论");
      submit.type = "submit";
      form.append(field, submit);
      form.addEventListener("submit", async (event) => {
        event.preventDefault();
        if (!field.value.trim()) return;
        await call("postComment", { id: route.id, text: field.value });
        refresh();
      });
      target.append(form);
    }
    for (const item of data.comments || []) {
      const row = el("article", "comment");
      row.append(
        el("strong", "", item.author),
        el("p", "", item.text),
        el("small", "", `${item.likes || 0} 赞`),
      );
      if (can("likeComment"))
        row.append(
          button(item.liked ? "取消赞" : "点赞", async () => {
            await call("likeComment", {
              id: route.id,
              key: item.id,
              on: !item.liked,
            });
            refresh();
          }),
        );
      target.append(row);
    }
    pagination(data, route, data.comments?.length || 0);
  };
  const now = async () => {
    const track = ctx.player.current();
    if (!track) {
      heading("正在播放");
      empty("暂无内容");
      return;
    }
    activeSource = track.source;
    target.classList.add("now-page");
    const stage = el("section", "now-stage"), art = el("div", "now-artwork", "♫"), identity = el("div", "now-identity");
    if (track.album?.imageUrl) art.replaceChildren(image(track.album.imageUrl));
    if (ctx.radio) {
      const station = el("div", "radio-chip"), exit = button("×", () => ctx.player.endRadio());
      exit.setAttribute("aria-label", "退出电台");
      station.append(button(ctx.radio.label || ctx.radio.id, () => navigate({view: "stations", source: ctx.radio.source})), exit);
      identity.append(station);
    }
    identity.append(el("h1", "", track.name), el("span", "now-artist", artists(track)));
    stage.append(art, identity); target.append(stage);
    const qualities = el("div", "actions now-qualities");
    for (const [key, label, options] of [["quality", "音质", [["standard", "标准"], ["high", "高"], ["lossless", "无损"]]], ...(can("video", track.source) ? [["videoQuality", "画质", [["auto", "自动"], ["standard", "标准"], ["high", "高"]]]] : [])]) {
      const field = el("label", "", label), select = el("select"); select.setAttribute("aria-label", label);
      for (const [value, title] of options) { const option = el("option", "", title); option.value = value; select.append(option); }
      select.value = ctx.state.settings[key] || (key === "quality" ? "high" : "auto");
      select.addEventListener("change", async () => {
        const previous = ctx.state.settings[key]; ctx.state = await stateApi({ operation: "settings", settings: { [key]: select.value } });
        events.dispatchEvent(new CustomEvent("quality-change", { detail: { key, value: select.value, previous } }));
      });
      field.append(select); qualities.append(field);
    }
    identity.append(qualities);
    const actions = el("div", "actions");
    if (can("comments", track.source)) actions.append(
      button("评论", () =>
        navigate({
          method: "comments",
          source: track.source,
          id: track.id,
          title: track.name,
          offset: 0,
        }),
      ),
      button("更多操作", () => moreTrack(track)),
    );
    if (can("video", track.source))
      actions.append(button("打开视频", () => ctx.player.toggleVideo()));
    identity.append(actions);
    if (!can("lyrics", track.source)) {
      empty("暂无歌词");
      return;
    }
    let data = { lines: [], lrc: "" };
    try {
      data = await call("lyrics", { id: track.id });
    } catch (error) {
      // 字幕/歌词是可选能力；媒体页不能因为来源没有字幕而整页失败。
      data = { lines: [], lrc: "" };
    }
    const lines = data.lines || [];
    const lyrics = el("div", "lyrics");
    if (!lines.length)
      lyrics.append(el("p", "subtitle", data.lrc || "暂无歌词"));
    const nodes = lines.map((line) => {
      const row = el("div", "lyric-line", line.text);
      if (line.translation)
        row.append(el("small", "subtitle", `\n${line.translation}`));
      row.addEventListener("click", () => ctx.player.seekTo(line.start / 1000));
      lyrics.append(row);
      return row;
    });
    stage.append(lyrics);
    const listener = (event) => {
      if (ctx.epoch !== epoch) {
        events.removeEventListener("time", listener);
        return;
      }
      const position = event.detail * 1000;
      let current = -1;
      for (let i = 0; i < lines.length; i++)
        if (lines[i].start <= position) current = i;
      nodes.forEach((node, index) =>
        node.classList.toggle("current", index === current),
      );
    };
    events.addEventListener("time", listener);
  };
  const resources = async (route) => {
    const data = await call("resourceLibrary", {
      resource: route.resource || { action: "snapshot" },
    });
    heading(
      "资源库",
      "资源搜索与元数据来自独立插件；未打包原生 BT/VLC 引擎的能力不会冒充可用。",
    );
    const actions = el("div", "actions");
    actions.append(
      button("搜索资源", async () => {
        const query = await ask("资源关键词");
        if (query)
          navigate({
            view: "resource",
            resource: { action: "search", query, offset: 0 },
          });
      }),
      button("刷新下载", () =>
        navigate({ view: "resource", resource: { action: "downloads" } }),
      ),
    );
    target.append(actions);
    if (data.playable)
      target.append(
        button("播放当前文件", () =>
          ctx.player.play(data.queue?.length ? data.queue : [data.playable]),
        ),
      );
    if (data.searchResult)
      trackList(data.searchResult.tracks, section("搜索结果"));
    trackList(data.favorites, section("资源收藏"));
    for (const folder of data.folders || [])
      trackList(folder.resources, section(folder.name));
    for (const entry of data.downloads || []) {
      const box = section(entry.resource.name);
      box.append(
        el(
          "p",
          "subtitle",
          `${entry.state.state} · ${Math.round(entry.state.progress * 100)}% ${entry.state.error || ""}`,
        ),
      );
      for (const file of entry.state.files || []) {
        box.append(
          button(`${file.name} · ${file.mediaType || ""}`, () =>
            navigate({
              view: "resource",
              resource: {
                action: "playFile",
                resourceId: entry.resource.id,
                fileIndex: file.index,
              },
            }),
          ),
        );
      }
    }
    if (data.undoAvailable)
      target.append(
        button("撤销上一次资源修改", () =>
          navigate({ view: "resource", resource: { action: "undo" } }),
        ),
      );
  };
  const render = async (route) => {
    activeSource = route.source || ctx.source;
    if (route.view === "library") return library();
    if (route.view === "now") return now();
    if (route.view === "resource") return resources(route);
    if (route.method === "fusion") return fusionView(route);
    if (route.view === "resource-detail") {
      heading(route.track.name, route.track.resourceUrl || "");
      const data = await call("resourceAction", {
        id: route.track.id,
        action: "inspect",
      });
      for (const file of data.files || []) {
        target.append(
          button(file.name, () =>
            navigate({
              view: "resource",
              source: activeSource,
              resource: {
                action: "playFile",
                resourceId: route.track.id,
                fileIndex: file.index,
              },
            }),
          ),
        );
      }
      return;
    }
    const method =
      route.method ||
      {
        discover: "home",
        liked: "liked",
        playlists: "playlists",
        recent: "recent",
        shows: "shows",
        stations: "stations",
      }[route.view];
    if (!method) throw new Error("未知页面");
    if (!can(method)) {
      heading(info()?.info.name || "信息源");
      empty("不可用");
      target.append(
        button("打开插件中心", () => navigate({ view: "plugins" })),
      );
      return;
    }
    const pageContext = info()?.context;
    const data = await call(method, {
      ...Object.fromEntries(
        Object.entries(route).filter(([key]) =>
          ["id", "page", "query", "kind", "offset"].includes(key),
        ),
      ),
      ...(["search", "liked", "playlist", "artist", "show", "browse"].includes(method) && pageContext ? {context: pageContext} : {}),
    });
    if (method === "comments") return comments(route, data);
    if (method === "home" || method === "browse") {
      heading(
        data.title || info().info.name,
        data.subtitle || data.description,
      );
      if (method === "home" && info()?.discovery?.sections?.length) {
        target.append(button("首页栏目",()=>editDiscovery(info())));
        if (!data.sections?.length) empty("暂无内容");
      }
      if (method === "browse") { browseDetail(data, route, pageContext); return; }
      browse(data);
      if (activeSource === "local" && ctx.boot.localCount === 0) {
        empty(
          ctx.boot.scanning
            ? "正在扫描…"
            : "暂无音频",
        );
        target.append(
          button(
            "导入音频",
            () => navigate({ view: "library" }),
            "primary",
          ),
          button("安装插件", () => navigate({ view: "plugins" })),
        );
      }
      return;
    }
    const labels = {
      search: `搜索 · ${route.query}`,
      liked: "源内收藏",
      playlists: "源内歌单",
      recent: "源内历史",
      savedAlbums: "收藏专辑",
      shows: "播客",
      stations: "电台",
      playlist: data.name,
      album: data.album?.name,
      artist: data.artist?.name,
      show: data.show?.name,
    };
    heading(
      labels[method] || method,
      data.description || data.artist?.description || "",
    );
    if (method === "playlists" && can("createPlaylist"))
      target.append(
        button(
          "新建源内歌单",
          async () => {
            const name = await ask("源内歌单名称");
            if (name) {
              await call("createPlaylist", { name });
              refresh();
            }
          },
          "primary",
        ),
      );
    if (method === "playlist" && can("savePlaylist") && !data.mine) target.append(button(data.saved ? "取消收藏" : "收藏歌单", async () => {
      await call("savePlaylist", { id: route.id, on: !data.saved }); refresh();
    }));
    if (method === "playlist" && data.mine) {
      const actions = el("div", "actions");
      if (can("renamePlaylist"))
        actions.append(
          button("改名", async () => {
            const name = await ask("歌单名称", data.name);
            if (name) {
              await call("renamePlaylist", { id: route.id, name });
              refresh();
            }
          }),
        );
      if (can("deletePlaylist"))
        actions.append(
          button(
            "删除歌单",
            async () => {
              if (await confirmAction(`删除源内歌单“${data.name}”？`)) {
                await call("deletePlaylist", { id: route.id });
                navigate({ view: "playlists" });
              }
            },
            "danger",
          ),
        );
      target.append(actions);
    }
    if (method === "album" && can("saveAlbum"))
      target.append(
        button(data.album.saved ? "取消收藏专辑" : "收藏专辑", async () => {
          await call("saveAlbum", { id: route.id, on: !data.album.saved });
          refresh();
        }),
      );
    if (method === "artist" && can("followArtist"))
      target.append(
        button(data.artist.following ? "取消关注" : "关注作者", async () => {
          await call("followArtist", {
            id: route.id,
            on: !data.artist.following,
          });
          refresh();
        }),
      );
    if (method === "show" && can("subscribeShow"))
      target.append(
        button(data.show.subscribed ? "取消订阅" : "订阅播客", async () => {
          await call("subscribeShow", {
            id: route.id,
            on: !data.show.subscribed,
          });
          refresh();
        }),
      );
    if (Array.isArray(data)) {
      if (method === "playlists") cards(data, "playlist");
      else if (method === "shows") cards(data, "show");
      else if (method === "stations") cards(data, "stationNext");
      else trackList(data);
      if (!data.length) empty("这里还没有内容");
      return;
    }
    const pageSource = activeSource, pageParams = {...route};
    const pages = () => createTrackPageFeed({source: pageSource, method, context: pageContext, params: pageParams, initial: data, load: sourceApi});
    if (data.tracks?.length) {
      const play = button("播放", () => ctx.player.play(data.tracks.map(track => ({ ...track, source: track.source || pageSource })), 0, pages), "primary");
      play.setAttribute("aria-label", "播放当前列表");
      target.append(play);
    }
    if (method === "playlist")
      trackList(
        data.tracks,
        target,
        data.mine || data.removable
          ? {
              pages,
              ...(data.mine && can("movePlaylistTrack") ? { move: async (from, to) => {
                await call("movePlaylistTrack", { id: route.id, from: (route.offset || 0) + from, to: (route.offset || 0) + to }); refresh();
              } } : {}),
              remove: async (track, index) => {
                await call("removeFromPlaylist", {
                  id: route.id,
                  ids: [track.id],
                });
                refresh();
              },
            }
          : {pages},
      );
    else listKinds(data, {pages});
    const count = [
      "tracks",
      "albums",
      "artists",
      "playlists",
      "shows",
      "episodes",
    ].reduce((sum, key) => sum + (data[key]?.length || 0), 0);
    pagination(data, route, count);
    if (!count) empty("这页没有内容");
  };
  return { render, moreTrack };
};
