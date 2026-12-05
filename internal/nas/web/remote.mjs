/** 通用远程播放器控制：队列索引按来源映射，状态只采信来源返回值，串行化操作并丢弃过期结果。 */
export const createRemoteController = (call, onState, onError, timers = { set: (callback, delay) => setTimeout(callback, delay), clear: (handle) => clearTimeout(handle) }) => {
  let active = "", epoch = 0, timer, chain = Promise.resolve();
  const serial = (task) => { const result = chain.catch(() => {}).then(task); chain = result; return result; };
  const clear = () => { if (timer !== undefined) timers.clear(timer); timer = undefined; };
  const read = async (source, version) => {
    if (active !== source || epoch !== version) return;
    const state = await call(source, "remoteState");
    if (!state || typeof state.playing !== "boolean") throw Error("来源未返回有效远程状态");
    if (active !== source || epoch !== version) return;
    onState(source, state);
    clear();
    timer = timers.set(() => { timer = undefined; void serial(() => read(source, version)).catch(onError); }, 1500);
    return state;
  };
  const command = (method, params = {}) => {
    const source = active, version = epoch;
    if (!source) return Promise.resolve();
    clear();
    return serial(async () => {
      if (active !== source || epoch !== version) return;
      await call(source, method, params);
      if (active === source && epoch === version) return read(source, version);
    });
  };
  return {
    play(source, queue, index, position = 0, autoplay = true) {
      if (!queue[index] || queue[index].source !== source) return Promise.reject(Error("远程队列位置无效"));
      const ids = queue.filter((track) => track.source === source).map((track) => track.id);
      const from = queue.slice(0, index).filter((track) => track.source === source).length;
      const previous = active, version = ++epoch;
      active = source; clear();
      return serial(async () => {
        if (previous && previous !== source) await call(previous, "remotePause");
        if (epoch !== version || active !== source) return;
        if (autoplay) await call(source, "remotePlay", { ids, from, position: Math.round(position * 1000) });
        if (epoch === version && active === source) return read(source, version);
      });
    },
    toggle() {
      const source = active, version = epoch;
      if (!source) return Promise.resolve();
      clear();
      return serial(async () => {
        if (active !== source || epoch !== version) return;
        const state = await call(source, "remoteState");
        if (!state || typeof state.playing !== "boolean") throw Error("来源未返回有效远程状态");
        if (active !== source || epoch !== version) return;
        await call(source, state.playing ? "remotePause" : "remoteResume");
        if (active === source && epoch === version) return read(source, version);
      });
    },
    pause: () => command("remotePause"),
    resume: () => command("remoteResume"),
    seek: (seconds) => Number.isFinite(seconds) && seconds >= 0 ? command("remoteSeek", { position: Math.round(seconds * 1000) }) : Promise.resolve(),
    volume: (percent) => Number.isFinite(percent) && percent >= 0 && percent <= 100 ? command("remoteVolume", { percent: Math.round(percent) }) : Promise.resolve(),
    stop() {
      const previous = active; active = ""; ++epoch; clear();
      return previous ? serial(() => call(previous, "remotePause")) : Promise.resolve();
    },
    dispose() { active = ""; ++epoch; clear(); },
  };
};
