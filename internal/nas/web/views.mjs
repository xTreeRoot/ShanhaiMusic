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
} from "./api.mjs";
import { editDiscovery } from "./discovery.mjs";
export const createViews = (ctx, target, epoch) => {
  let activeSource = ctx.source;
  const info = (id) =>
    ctx.boot.sources.find((item) => item.info.id === (id || activeSource));
  const can = (name, id) => info(id)?.can.includes(name);
  const call = (method, args = {}) => sourceApi(activeSource, method, args);
  const heading = (title, subtitle = "") => {
    target.append(
      el("div", "eyebrow", info()?.info.name || "山海资料库"),
      el("h1", "", title),
    );
    if (subtitle) target.append(el("p", "subtitle", subtitle));
  };
  const section = (title, action) => {
    const wrap = el("section", "section"),
      head = el("div", "section-heading");
    head.append(el("h2", "", title));
    if (action) head.append(action);
    wrap.append(head);
    target.append(wrap);
    return wrap;
  };
  const empty = (message) => target.append(el("div", "empty", message));
  const refresh = () => navigate({ ...ctx.route });
  const portable = (track) => ({
    source: track.source,
    id: track.id,
    ...(track.source === "local" ? { device: "nas" } : {}),
    title: track.name,
    artist: artists(track),
    kind: track.resourceType === "video" ? "video" : "audio",
    duration: track.duration,
  });
  const addFusion = async (track) => {
    ctx.state = await requestApi("state");
    const content = el("div");
    content.append(el("h2", "", "加入融合歌单"));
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
    content.append(el("h2", "", track.name));
    content.append(
      button("加入融合歌单", () => addFusion(track)),
      button("查看评论", () => {
        document.querySelector("#modal").close();
        navigate({
          method: "comments",
          source: track.source,
          id: track.id,
          offset: 0,
          title: track.name,
        });
      }),
    );
    for (const artist of track.artists || []) {
      if (artist.id)
        content.append(
          button(`作者 · ${artist.name}`, () => {
            document.querySelector("#modal").close();
            navigate({ method: "artist", source: track.source, id: artist.id });
          }),
        );
    }
    if (track.album?.id)
      content.append(
        button(`专辑 · ${track.album.name}`, () => {
          document.querySelector("#modal").close();
          navigate({
            method: "album",
            source: track.source,
            id: track.album.id,
          });
        }),
      );
    if (can("addToPlaylist", track.source))
      content.append(
        button("加入源内歌单", async () => {
          const lists = await sourceApi(track.source, "playlists");
          const picker = el("div");
          picker.append(el("h2", "", "选择你可写的歌单"));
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
            : ctx.player.play(tracks, index),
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
            ctx.radio = { source: activeSource, id: item.id };
            const tracks = await call(method, { id: item.id });
            await ctx.player.play(tracks);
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
      node.append(
        cover,
        el("strong", "", item.name || item.title || item.id),
        el("small", "", item.description?.slice(0, 65) || item.publisher || ""),
      );
      grid.append(node);
    }
    parent.append(grid);
  };
  const listKinds = (result) => {
    if (result.tracks) trackList(result.tracks);
    if (result.episodes) trackList(result.episodes);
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
      empty("数据源没有推进分页游标，已停止加载。");
      return;
    }
    target.append(button("下一页", () => navigate({ ...route, offset: next })));
    if (route.offset)
      target.append(
        button("返回第一页", () => navigate({ ...route, offset: 0 })),
      );
  };
  const browse = (data) => {
    for (const part of data.sections || []) {
      const wrap = section(
        part.title || "内容",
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
      );
      if (part.subtitle) wrap.append(el("p", "subtitle", part.subtitle));
      if (part.tracks) trackList(part.tracks, wrap);
      cards(part.albums, "album", wrap);
      cards(part.artists, "artist", wrap);
      cards(part.playlists, "playlist", wrap);
      cards(part.shows, "show", wrap);
      cards(part.stations, "stationNext", wrap);
      cards(part.links, "browse", wrap);
      if (part.empty && !part.tracks?.length && !part.playlists?.length)
        wrap.append(el("p", "subtitle", part.empty));
    }
  };
  const library = async () => {
    ctx.state = await requestApi("state");
    heading(
      "你的资料库",
      "融合歌单、资料库收藏和历史独立保存在 NAS；源内喜欢仍写入真实信息源。",
    );
    const actions = el("div", "actions");
    actions.append(
      button(
        "新建融合歌单",
        async () => {
          const title = await ask("歌单名称");
          if (title) {
            ctx.state = await stateApi({
              operation: "fusion",
              fusion: { operation: "create", title, tracks: [] },
            });
            refresh();
          }
        },
        "primary",
      ),
      button("导入音频文件", () =>
        document.querySelector("#media-file").click(),
      ),
    );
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
    const grid = section("融合歌单");
    if (!ctx.state.fusion.playlists.length)
      grid.append(
        el("p", "subtitle", "还没有融合歌单；不同信息源的曲目可以放在一起。"),
      );
    cards(
      ctx.state.fusion.playlists.map((item) => ({
        id: item.id,
        name: item.title,
        description: `${item.tracks.length} 首内容`,
      })),
      "fusion",
      grid,
    );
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
      id: item.id,
      name: item.title,
      artists: [{ name: item.artist }],
      album: { imageUrl: item.artwork },
      duration: item.duration,
      resourceType: item.kind,
    }));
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
      empty("选择一首内容后，歌词和评论会在这里显示。");
      return;
    }
    activeSource = track.source;
    heading(track.name, artists(track));
    const actions = el("div", "actions");
    actions.append(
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
    target.append(actions);
    if (!can("lyrics", track.source)) {
      empty("此信息源没有歌词能力");
      return;
    }
    const data = await call("lyrics", { id: track.id });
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
    target.append(lyrics);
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
      empty("此信息源未提供当前能力，请切换其他页面或信息源。");
      target.append(
        button("打开插件中心", () => navigate({ view: "plugins" })),
      );
      return;
    }
    const data = await call(method, {
      ...Object.fromEntries(
        Object.entries(route).filter(([key]) =>
          ["id", "page", "query", "kind", "offset"].includes(key),
        ),
      ),
    });
    if (method === "comments") return comments(route, data);
    if (method === "home" || method === "browse") {
      heading(
        data.title || info().info.name,
        data.subtitle || data.description,
      );
      if (method === "home" && info()?.discovery?.sections?.length) {
        target.append(button("首页栏目",()=>editDiscovery(info())));
        if (!data.sections?.length) empty(Object.values(info().discovery.selection.enabled).some(Boolean) ? "首页暂无内容。" : "首页栏目已全部关闭，可在“首页栏目”中重新开启。");
      }
      browse(data);
      if (activeSource === "local" && ctx.boot.localCount === 0) {
        empty(
          ctx.boot.scanning
            ? "正在扫描资料库，点击刷新读取结果。"
            : "资料库还没有音频。先导入本地文件，或者安装外部信息源插件。",
        );
        target.append(
          button(
            "导入文件 / 融合资料库",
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
    if (data.tracks?.length)
      target.append(
        button("播放当前页全部", () => ctx.player.play(data.tracks), "primary"),
      );
    if (method === "playlist")
      trackList(
        data.tracks,
        target,
        data.mine || data.removable
          ? {
              remove: async (track, index) => {
                await call("removeFromPlaylist", {
                  id: route.id,
                  ids: [track.id],
                });
                refresh();
              },
            }
          : {},
      );
    else listKinds(data);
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
  return { render };
};
