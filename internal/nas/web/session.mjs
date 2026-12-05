/** 会话串行写入及有界keepalive检查点；旧页面/迟到请求由后台writer序号隔离。 */
const shape = state => JSON.stringify([
  (state.queue || []).map(track => [track.source, track.id, track.device || '', track.name || '', track.duration || 0, track.url || '', track.album?.id || '', track.album?.name || '', (track.artists || []).map(artist => [artist.id || '', artist.name || '']), Boolean(track.unavailable)]),
  state.order || [], state.index ?? -1, state.continuation ? ['source','context','method','id','query','kind','page','label'].map(key => state.continuation[key] || '').concat([state.continuation.offset || 0,state.continuation.visited || []]) : null,
  state.settings?.shuffle || 'false', state.settings?.repeat || 'off',
]);
export const createSessionWriter = ({initial, snapshot, send, publish, retireCatalog}) => {
  const id = globalThis.crypto?.randomUUID?.() || 'page_' + Date.now().toString(36) + '_' + Math.random().toString(36).slice(2);
  const base = initial.sessionWrite?.revision || '';
  let sequence = 0, chain = Promise.resolve(), confirmedShape = null, inFlightBytes = 0, disposed = false;
  const input = () => ({...snapshot(), write: {id, base, sequence: ++sequence}});
  const persist = async (request, options) => {
    const next = await send(request, options).catch(error => {
      if (error.details?.code !== 'catalog_context_changed' || !request.continuation) throw error;
      retireCatalog(request.continuation);
      if (request.write.sequence !== sequence || disposed) return null;
      return send({...request, continuation: null}, options);
    });
    if (disposed || !next) return next;
    if (next.sessionWrite?.id === id) confirmedShape = shape(next);
    if (request.write.sequence === sequence) publish(next);
    return next;
  };
  const queue = request => {
    const result = chain.catch(() => {}).then(() => persist(request)); chain = result; return result;
  };
  return {
    save: () => disposed ? Promise.resolve(null) : queue(input()),
    flush() {
      if (disposed) return Promise.resolve(null);
      let request = input();
      const bytes = new TextEncoder().encode(JSON.stringify(request)).length;
      // Fetch shares a64KiB keepalive budget across requests. Leave headroom
      // and fall back to a compact progress-only checkpoint for large queues.
      if (bytes > 49152 || inFlightBytes + bytes > 61440) {
        const track = request.queue[request.index];
        if (!track || confirmedShape !== shape(request)) return queue(request);
        request = {operation:'sessionProgress', write:request.write, index:request.index, position:request.position,
          track:{source:track.source,id:track.id,...(track.device ? {device:track.device} : {})}};
      }
      const size = new TextEncoder().encode(JSON.stringify(request)).length;
      if (size + inFlightBytes > 61440) return queue(input());
      inFlightBytes += size;
      return persist(request, {keepalive:true}).finally(() => { inFlightBytes -= size; });
    },
    dispose: () => { disposed = true; },
  };
};
