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
import { createRemoteController } from "./remote.mjs";
export const createPlayer = (ctx) => {
  const audio = document.querySelector("#audio"),
    video = document.querySelector("#video");
  const seek = document.querySelector("#seek"),
    volume = document.querySelector("#volume"),
    mode = document.querySelector("#mode");
  let generation = 0,
    videoMode = false,
    lastSave = 0,
    lastRecorded = "",
    videoGeneration = 0, remoteState = null;
  ctx.queue = ctx.state.queue || [];
  ctx.index = ctx.state.index ?? -1;
  volume.value = ctx.state.settings.volume ?? "70";
  audio.volume = Math.min(1, Math.max(0, Number(volume.value) / 100));
  mode.value = ctx.state.settings.mode || "sequence";
  const current = () => ctx.queue[ctx.index];
  const save = async () => {
    const next = await stateApi({
      operation: "session",
      queue: ctx.queue,
      index: ctx.index,
      position: isRemote() ? Math.max(0,Number(remoteState?.position || 0)/1000) : Number.isFinite(audio.currentTime) ? audio.currentTime : 0,
    });
    ctx.state = next;
  };
  const renderQueue = () => {
    document.querySelector("#queue-count").textContent = String(
      ctx.queue.length,
    );
    const list = document.querySelector("#queue-list");
    list.replaceChildren();
    ctx.queue.forEach((track, index) => {
      const row = el("li", `queue-row ${index === ctx.index ? "current" : ""}`);
      row.append(
        button(`${index + 1}. ${track.name}`, () => playIndex(index)),
        button("↑", async () => {
          if (index === 0) return;
          const active = current();
          [ctx.queue[index - 1], ctx.queue[index]] = [
            ctx.queue[index],
            ctx.queue[index - 1],
          ];
          ctx.index = ctx.queue.indexOf(active);
          renderQueue();
          await save();
        }),
        button("×", async () => {
          const active = current();
          ctx.queue.splice(index, 1);
          ctx.index = ctx.queue.indexOf(active);
          if (ctx.index < 0) {
            audio.pause();
            audio.removeAttribute("src");
            video.pause();
            await remote.stop();
          }
          renderQueue();
          await save();
        }),
      );
      list.append(row);
    });
  };
  const title = () => {
    const track = current();
    document.querySelector("#track-name").textContent =
      track?.name || "还没有播放内容";
    document.querySelector("#track-artist").textContent = track
      ? artists(track)
      : "选择歌曲，或安装信息源插件";
    const cover = document.querySelector("#now-cover");
    cover.replaceChildren();
    if (track?.album?.imageUrl) cover.append(image(track.album.imageUrl));
    else cover.textContent = "♫";
    renderQueue();
  };
  const isRemote = () => ctx.boot.sources.find((item) => item.info.id === current()?.source)?.info.playback === "remote";
  const remote = createRemoteController(sourceApi, (source, state) => {
    if (!isRemote() || current()?.source !== source) return;
    remoteState = state;
    const matched = ctx.queue.findIndex((track) => track.source === source && track.id === state.trackId);
    if (matched >= 0 && matched !== ctx.index) { ctx.index = matched; title(); }
    if (state.trackId && matched < 0) { document.querySelector("#track-name").textContent="远程设备正在播放其他内容"; document.querySelector("#track-artist").textContent=state.device || state.trackId; }
    const playing = Boolean(state.playing);
    const control = document.querySelector("#play-pause");
    control.textContent = playing ? "Ⅱ" : "▶"; control.setAttribute("aria-label", playing ? "暂停" : "播放");
    seek.value = String(state.duration > 0 ? state.position / state.duration * 1000 : 0);
    document.querySelector("#elapsed").textContent = formatTime(state.position / 1000);
    document.querySelector("#duration").textContent = formatTime(state.duration / 1000);
    if (Number.isFinite(state.volume) && document.activeElement !== volume) volume.value=String(state.volume);
    if ("mediaSession" in navigator) navigator.mediaSession.playbackState=playing ? "playing" : "paused";
    events.dispatchEvent(new CustomEvent("time", {detail:state.position / 1000}));
    if (Date.now()-lastSave>5000) {lastSave=Date.now();void save().catch((error) => toast(error.message));}
  }, (error) => toast("远程状态读取失败：" + error.message));
  const stopVideo = () => {
    videoGeneration++;
    videoMode = false;
    video.pause();
    video.removeAttribute("src");
    document.querySelector("#video-stage").classList.add("hidden");
  };
  const playIndex = async (index, position = 0, autoplay = true) => {
    if (index < 0 || index >= ctx.queue.length) return;
    const epoch = ++generation;
    stopVideo();
    audio.pause();
    ctx.index = index;
    const track = current();
    title();
    audio.removeAttribute("src");
    audio.load();
    if (track.unavailable) {
      toast(track.unavailableReason || "该内容不可播放");
      return;
    }
    const info = ctx.boot.sources.find((item) => item.info.id === track.source);
    if (info?.info.playback === "remote") {
      await remote.play(track.source, ctx.queue, index, position, autoplay);
      await save();
      return;
    }
    await remote.stop();
    remoteState = null;
    if (epoch !== generation) return;
    const media = await requestApi("play", {
      source: track.source,
      id: track.id,
      quality: ctx.state.settings.quality || "high",
      video: false,
    });
    if (epoch !== generation) return;
    audio.src = new URL(media.url, document.baseURI).href;
    audio.load();
    audio.addEventListener(
      "loadedmetadata",
      () => {
        if (epoch !== generation) return;
        if (position > 0)
          audio.currentTime = Math.min(position, audio.duration || position);
      },
      { once: true },
    );
    events.dispatchEvent(new CustomEvent("track", { detail: track }));
    if (autoplay) {
      try {
        await audio.play();
      } catch (error) {
        if (epoch === generation) toast(`播放尚未开始：${error.message}`);
      }
    }
    await save();
  };
  const play = (tracks, index = 0) => {
    ctx.queue = [...tracks].slice(0, 2000);
    return playIndex(index);
  };
  const enqueue = async (track) => {
    if (ctx.queue.length >= 2000) throw new Error("队列上限 2000");
    ctx.queue.push(track);
    renderQueue();
    await save();
    toast("已加入播放队列");
  };
  const next = async (delta = 1) => {
    if (!ctx.queue.length) return;
    if (mode.value === "shuffle" && ctx.queue.length > 1) {
      let target = ctx.index;
      while (target === ctx.index)
        target = Math.floor(Math.random() * ctx.queue.length);
      return playIndex(target);
    }
    const index = ctx.index + delta;
    if (index >= 0 && index < ctx.queue.length) return playIndex(index);
    if (ctx.radio && delta > 0) {
      const tracks = await sourceApi(ctx.radio.source, "stationNext", {
        id: ctx.radio.id,
      });
      if (tracks.length) {
        ctx.queue.push(...tracks);
        return playIndex(index);
      }
    }
    audio.pause();
    if (isRemote()) await remote.pause();
    await save();
  };
  const toggle = async () => {
    if (!current()) return toast("先选一首内容");
    const info = ctx.boot.sources.find(
      (item) => item.info.id === current().source,
    );
    if (info?.info.playback === "remote") {
      await remote.toggle();
      await save();
      return;
    }
    if (!audio.src) return playIndex(ctx.index);
    if (audio.paused) await audio.play();
    else audio.pause();
  };
  const seekTo = (seconds) => {
    if (!Number.isFinite(seconds)) return;
    if (isRemote()) return remote.seek(seconds).then(save);
    if (!audio.src) return;
    audio.currentTime = Math.max(0, seconds);
    if (videoMode) video.currentTime = audio.currentTime;
    void save().catch((error) => toast(error.message));
  };
  const toggleVideo = async () => {
    if (videoMode) {
      stopVideo();
      return;
    }
    const track = current();
    if (!track) return;
    if (isRemote()) return toast("此来源由远程设备播放视频");
    const epoch = ++videoGeneration;
    const media = await requestApi("play", {
      source: track.source,
      id: track.id,
      quality: ctx.state.settings.videoQuality || "auto",
      video: true,
    });
    if (epoch !== videoGeneration) return;
    video.src = new URL(media.url, document.baseURI).href;
    videoMode = true;
    document.querySelector("#video-stage").classList.remove("hidden");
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
    video.load();
  };
  audio.addEventListener("playing", () => {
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
    if (isRemote()) return;
    document.querySelector("#play-pause").textContent = "▶";
    document.querySelector("#play-pause").setAttribute("aria-label", "播放");
    video.pause();
    if ("mediaSession" in navigator) navigator.mediaSession.playbackState="paused";
    void save().catch((error) => toast(error.message));
  });
  audio.addEventListener("ended", () => {
    if (mode.value === "loop") {
      audio.currentTime = 0;
      void audio.play().catch((error) => toast(error.message));
    } else void next().catch((error) => toast(error.message));
  });
  audio.addEventListener("error", () => {
    if (audio.src)
      toast(
        `浏览器未能解码媒体（${audio.error?.code || "未知"}）。HLS、分离音视频及原生 VLC 格式不保证等价支持。`,
      );
  });
  video.addEventListener("error", () =>
    toast("视频解码失败；音频保持独立播放。"),
  );
  audio.addEventListener("timeupdate", () => {
    if (isRemote()) return;
    const duration = audio.duration || 0;
    seek.value = String(duration ? (audio.currentTime / duration) * 1000 : 0);
    document.querySelector("#elapsed").textContent = formatTime(
      audio.currentTime,
    );
    document.querySelector("#duration").textContent = formatTime(duration);
    if (
      videoMode &&
      video.readyState >= 2 &&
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
  volume.addEventListener("input", () => {
    audio.volume = Number(volume.value) / 100;
  });
  volume.addEventListener("change", async () => {
    if (isRemote()) await remote.volume(Number(volume.value));
    ctx.state = await stateApi({
      operation: "settings",
      settings: { volume: volume.value },
    });
  });
  mode.addEventListener("change", async () => {
    ctx.state = await stateApi({
      operation: "settings",
      settings: { mode: mode.value },
    });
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
  document
    .querySelector("#queue-close")
    .addEventListener("click", () =>
      document.querySelector("#queue-panel").classList.add("hidden"),
    );
  document
    .querySelector("#now-title")
    .addEventListener("click", () => navigate({ view: "now" }));
  document
    .querySelector("#fullscreen")
    .addEventListener("click", () =>
      video.requestFullscreen?.().catch((error) => toast(error.message)),
    );
  document.querySelector("#pip").addEventListener("click", () => {
    if (video.requestPictureInPicture)
      void video
        .requestPictureInPicture()
        .catch((error) => toast(error.message));
    else toast("此浏览器不支持画中画");
  });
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
  title();
  return {
    play,
    playIndex,
    enqueue,
    current,
    seekTo,
    toggleVideo,
    save,
    dispose: () => remote.dispose(),
    restore: () => {
      if (current())
        return playIndex(ctx.index, ctx.state.position || 0, false);
    },
  };
};
