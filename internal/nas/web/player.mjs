/** 浏览器播放链路：音频主时钟、可选静音视频、真实媒体错误与用户隔离会话。 */
import {
  requestApi,
  sourceApi,
  stateApi,
  events,
  el,
  button,
  toast,
  artists,
  formatTime,
  image,
  navigate,
} from "./api.mjs";
import { mountMedia } from "./media-engine.mjs";
import { createRemoteController } from "./remote.mjs";
import { createPlayOrder } from "./play-order.mjs";
import { restoreTrackPageFeed } from "./catalog-pages.mjs";
import { createRadioFeed } from "./radio.mjs";
import { createSessionWriter } from "./session.mjs";
import { createPlayerBar } from "./player-bar.mjs";
export const createPlayer = (ctx) => {
  const audio = document.querySelector("#audio"),
    video = document.querySelector("#video");
  const seek = document.querySelector("#seek"),
    volume = document.querySelector("#volume"),
    shuffleControl = document.querySelector("#shuffle"),
    repeatControl = document.querySelector("#repeat");
  let generation = 0,
    videoMode = false,
    videoLoading = false, videoIdentity = "", disposed = false,
    lastSave = 0,
    lastRecorded = "",
    videoGeneration = 0, pendingPosition = null, remoteState = null, audioTransport, videoTransport, audioURL="",audioType="", loading, feed = null, pageJob = null, pageEpoch = 0, pageError = "", orderEpoch = 0, radioStart = null, waitingPage = null;
  ctx.queue = ctx.state.queue || [];
  ctx.index = ctx.state.index ?? -1;
  volume.value = ctx.state.settings.volume ?? "70";
  audio.volume = Math.min(1, Math.max(0, Number(volume.value) / 100));
  let shuffled = ctx.state.settings.shuffle === undefined ? ctx.state.settings.mode === "shuffle" : ctx.state.settings.shuffle === "true";
  let repeat = ["off", "all", "one"].includes(ctx.state.settings.repeat) ? ctx.state.settings.repeat : ctx.state.settings.mode === "loop" ? "one" : "off";
  const order = createPlayOrder(ctx.queue.length, ctx.index, shuffled, ctx.state.order);
  const paintModes = () => {
    shuffleControl.setAttribute("aria-pressed", String(shuffled));
    repeatControl.setAttribute("aria-pressed", String(repeat !== "off"));
    repeatControl.setAttribute("aria-label", `循环播放：${{off:"关闭",all:"列表循环",one:"单曲循环"}[repeat]}`);
    repeatControl.title = {off:"关闭循环",all:"列表循环",one:"单曲循环"}[repeat];
    document.querySelector("#repeat-one").classList.toggle("hidden", repeat !== "one");
  };
  const current = () => ctx.queue[ctx.index];
  let bar;
  const writer = createSessionWriter({initial: ctx.state,
    snapshot: () => ({operation: "session", queue: [...ctx.queue], order: order.entries(), continuation: feed?.snapshot?.() || null, settings: {shuffle: String(shuffled), repeat}, index: ctx.index, position: pendingPosition !== null ? pendingPosition : isRemote() ? Math.max(0, Number(remoteState?.position || 0) / 1000) : Number.isFinite(audio.currentTime) ? audio.currentTime : 0}),
    send: stateApi, publish: next => { ctx.state = next; },
    retireCatalog: page => { const active = feed?.snapshot?.(); if (active?.context === page.context && active.source === page.source) { cancelFeed(); renderQueue(); } },
  });
  let resourceHistoryChain=Promise.resolve(), resourceHistoryLast='', resourceHistoryDisposed=false;
  // Plugin resource history uses the same generic recordPlayback contract as desktop.
  // Capture the outgoing track before replacing the queue; serialize all snapshots.
  const recordResourcePlayback=()=>{
    const track=current();if(resourceHistoryDisposed||!track?.resourceParentId||!ctx.boot.sources.find(s=>s.info.id===track.source)?.can.includes('resourceLibrary'))return;
    const position=Math.round(Math.max(0,pendingPosition!==null?pendingPosition:isRemote()?Number(remoteState?.position||0)/1000:Number.isFinite(audio.currentTime)?audio.currentTime:0)*1000);
    const duration=Number.isFinite(audio.duration)?Math.round(audio.duration*1000):Math.max(0,track.duration||0);
    const resource={action:'recordPlayback',id:track.id,track:{...track},position,duration},key=JSON.stringify([track.source,track.id,position,duration]);if(key===resourceHistoryLast)return;resourceHistoryLast=key;
    resourceHistoryChain=resourceHistoryChain.catch(()=>{}).then(()=>resourceHistoryDisposed?undefined:sourceApi(track.source,'resourceLibrary',{resource})).catch(error=>{if(resourceHistoryLast===key)resourceHistoryLast='';if(!resourceHistoryDisposed)toast(error.message);});
  };
  const save = () => {recordResourcePlayback();return writer.save();};
  const flushSession = () => { recordResourcePlayback(); void writer.flush().catch(error => { if (document.visibilityState !== "hidden") toast(error.message); }); };
  const hidden = () => { if (document.visibilityState === "hidden") flushSession(); };
  document.addEventListener?.("visibilitychange", hidden);
  globalThis.addEventListener?.("pagehide", flushSession);
  const cancelFeed = (notify = true) => { ++pageEpoch; ++orderEpoch; feed = null; pageJob = null; pageError = ""; radioStart = null; waitingPage = null; const wasRadio = ctx.radio; ctx.radio = null; if (notify && wasRadio) events.dispatchEvent(new Event("radio")); };
  const contextCurrent = page => {
    if (!page) return true;
    const source = ctx.boot.sources.find(item => item.info.id === page.source);
    return source && source.enabled !== false && source.context === page.context && source.can.includes(page.method);
  };
  const refreshSources = () => { if (feed && !contextCurrent(feed.snapshot?.())) { cancelFeed(); renderQueue(); } bar?.refresh(true); refreshVideo(); };
  const loadPage = () => {
    if (pageJob) return pageJob.promise;
    if (!feed) return Promise.resolve(false);
    if (ctx.queue.length >= 2000) { feed = null; renderQueue(); toast("队列上限 2000"); return Promise.resolve(false); }
    const epoch = pageEpoch, nextPage = feed, descriptor = nextPage.snapshot?.(), job = {};
    if (!contextCurrent(descriptor)) { cancelFeed(); renderQueue(); return Promise.resolve(false); }
    pageError = ""; pageJob = job;
    job.promise = Promise.resolve().then(nextPage).then(async page => {
      if (epoch !== pageEpoch) return false;
      if (!contextCurrent(descriptor)) { cancelFeed(); renderQueue(); return false; }
      const known = new Set(ctx.queue.map(track => JSON.stringify([track.source, track.id, track.device || ""])));
      for (const track of page.tracks || []) {
        const id = JSON.stringify([track.source, track.id, track.device || ""]);
        if (!known.has(id) && ctx.queue.length < 2000) { known.add(id); ctx.queue.push(track); }
      }
      order.append(ctx.queue.length);
      if (!page.more || ctx.queue.length >= 2000) feed = null;
      if (nextPage.radio && !page.tracks?.length) pageError = "电台暂时没有更多内容";
      await save(); return true;
    }).catch(error => { if (epoch === pageEpoch) { if (error.details?.code === "catalog_context_changed") { cancelFeed(); renderQueue(); void save().catch(error => toast(error.message)); } else pageError = error.message; toast(error.message); } return false; }).finally(() => {
      if (pageJob === job) { pageJob = null; renderQueue(); }
    });
    renderQueue(); return job.promise;
  };
  const stopPlayback = async () => {
    const epoch = ++generation; loading = null; pendingPosition = 0;
    audioTransport?.destroy(); audioTransport = undefined; audioURL = ""; audioType = "";
    audio.pause(); audio.removeAttribute("src"); audio.load(); stopVideo(); remoteState = null;
    pendingPosition = null; title();
    document.querySelector("#elapsed").textContent = "0:00"; document.querySelector("#duration").textContent = "0:00"; seek.value = "0";
    document.querySelector("#play-pause").setAttribute("aria-label", "播放");
    if ("mediaSession" in navigator) { navigator.mediaSession.metadata = null; navigator.mediaSession.playbackState = "none"; }
    events.dispatchEvent(new CustomEvent("track", {detail: null}));
    try { await remote.stop(); } finally { if (generation === epoch) await save(); }
  };
  const renderQueue = () => {
    document.querySelector("#queue-count").textContent = String(
      ctx.queue.length,
    );
    const list = document.querySelector("#queue-list");
    list.replaceChildren();
    order.entries().forEach((index, displayIndex) => {
      const track = ctx.queue[index];
      const row = el("li", `queue-row ${index === ctx.index ? "current" : ""}`);
      row.setAttribute("aria-current", String(index === ctx.index));
      const art = el("span", "queue-cover", "♫"), identity = el("div", "queue-identity");
      if (track.album?.imageUrl) art.replaceChildren(image(track.album.imageUrl));
      const select = button(track.name || track.id, () => index !== ctx.index && playIndex(index), "queue-track");
      select.setAttribute("aria-label", `播放队列第${displayIndex + 1}项 ${track.name}`);
      identity.append(select);
      const credits = el("small", "queue-artists");
      const source = ctx.boot.sources.find(item => item.info.id === track.source && item.enabled !== false);
      for (const [at, artist] of (track.artists || []).entries()) {
        if (at) credits.append(el("span", "", ", "));
        if (artist.id && source?.can.includes("artist")) credits.append(button(artist.name, () => navigate({method: "artist", source: track.source, id: artist.id})));
        else credits.append(el("span", "", artist.name || ""));
      }
      identity.append(credits);
      const more = button("⋯", () => events.dispatchEvent(new CustomEvent("track-menu", {detail: track})));
      more.setAttribute("aria-label", `队列第${displayIndex + 1}项更多操作 ${track.name}`); more.setAttribute("aria-haspopup", "dialog");
      const menu = event => { event.preventDefault(); events.dispatchEvent(new CustomEvent("track-menu", {detail: track})); };
      row.addEventListener("contextmenu", menu);
      row.addEventListener("keydown", event => { if (event.key === "ContextMenu" || event.key === "F10" && event.shiftKey) { event.stopPropagation(); menu(event); } });
      row.append(art, identity, el("time", "queue-duration", formatTime((track.duration || 0) / 1000)), more,
        button("↑", async () => {
          if (displayIndex === 0) return;
          ++orderEpoch;
          if (shuffled && !ctx.radio) order.swap(displayIndex - 1, displayIndex);
          else {
            [ctx.queue[index - 1], ctx.queue[index]] = [ctx.queue[index], ctx.queue[index - 1]];
            if (ctx.index === index) ctx.index--; else if (ctx.index === index - 1) ctx.index++;
          }
          renderQueue();
          await save();
        }),
        button("×", async () => {
          const removedCurrent = index === ctx.index;
          ++orderEpoch;
          ctx.queue.splice(index, 1);
          order.remove(index);
          if (removedCurrent) { ctx.index = -1; cancelFeed(); await stopPlayback(); }
          else { if (index < ctx.index) ctx.index--; title(); await save(); }
        }),
      );
      row.children[row.children.length - 2].setAttribute("aria-label", `上移队列第${displayIndex + 1}项 ${track.name}`);
      row.children[row.children.length - 2].disabled = displayIndex === 0;
      row.children[row.children.length - 1].setAttribute("aria-label", `移除队列第${displayIndex + 1}项 ${track.name}`);
      list.append(row);
    });
    const more = document.querySelector("#queue-page");
    more?.replaceChildren();
    if (more && ctx.radio) {
      more.append(el("span", "radio-label", ctx.radio.label || ctx.radio.id));
      const exit = button("×", endRadio); exit.setAttribute("aria-label", "退出电台"); more.append(exit);
    }
    if (more && feed) {
      const action = button(pageJob ? "…" : pageError ? "重试" : "更多", loadPage);
      action.disabled = Boolean(pageJob); action.setAttribute("aria-label", pageError ? "重试读取队列" : "读取后续队列");
      more.append(action);
    }
  };
  const title = () => {
    const track = current();
    document.querySelector("#track-name").textContent =
      track?.name || "尚未播放";
    document.querySelector("#track-artist").textContent = track
      ? artists(track)
      : "";
    const cover = document.querySelector("#now-cover");
    cover.replaceChildren();
    if (track?.album?.imageUrl) cover.append(image(track.album.imageUrl));
    else cover.textContent = "♫";
    bar?.refresh();
    refreshVideo();
    renderQueue();
  };
  const isRemote = () => ctx.boot.sources.find((item) => item.info.id === current()?.source)?.info.playback === "remote";
  const remote = createRemoteController(sourceApi, (source, state) => {
    if (!isRemote() || current()?.source !== source) return;
    remoteState = state;
    const matched = current()?.source === source && current()?.id === state.trackId ? ctx.index : ctx.queue.findIndex((track) => track.source === source && track.id === state.trackId);
    if (matched >= 0 && matched !== ctx.index) { ctx.index = matched; title(); events.dispatchEvent(new CustomEvent("track", {detail: current()})); }
    if (state.trackId && matched < 0) { document.querySelector("#track-name").textContent="远程设备正在播放其他内容"; document.querySelector("#track-artist").textContent=state.device || state.trackId; }
    bar?.refresh();
    const playing = Boolean(state.playing);
    const control = document.querySelector("#play-pause");
    control.textContent = playing ? "Ⅱ" : "▶"; control.setAttribute("aria-label", playing ? "暂停" : "播放");
    seek.value = String(state.duration > 0 ? state.position / state.duration * 1000 : 0);
    document.querySelector("#elapsed").textContent = formatTime(state.position / 1000);
    document.querySelector("#duration").textContent = formatTime(state.duration / 1000);
    if (Number.isFinite(state.volume)) bar?.remoteVolume(state.volume);
    if ("mediaSession" in navigator) navigator.mediaSession.playbackState=playing ? "playing" : "paused";
    events.dispatchEvent(new CustomEvent("time", {detail:state.position / 1000}));
    if (Date.now()-lastSave>5000) {lastSave=Date.now();void save().catch((error) => toast(error.message));}
  }, (error) => toast("远程状态读取失败：" + error.message));
  const videoSource = () => {
    const track = current();
    if (disposed || !track || track.unavailable || track.resourceParentId) return;
    return ctx.boot.sources.find(source => source.info.id === track.source && source.enabled !== false
      && source.info.playback !== "remote" && source.can.includes("video"));
  };
  const videoKey = () => videoSource() ? JSON.stringify([current().source, current().id, videoSource().context || ""]) : "";
  const fullscreenSupported = () => typeof video.requestFullscreen === "function" && document.fullscreenEnabled !== false;
  const pipSupported = () => typeof video.requestPictureInPicture === "function" && document.pictureInPictureEnabled !== false;
  const paintVideo = () => {
    const available = Boolean(videoSource()), control = document.querySelector("#video-toggle");
    control.classList.toggle("hidden", !available);
    control.disabled = !available || videoLoading;
    control.setAttribute("aria-pressed", String(videoMode));
    control.setAttribute("aria-label", videoMode ? "收起视频" : "切换视频");
    for (const [id, supported] of [["#fullscreen", fullscreenSupported()], ["#pip", pipSupported()]]) {
      const button = document.querySelector(id);
      button.classList.toggle("hidden", !supported);
      button.disabled = disposed || !videoMode || videoLoading || video.readyState < 1 || !supported;
    }
  };
  const refreshVideo = () => {
    if (videoIdentity && videoIdentity !== videoKey()) stopVideo();
    paintVideo();
  };
  const stopVideo = () => {
    videoGeneration++;
    videoMode = false;
    videoLoading = false; videoIdentity = "";
    videoTransport?.destroy();videoTransport=undefined;for(const track of video.querySelectorAll?.("track")||[])track.remove();
video.pause();
    video.removeAttribute("src");
    document.querySelector("#video-stage").classList.add("hidden");
    paintVideo();
  };
  const playIndex = (index, position = 0, autoplay = true, onFailure) => {
    const work = loadIndex(index, position, autoplay, onFailure);
    const job = { epoch: generation, playRequested: false, promise: null };
    job.promise = work.finally(() => { if (loading === job) loading = null; });
    loading = job;
    return job.promise;
  };
  const loadIndex = async (index, position = 0, autoplay = true, onFailure) => {
    recordResourcePlayback();
    if (index < 0 || index >= ctx.queue.length) return;
    const epoch = ++generation;
    waitingPage = null;
    pendingPosition = Math.max(0, position);
    stopVideo();
    audio.pause();
    ctx.index = index;
    const track = current();
    title();
    events.dispatchEvent(new CustomEvent("track", {detail: track}));
    audioTransport?.destroy();audioTransport=undefined;audioURL="";audioType="";
 audio.removeAttribute("src");
    audio.load();
    if (track.unavailable) {
      toast(track.unavailableReason || "该内容不可播放");
      return;
    }
    const info = ctx.boot.sources.find((item) => item.info.id === track.source);
    if (info?.info.playback === "remote") {
      await remote.play(track.source, ctx.queue, index, position, autoplay);
      pendingPosition = null;
      await save();
      return;
    }
    await remote.stop();
    remoteState = null;
    if (epoch !== generation) return;
    const media = await requestApi("play", {
      source: track.source,
      id: track.id,
      device: track.device || "",
      quality: ctx.state.settings.quality || "high",
      video: false,
      engine: ctx.state.settings.engine || "native",
    });
    if (epoch !== generation) return;
    audioURL = new URL(media.url, document.baseURI).href;
    audioType = media.type;
    const adaptive = /hls|m3u8|mpegurl|dash|mpd/i.test(media.type);
    audio.addEventListener("loadedmetadata", () => {
      if (epoch !== generation) return;
      audio.currentTime = Math.min(position, audio.duration || position);
      pendingPosition = null;
      void save().catch(error => toast(error.message));
    }, { once: true });
    audioTransport = mountMedia(audio, audioURL, media.type, error => {
      if (epoch !== generation) return;
      if (onFailure) void onFailure(error, epoch);
      else toast(error.message);
    }, autoplay && adaptive);
    if (autoplay && !adaptive) {
      try {
        await audio.play();
      } catch (error) {
        if (epoch === generation) {
          if (onFailure) void onFailure(error, epoch);
          else toast(`播放尚未开始：${error.message}`);
        }
      }
    }
    await save();
    if (epoch === generation && ctx.queue.length - order.position(ctx.index) <= 2 && !pageError) void loadPage();
  };
  const play = (tracks, index = 0, pages, radio = null, position = 0) => {
    if (!Array.isArray(tracks) || !tracks.length) return Promise.resolve();
    recordResourcePlayback();
    const nextFeed = pages ? pages() : null;
    cancelFeed();
    ctx.queue = [...tracks].slice(0, 2000);
    ctx.radio = radio;
    index = Math.max(0, Math.min(ctx.queue.length - 1, Math.trunc(index) || 0));
    order.reset(ctx.queue.length, index, shuffled && !radio);
    feed = radio ? createRadioFeed(radio, ctx.queue, sourceApi) : nextFeed;
    events.dispatchEvent(new Event("radio"));
    return playIndex(index, Number.isFinite(position) ? Math.max(0,position) : 0);
  };
  const endRadio = async () => {
    if (!ctx.radio) return;
    const keep = order.entries().slice(0, order.position(ctx.index) + 1), oldIndex = ctx.index;
    cancelFeed();
    ctx.queue = keep.map(index => ctx.queue[index]);
    ctx.index = keep.indexOf(oldIndex);
    order.reset(ctx.queue.length, ctx.index, false);
    title(); await save();
  };
  const startRadio = (source, station) => {
    const info = ctx.boot.sources.find(item => item.info.id === source);
    const radio = {source, context: info?.context, method: "stationNext", id: station.id, label: station.name || station.id};
    if (!contextCurrent(radio)) return Promise.reject(Error("电台来源已变更"));
    const firstFeed = createRadioFeed(radio, [], sourceApi);
    if (!firstFeed) return Promise.reject(Error("电台信息无效"));
    if (ctx.radio?.source === source && ctx.radio.id === radio.id && ctx.radio.context === radio.context) return audio.paused ? toggle() : Promise.resolve();
    const key = JSON.stringify(radio);
    if (radioStart?.key === key) return radioStart.promise;
    const job = {key, generation}, pending = firstFeed(); radioStart = job;
    job.promise = pending.then(page => {
      if (radioStart !== job || generation !== job.generation || !contextCurrent(radio)) return;
      if (!page.tracks.length) throw Error("电台暂时没有可播放内容");
      return play(page.tracks, 0, undefined, radio);
    }).catch(error => { if (radioStart === job && generation === job.generation) throw error; }).finally(() => { if (radioStart === job) radioStart = null; });
    return job.promise;
  };
  const enqueue = async (track) => {
    if (ctx.queue.length >= 2000) throw new Error("队列上限 2000");
    ctx.queue.push(track);
    order.append(ctx.queue.length);
    renderQueue();
    await save();
    toast("已加入播放队列");
  };
  const next = async (delta = 1, automatic = false) => {
    if (!ctx.queue.length) return;
    const position = order.position(ctx.index) + delta;
    const intent = orderEpoch;
    let index = order.at(position);
    if (index >= 0) return playIndex(index);
    if (delta > 0 && feed) {
      if (waitingPage) return waitingPage.promise;
      const job = {epoch: generation, at: ctx.index}; waitingPage = job;
      audio.pause(); video.pause();
      job.promise = Promise.resolve(isRemote() ? remote.pause() : undefined).then(loadPage).then(() => {
        if (waitingPage !== job || job.epoch !== generation || job.at !== ctx.index || intent !== orderEpoch) return;
        waitingPage = null;
        const target = order.at(position);
        if (target >= 0) return playIndex(target);
        if (ctx.radio || pageError) return save();
        if (!automatic || repeat === "all") return playIndex(order.at(0));
        return save();
      }).finally(() => { if (waitingPage === job) waitingPage = null; });
      return job.promise;
    }
    if ((!automatic && delta < 0 || !ctx.radio && (!automatic || repeat === "all")) && ctx.queue.length) return playIndex(order.at(delta > 0 ? 0 : ctx.queue.length - 1));
    audio.pause();
    if (isRemote()) await remote.pause();
    await save();
  };
  const toggle = async () => {
    if (!current()) return toast("先选一首内容");
    if (waitingPage) { waitingPage = null; ++orderEpoch; audio.pause(); video.pause(); await save(); return; }
    if (loading) {
      const job = loading;
      if (job.playRequested) return;
      job.playRequested = true;
      await job.promise;
      if (job.epoch !== generation) return;
    }
    const info = ctx.boot.sources.find(
      (item) => item.info.id === current().source,
    );
    if (info?.info.playback === "remote") {
      await remote.toggle();
      await save();
      return;
    }
    if (!audio.src || audio.error) return playIndex(ctx.index, ctx.state.position || 0);
    if (audio.paused) await audio.play();
    else audio.pause();
  };
  const seekTo = (seconds) => {
    if (!Number.isFinite(seconds)) return;
    if (isRemote()) return remote.seek(seconds).then(save);
    if (!audio.src) return;
    pendingPosition = null;
    audio.currentTime = Math.max(0, seconds);
    if (videoMode) video.currentTime = audio.currentTime;
    void save().catch((error) => toast(error.message));
  };
  const toggleVideo = async () => {
    if (videoMode) {
      stopVideo();
      return;
    }
    if (videoLoading || !videoSource()) return;
    const track = current();
    const epoch = ++videoGeneration;
    videoLoading = true; videoIdentity = videoKey(); paintVideo();
    try {
      const media = await requestApi("play", {
        source: track.source,
        id: track.id,
        device: track.device || "",
        quality: ctx.state.settings.videoQuality || "auto",
        video: true,
        engine: ctx.state.settings.engine || "native",
      });
      if (epoch !== videoGeneration || videoIdentity !== videoKey()) return;
      video.addEventListener(
        "loadedmetadata",
        () => {
          if (epoch === videoGeneration) {
            video.currentTime = audio.currentTime;
            if (!audio.paused)
              void video.play().catch((error) => toast(error.message));
          }
        },
        { once: true },
      );
      videoTransport=mountMedia(video,new URL(media.url,document.baseURI).href,media.type,(error)=>{if(epoch===videoGeneration)toast(error.message)});
      if(ctx.boot.sources.find(x=>x.info.id===track.source)?.can.includes("lyrics")){
       const captions=document.createElement("track");captions.kind="subtitles";captions.label="歌词 / 字幕";captions.srclang="zh";captions.default=true;
       const address=new URL("./api/subtitles",document.baseURI);address.searchParams.set("source",track.source);address.searchParams.set("id",track.id);address.searchParams.set("duration",String(track.duration||0));captions.src=address.href;video.append(captions);
      }
      videoMode = true;
      document.querySelector("#video-stage").classList.remove("hidden");
    } catch (error) {
      if (epoch === videoGeneration) throw error;
    } finally {
      if (epoch === videoGeneration) { videoLoading = false; if (!videoMode) videoIdentity = ""; paintVideo(); }
    }
  };
  audio.addEventListener("playing", () => {
    if (!current()) return;
    document.querySelector("#play-pause").textContent = "Ⅱ";
    document.querySelector("#play-pause").setAttribute("aria-label", "暂停");
    if (videoMode) void video.play().catch((error) => toast(error.message));
    const track = current(),
      key = track ? `${generation}:${track.source}:${track.id}` : "";
    if (track && key !== lastRecorded) {
      lastRecorded = key;
      void sourceApi(track.source, "played", { track })
        .then(() => {
          events.dispatchEvent(new Event("history"));
        })
        .catch((error) => toast(error.message));
    }
    if ("mediaSession" in navigator && track) {
      try {
        navigator.mediaSession.metadata = new MediaMetadata({
          title: track.name,
          artist: artists(track),
          album: track.album?.name || "",
        });
        navigator.mediaSession.playbackState = "playing";
      } catch {
        /* 系统未授予媒体会话时继续页面播放。 */
      }
    }
  });
  audio.addEventListener("pause", () => {
    if (!current()) { if ("mediaSession" in navigator) navigator.mediaSession.playbackState = "none"; return; }
    if (isRemote() || pendingPosition !== null) return;
    document.querySelector("#play-pause").textContent = "▶";
    document.querySelector("#play-pause").setAttribute("aria-label", "播放");
    video.pause();
    if ("mediaSession" in navigator) navigator.mediaSession.playbackState="paused";
    void save().catch((error) => toast(error.message));
  });
  audio.addEventListener("ended", () => {
    if (repeat === "one") {
      audio.currentTime = 0;
      void audio.play().catch((error) => toast(error.message));
    } else void next(1, true).catch((error) => toast(error.message));
  });
  audio.addEventListener("timeupdate", () => {
    if (isRemote() || pendingPosition !== null) return;
    const duration = audio.duration || 0;
    seek.value = String(duration ? (audio.currentTime / duration) * 1000 : 0);
    document.querySelector("#elapsed").textContent = formatTime(
      audio.currentTime,
    );
    document.querySelector("#duration").textContent = formatTime(duration);
    if (
      videoMode &&
      video.readyState >= 2 &&
      !video.seeking &&
      Math.abs(video.currentTime - audio.currentTime) > 0.5
    )
      video.currentTime = audio.currentTime;
    events.dispatchEvent(
      new CustomEvent("time", { detail: audio.currentTime }),
    );
    if (Date.now() - lastSave > 5000) {
      lastSave = Date.now();
      void save().catch((error) => toast(error.message));
    }
  });
  seek.addEventListener("change", () =>
    Promise.resolve(seekTo((Number(seek.value) / 1000) * (isRemote() ? Number(remoteState?.duration || 0) / 1000 : audio.duration || 0))).catch((error) => toast(error.message)),
  );
  shuffleControl.addEventListener("click", () => {
    ++orderEpoch;
    shuffled = !shuffled;
    order.reset(ctx.queue.length, ctx.index, shuffled && !ctx.radio);
    paintModes(); renderQueue();
    return save().catch(error => toast(error.message));
  });
  repeatControl.addEventListener("click", () => {
    repeat = {off:"all",all:"one",one:"off"}[repeat];
    paintModes();
    return save().catch(error => toast(error.message));
  });
  document
    .querySelector("#play-pause")
    .addEventListener("click", () =>
      toggle().catch((error) => toast(error.message)),
    );
  document
    .querySelector("#previous")
    .addEventListener("click", () =>
      next(-1).catch((error) => toast(error.message)),
    );
  document
    .querySelector("#next")
    .addEventListener("click", () =>
      next().catch((error) => toast(error.message)),
    );
  document
    .querySelector("#video-toggle")
    .addEventListener("click", () =>
      toggleVideo().catch((error) => toast(error.message)),
    );
  document.querySelector("#video-close").addEventListener("click", stopVideo);
  document
    .querySelector("#queue-toggle")
    .addEventListener("click", () =>
      document.querySelector("#queue-panel").classList.toggle("hidden"),
    );
  document.querySelector("#queue-panel").addEventListener("scroll", event => {
    const panel = event.currentTarget;
    if (panel.scrollHeight - panel.scrollTop - panel.clientHeight < 60 && !pageError) void loadPage();
  });
  document
    .querySelector("#queue-close")
    .addEventListener("click", () =>
      document.querySelector("#queue-panel").classList.add("hidden"),
    );
  document
    .querySelector("#now-title")
    .addEventListener("click", () => navigate({ view: "now" }));
  for (const [id, supported, request] of [["#fullscreen", fullscreenSupported, () => video.requestFullscreen()], ["#pip", pipSupported, () => video.requestPictureInPicture()]]) {
    document.querySelector(id).addEventListener("click", () => {
      if (disposed || !videoMode || videoLoading || video.readyState < 1 || !supported()) return;
      try { void Promise.resolve(request()).catch(error => { if (!disposed) toast(error.message); }); }
      catch (error) { toast(error.message); }
    });
  }
  video.addEventListener("loadedmetadata", paintVideo);
  video.addEventListener("emptied", paintVideo);
  if ("mediaSession" in navigator) {
    for (const [action, handler] of Object.entries({
      play: () => isRemote() ? remote.resume() : audio.play(),
      pause: () => isRemote() ? remote.pause() : audio.pause(),
      previoustrack: () => next(-1),
      nexttrack: () => next(),
      seekto: (event) => seekTo(event.seekTime),
    })) {
      try {
        navigator.mediaSession.setActionHandler(action, (event) => { void Promise.resolve(handler(event)).catch((error) => toast(error.message)); });
      } catch {
        /* 不支持的系统动作留给页面控件。 */
      }
    }
  }
  const qualityChanged = async event => {
    if (!current() || isRemote()) return;
    if (["quality", "engine"].includes(event.detail.key)) {
      const position = pendingPosition ?? audio.currentTime ?? 0;
      const paused = audio.paused, oldURL = audioURL, oldType = audioType, oldVideo = videoMode;
      let restored = false, lease;
      const recover = async (error, epoch) => {
        if (generation !== epoch || restored) return;
        restored = true;
        if (oldURL) {
          pendingPosition = position;
          audioTransport?.destroy();
          audioURL = oldURL; audioType = oldType;
          audio.addEventListener("loadedmetadata", () => {
            if (generation !== epoch) return;
            audio.currentTime = Math.min(position, audio.duration || position);
            pendingPosition = null;
            if (!paused) void audio.play().catch(e => toast(e.message));
            void save().catch(e => toast(e.message));
          }, { once: true });
          audioTransport = mountMedia(audio, oldURL, oldType, e => toast(e.message), false);
          if (oldVideo) void toggleVideo().catch(e => toast(e.message));
        }
        if (event.detail.previous !== undefined) {
          ctx.state = await stateApi({operation:"settings", settings:{[event.detail.key]:event.detail.previous}});
          events.dispatchEvent(new Event("refresh"));
        }
        toast("新音质加载失败，已尝试恢复上一播放：" + error.message);
      };
      try {
        const change = playIndex(ctx.index, position, !paused, recover);
        const epoch = lease = generation;
        await change;
        if (oldVideo && generation === epoch && !restored) await toggleVideo();
      } catch (error) { await recover(error, lease); }
    } else if (event.detail.key === "videoQuality" && videoMode) {
      stopVideo();
      try { await toggleVideo(); } catch (error) { toast("新画质加载失败，音频继续播放：" + error.message); }
    }
  };
  events.addEventListener("quality-change",qualityChanged);
 const captionSelect=document.querySelector("#subtitle-track");
 const refreshCaptions=()=>{if(!captionSelect)return;captionSelect.replaceChildren();const off=el("option","","关闭");off.value="-1";captionSelect.append(off);for(const [i,track] of Array.from(video.textTracks||[]).entries()){const option=el("option","",track.label||track.language||`字幕 ${i+1}`);option.value=String(i);option.selected=track.mode==="showing";captionSelect.append(option)}};
 video.textTracks?.addEventListener?.("addtrack",refreshCaptions);video.addEventListener("loadedmetadata",refreshCaptions);
 captionSelect?.addEventListener("change",()=>{const selected=Number(captionSelect.value);for(const [i,track]of Array.from(video.textTracks||[]).entries())track.mode=i===selected?"showing":"disabled";if(selected<0)videoTransport?.selectSubtitle(-1)});
  if (contextCurrent(ctx.state.continuation)) feed = restoreTrackPageFeed(ctx.state.continuation, ctx.queue, sourceApi);
  ctx.radio = feed?.radio ? feed.snapshot() : null;
  if (ctx.radio) order.reset(ctx.queue.length, ctx.index, false);
  bar = createPlayerBar(ctx, { current, audio, volume, isRemote, remoteVolume: value => remote.volume(value),
    trackReady: () => !isRemote() || !remoteState?.trackId || remoteState.trackId === current()?.id });
  paintModes(); title();
  return {
    play,
    startRadio,
    endRadio,
    playIndex,
    enqueue,
    refreshSources,
    current,
    seekTo,
    toggleVideo,
    save,
    dispose: () => {disposed=true;stopVideo();bar.dispose();resourceHistoryDisposed=true;writer.dispose();document.removeEventListener?.("visibilitychange",hidden);globalThis.removeEventListener?.("pagehide",flushSession);cancelFeed(false);++generation;remote.dispose();audioTransport?.destroy();events.removeEventListener("quality-change",qualityChanged);},
    restore: () => {
      if (current())
        return playIndex(ctx.index, ctx.state.position || 0, false);
    },
  };
};
