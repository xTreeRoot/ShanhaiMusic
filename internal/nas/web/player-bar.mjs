/** 桌面式当前歌曲操作和音量；保留来源能力/账号代际，拒绝迟到的写入结果。 */
import { sourceApi, stateApi, events, navigate, toast } from "./api.mjs";

export const createPlayerBar = (ctx, { current, audio, volume, isRemote, remoteVolume, trackReady = () => true }) => {
  const like = document.querySelector("#current-like"), more = document.querySelector("#current-more");
  const mute = document.querySelector("#mute"), lyrics = document.querySelector("#current-lyrics");
  const queue = document.querySelector("#bar-queue"), bindings = [];
  let disposed = false, epoch = 0, identity = "", known = null, busy = false;
  let volumeSequence = 0, volumeJobs = 0, volumeChain = Promise.resolve();
  let previousVolume = Number(ctx.state.settings.volumeBeforeMute) || Number(volume.value) || 50;
  const sourceOf = track => trackReady() ? ctx.boot.sources.find(item => item.info.id === track?.source && item.enabled !== false) : undefined;
  const methodOf = track => track?.showId ? "likeEpisode" : "like";
  const supports = (track, method) => Boolean(sourceOf(track)?.can.includes(method));
  const bind = (node, event, handler) => {
    if (!node) return;
    const run = event => { try { return Promise.resolve(handler(event)).catch(error => { if (!disposed) toast(error.message); }); } catch (error) { if (!disposed) toast(error.message); } };
    node.addEventListener(event, run);
    bindings.push(() => node.removeEventListener(event, run));
  };
  const paintLike = () => {
    const track = current(), read = supports(track, "isLiked"), write = supports(track, methodOf(track));
    const visible = Boolean(track && (write || read && !track.showId));
    like?.classList.toggle("hidden", !visible);
    if (like) {
      like.disabled = !visible || !write || busy;
      like.setAttribute("aria-pressed", known === null ? "mixed" : String(known));
      like.setAttribute("aria-label", known ? "取消源内喜欢" : "源内喜欢");
    }
    if (more) more.disabled = !track || !trackReady();
    if (lyrics) lyrics.disabled = !track || !trackReady();
  };
  const matches = (version, track, revision) => !disposed && epoch === version
    && current()?.id === track.id && current()?.source === track.source
    && (current()?.showId || "") === (track.showId || "")
    && Boolean(sourceOf(track)) && (sourceOf(track).context || "") === revision;
  const readLike = async (track, revision) => {
    const result = await sourceApi(track.source, "isLiked", { ids: [track.id], ...(revision ? { context: revision } : {}) });
    if (typeof result?.[track.id] !== "boolean") throw Error("来源未返回完整喜欢状态");
    return result[track.id];
  };
  const refresh = (force = false) => {
    const track = current(), source = sourceOf(track), revision = source?.context || "";
    const next = JSON.stringify([track?.source, track?.id, track?.showId, revision, source?.can]);
    if (!force && next === identity) { paintLike(); return; }
    identity = next;
    const version = ++epoch;
    known = null; busy = false;
    paintLike();
    if (!track || !supports(track, "isLiked")) return;
    void readLike(track, revision).then(value => {
      if (matches(version, track, revision)) { known = value; paintLike(); }
    }).catch(() => { /* Background failures remain unknown; the explicit click retries. */ });
  };
  bind(like, "click", async () => {
    const track = current(), method = methodOf(track), revision = sourceOf(track)?.context || "";
    if (disposed || busy || !track || !supports(track, method)) return;
    const version = ++epoch;
    busy = true; paintLike();
    let before = known;
    let readSucceeded = !supports(track, "isLiked");
    try {
      // A cached heart is not authority to invert a platform setting.
      if (supports(track, "isLiked")) before = await readLike(track, revision);
      readSucceeded = true;
      if (!matches(version, track, revision) || !supports(track, method)) return;
      known = before;
      const on = before === null ? true : !before;
      await sourceApi(track.source, method, { id: track.id, on, ...(revision ? { context: revision } : {}) });
      if (!matches(version, track, revision)) return;
      known = on;
      events.dispatchEvent(new CustomEvent("source-like", { detail: { source: track.source, id: track.id, on, context: revision } }));
    } catch (error) {
      if (!matches(version, track, revision)) return;
      known = readSucceeded ? before : null;
      if (error.status === 409 && error.details?.code !== "catalog_context_changed")
        navigate({ view: "settings", source: track.source, plugin: track.source });
      toast(error.message);
    } finally {
      if (matches(version, track, revision)) { busy = false; paintLike(); }
    }
  });
  const changed = event => {
    const track = current(), detail = event.detail;
    if (disposed || !track || detail?.source !== track.source || detail.id !== track.id || typeof detail.on !== "boolean"
      || (detail.context || "") !== (sourceOf(track)?.context || "")) return;
    ++epoch;
    known = detail.on; busy = false; paintLike();
  };
  events.addEventListener("source-like", changed);
  const menu = event => {
    const track = current();
    if (!track || disposed || !trackReady()) return;
    event?.preventDefault();
    events.dispatchEvent(new CustomEvent("track-menu", { detail: track }));
  };
  bind(more, "click", menu);
  bind(document.querySelector("#now-title"), "contextmenu", menu);
  bind(document.querySelector("#now-title"), "keydown", event => {
    if (event.key === "ContextMenu" || event.key === "F10" && event.shiftKey) menu(event);
  });
  bind(lyrics, "click", () => { if (!disposed && current() && trackReady()) navigate({ view: "now" }); });
  bind(queue, "click", () => { if (!disposed) document.querySelector("#queue-panel").classList.toggle("hidden"); });

  const paintVolume = () => {
    const percent = Math.min(100, Math.max(0, Number(volume.value) || 0));
    audio.volume = percent / 100;
    if (percent > 0) previousVolume = percent;
    mute?.setAttribute("aria-pressed", String(percent === 0));
    mute?.setAttribute("aria-label", percent === 0 ? "取消静音" : "静音");
  };
  const commitVolume = () => {
    paintVolume();
    const value = String(Math.round(audio.volume * 100)), remembered = String(previousVolume);
    const sequence = ++volumeSequence, target = isRemote() ? current()?.source : "";
    volumeJobs++;
    const job = volumeChain.catch(() => {}).then(async () => {
      if (disposed) return;
      // A queued gesture must not set the volume on a newly selected source.
      if (target && target === current()?.source && isRemote()) await remoteVolume(Number(value));
      if (disposed) return;
      await stateApi({ operation: "settings", settings: { volume: value, volumeBeforeMute: remembered } });
      if (!disposed && sequence === volumeSequence) {
        ctx.state.settings.volume = value;
        ctx.state.settings.volumeBeforeMute = remembered;
      }
    }).finally(() => { volumeJobs--; });
    volumeChain = job;
    return job;
  };
  bind(volume, "input", paintVolume);
  bind(volume, "change", commitVolume);
  bind(mute, "click", () => {
    if (disposed) return;
    const percent = Number(volume.value);
    if (percent > 0) previousVolume = percent;
    volume.value = percent > 0 ? "0" : String(Math.min(100, Math.max(1, previousVolume || 50)));
    return commitVolume();
  });
  paintVolume();
  return {
    refresh,
    remoteVolume(percent) {
      if (disposed || volumeJobs || document.activeElement === volume || !Number.isFinite(percent)) return;
      volume.value = String(Math.min(100, Math.max(0, percent)));
      paintVolume();
    },
    dispose() { disposed = true; ++epoch; events.removeEventListener("source-like", changed); for (const unbind of bindings) unbind(); },
  };
};
