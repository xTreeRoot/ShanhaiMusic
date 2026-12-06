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
import { resourceView } from "./resources.mjs";
import { createTrackPageFeed } from "./catalog-pages.mjs";
import { collectionHeader } from "./collection-header.mjs";
import { createBrowseCollection, createBrowseTrackPageFeed, browseTracks } from "./browse-pages.mjs";
export const createViews = (ctx, target, epoch) => {
  let activeSource = ctx.source;
  const viewContexts = new Map(ctx.boot.sources.map(source => [source.info.id, source.context || ""]));
  const info = (id) =>
    ctx.boot.sources.find((item) => item.info.id === (id || activeSource));
  const can = (name, id) => info(id)?.enabled !== false && info(id)?.can.includes(name);
  let disposed = false, rowsListening = false, likesQueued = false;
  const rowStates = [], pendingLikes = new Set();
  const pageCurrent = () => !disposed && (ctx.epoch === undefined || ctx.epoch === epoch);
  const rowCurrent = state => pageCurrent() && (!target.contains || target.contains(state.row))
    && Boolean(info(state.track.source)) && info(state.track.source).enabled !== false
    && (info(state.track.source).context || "") === state.context;
  const paintRow = state => {
    const track = state.track, playing = ctx.player.current?.();
    const current = playing?.id === track.id && playing?.source === track.source
      && (playing.device || "") === (track.device || "");
    state.row.classList.toggle("current", current);
    state.row.setAttribute("aria-current", String(current));
    if (!state.heart) return;
    const known = state.known;
    state.heart.textContent = known ? "♥" : "♡";
    state.heart.setAttribute("aria-pressed", known === null ? "mixed" : String(known));
    state.heart.setAttribute("aria-label", `${known ? "取消源内喜欢" : "源内喜欢"} ${track.name}`);
    state.heart.disabled = state.busy || !rowCurrent(state) || !can(track.showId ? "likeEpisode" : "like", track.source);
  };
  const paintRows = () => { for (const state of rowStates) if (pageCurrent()) paintRow(state); };
  const changedLike = event => {
    const detail = event.detail;
    if (typeof detail?.on !== "boolean") return;
    for (const state of rowStates) {
      if (state.heart && rowCurrent(state) && detail.source === state.track.source && detail.id === state.track.id
        && (detail.context || "") === state.context) {
        state.serial++; state.known = detail.on; state.busy = false; paintRow(state);
      }
    }
  };
  const scheduleLiked = state => {
    if (!can("isLiked", state.track.source)) return;
    pendingLikes.add(state);
    if (likesQueued) return;
    likesQueued = true;
    void Promise.resolve().then(() => {
      likesQueued = false;
      const groups = new Map();
      for (const item of pendingLikes) {
        if (!rowCurrent(item)) continue;
        const key = JSON.stringify([item.track.source, item.context]);
        if (!groups.has(key)) groups.set(key, []);
        groups.get(key).push(item);
      }
      pendingLikes.clear();
      for (const items of groups.values()) {
        for (let start = 0; start < items.length; start += 100) {
          const batch = items.slice(start, start + 100), versions = batch.map(item => item.serial);
          const first = batch[0], context = first.context ? { context: first.context } : {};
          void sourceApi(first.track.source, "isLiked", { ids: [...new Set(batch.map(item => item.track.id))], ...context }).then(result => {
            batch.forEach((item, index) => {
              if (rowCurrent(item) && item.serial === versions[index] && typeof result?.[item.track.id] === "boolean") {
                item.known = result[item.track.id]; paintRow(item);
              }
            });
          }).catch(() => { /* Failed background reads remain unknown; an explicit click retries. */ });
        }
      }
    });
  };
  const toggleRowLike = async state => {
    const track = state.track, method = track.showId ? "likeEpisode" : "like";
    if (!rowCurrent(state) || state.busy || !can(method, track.source)) return;
    const serial = ++state.serial, guard = state.context ? { context: state.context } : {};
    state.busy = true; paintRow(state);
    let before = state.known, read = !can("isLiked", track.source);
    const current = () => rowCurrent(state) && serial === state.serial;
    try {
      if (!read) {
        const result = await sourceApi(track.source, "isLiked", { ids: [track.id], ...guard });
        if (typeof result?.[track.id] !== "boolean") throw Error("来源未返回完整喜欢状态");
        before = result[track.id]; read = true;
      }
      if (!current() || !can(method, track.source)) return;
      const on = before === null ? true : !before;
      await sourceApi(track.source, method, { id: track.id, on, ...guard });
      if (!current()) return;
      state.known = on;
      events.dispatchEvent(new CustomEvent("source-like", { detail: { source: track.source, id: track.id, on, context: state.context } }));
    } catch (error) {
      if (!current()) return;
      state.known = read ? before : null;
      if (error.status === 409 && error.details?.code !== "catalog_context_changed")
        navigate({ view: "settings", source: track.source, plugin: track.source });
      throw error;
    } finally {
      if (current()) { state.busy = false; paintRow(state); }
    }
  };
  const toggleFavorite = async track => {
    if (!pageCurrent()) return;
    const next = await stateApi({ operation: "favorite", track,
      on: !ctx.state.favorites.some(item => item.id === track.id && item.source === track.source) });
    if (!pageCurrent()) return;
    if (!Array.isArray(next.favorites)) throw Error("资料库未返回收藏状态");
    ctx.state.favorites = next.favorites;
    refresh();
  };
  const call = (method, args = {}) => {
    if (!pageCurrent() || (info()?.context || "") !== viewContexts.get(activeSource)) throw Error("来源或账号已变化");
    return sourceApi(activeSource, method, {
    ...(["playlists","playlist","album","saveAlbum","savePlaylist","renamePlaylist","deletePlaylist"].includes(method) && info()?.context ? {context:info().context} : {}), ...args });
  };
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
    content.append(button("加入队列", async () => {
      await ctx.player.enqueue(track);
      if (document.querySelector("#modal-content").firstChild === content) document.querySelector("#modal").close();
    }));
    const favorite = ctx.state.favorites.some(item => item.id === track.id && item.source === track.source);
    content.append(button(favorite ? "取消资料库收藏" : "收藏到资料库", async () => {
      await toggleFavorite(track);
      if (document.querySelector("#modal-content").firstChild === content) document.querySelector("#modal").close();
    }));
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
    const likeMethod = track.showId ? "likeEpisode" : "like";
    if (can(likeMethod, track.source))
      content.append(
        button(can("isLiked", track.source) ? "切换源内喜欢" : "源内喜欢", async () => {
          const context = info(track.source)?.context || "", guard = context ? { context } : {};
          const readable = can("isLiked", track.source);
          const known = readable ? await sourceApi(track.source, "isLiked", { ids: [track.id], ...guard }) : {};
          if (readable && typeof known[track.id] !== "boolean")
            throw new Error("源没有返回完整喜欢状态，未盲目覆盖");
          const on = readable ? !known[track.id] : true;
          await sourceApi(track.source, likeMethod, {
            id: track.id,
            on, ...guard,
          });
          events.dispatchEvent(new CustomEvent("source-like", { detail: { source: track.source, id: track.id, on, context } }));
          toast(on ? "源内喜欢成功" : "已取消源内喜欢");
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
    const list = el("ol", "tracks"), created = [];
    if (ctx.route?.method === "album") list.classList.add("album-tracks");
    if (!rowsListening) {
      rowsListening = true;
      events.addEventListener("track", paintRows);
      events.addEventListener("source-like", changedLike);
    }
    tracks.forEach((track, index) => {
      const row = el("li", "track"),
        cover = el("span", "track-cover", "♫");
      if (track.album?.imageUrl)
        cover.replaceChildren(image(track.album.imageUrl));
      const play = () => {
        if (!pageCurrent() || track.unavailable || !info(track.source) || info(track.source).enabled === false) return;
        return (
          track.resourceUrl
            ? navigate({ view: "resource-detail", source: track.source, track })
            : ctx.player.play(options.queueTracks || tracks, (options.queueOffset || 0) + index, options.pages));
      };
      const main = el("div", "track-main"), title = button("", play, "track-title");
      title.append(el("strong", "", track.name || track.id));
      title.setAttribute("aria-label", `播放 ${track.name}`);
      title.disabled = Boolean(track.unavailable || !info(track.source) || info(track.source).enabled === false);
      row.classList.toggle("unavailable", title.disabled);
      // Only playback is disabled: authors, menus and liking still apply to unavailable media.
      row.setAttribute("data-unavailable", String(title.disabled));
      const credits = el("div", "track-artists");
      const metadata = (method, id) => { if (pageCurrent() && can(method, track.source)) navigate({ method, id, source: track.source }); };
      for (const [at, artist] of (track.artists || []).entries()) {
        if (at) credits.append(el("span", "", ", "));
        if (artist.id && can("artist", track.source)) {
          const link = button(artist.name, () => metadata("artist", artist.id), "track-metadata");
          link.setAttribute("aria-label", `查看歌手 ${artist.name}`); credits.append(link);
        } else credits.append(el("span", "", artist.name || ""));
      }
      if (!track.artists?.length) credits.textContent = artists(track);
      main.append(title, credits);
      const album = el("div", "track-album");
      if (track.album?.id && can("album", track.source)) {
        const link = button(track.album.name, () => metadata("album", track.album.id), "track-metadata");
        link.setAttribute("aria-label", `查看专辑 ${track.album.name}`); album.append(link);
      } else album.textContent = track.album?.name || "";
      const state = { row, track, context: info(track.source)?.context || "", known: null, busy: false, serial: 0 };
      rowStates.push(state); created.push(state);
      const actions = el("span", "track-actions");
      const more = button("⋯", () => pageCurrent() && moreTrack(track));
      more.setAttribute("aria-label", `更多 ${track.name}`); more.setAttribute("aria-haspopup", "dialog");
      actions.append(more);
      if (can(track.showId ? "likeEpisode" : "like", track.source) || can("isLiked", track.source) && !track.showId) {
        state.heart = button("♡", () => toggleRowLike(state), "track-source-like");
        actions.append(state.heart); scheduleLiked(state);
      } else {
        const favorite = ctx.state.favorites.some(item => item.id === track.id && item.source === track.source);
        const star = button(favorite ? "★" : "☆", () => toggleFavorite(track), "track-library-save");
        star.setAttribute("aria-label", `资料库收藏 ${track.name}`); star.setAttribute("aria-pressed", String(favorite)); actions.append(star);
      }
      row.addEventListener("click", event => {
        if (event.target?.closest?.("button, a, input, select")) return;
        void Promise.resolve(play()).catch(error => toast(error.message));
      });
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
        cover, main, album,
        actions,
        el("time", "track-time", formatTime(track.duration / 1000)),
      );
      list.append(row);
    });
    parent.append(list);
    for (const state of created) paintRow(state);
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
  const render = async (route) => {
    activeSource = route.source || ctx.source;
    if (route.view === "library") return library();
    if (route.view === "now") return now();
    if (route.view === "resource" || route.view === "resource-detail") return resourceView(ctx,target,epoch,route);
    if (route.method === "fusion") return fusionView(route);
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
    const collection = method === "album" || method === "playlist";
    const detailActions = collection ? collectionHeader({kind:method,data,can,parent:target,
      openArtist:id=>navigate({method:"artist",source:activeSource,id})}) : null;
    if (!collection) heading(labels[method] || method);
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
    if (method === "playlist" && can("savePlaylist") && !data.mine) detailActions.append(button(data.saved ? "取消收藏" : "收藏歌单", async () => {
      await call("savePlaylist", { id: route.id, on: !data.saved }); refresh();
    }));
    if (method === "playlist" && data.mine) {
      const actions = detailActions;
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
    }
    if (method === "album" && can("saveAlbum"))
      detailActions.append(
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
      if (detailActions) detailActions.prepend(play); else target.append(play);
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
  return { render, moreTrack, dispose() {
    disposed = true; pendingLikes.clear(); rowStates.length = 0;
    events.removeEventListener("track", paintRows); events.removeEventListener("source-like", changedLike);
  } };
};
