/** 通用曲目分页续队列：遵守来源 nextOffset，去重、有限跳过空页，失败不推进游标。 */
const tracksOf = (page, method) => method === 'show' ? page.episodes || [] : page.tracks || [];
const key = track => JSON.stringify([track.source, track.id, track.device || '']);
const continuation = (offset, page, count) => {
  if (page.nextOffset !== undefined && page.nextOffset !== 0) {
    return Number.isInteger(page.nextOffset) && page.nextOffset > offset && page.nextOffset <= 10000000 ? page.nextOffset : offset;
  }
  return Math.min(10000000, offset + count);
};
export const createTrackPageFeed = ({source, method, params, initial, load}) => {
  if (!['search', 'liked', 'playlist', 'artist', 'show'].includes(method) || !initial.more) return null;
  const normalize = tracks => tracks.filter(track => track && typeof track.id === 'string' && track.id).map(track => ({...track, source: track.source || source}));
  const original = normalize(tracksOf(initial, method)), known = new Set(original.map(key));
  const query = Object.fromEntries(Object.entries(params).filter(([name]) => ['id', 'query', 'kind'].includes(name)));
  let offset = continuation(params.offset || 0, initial, tracksOf(initial, method).length), more = offset > (params.offset || 0), pending;
  return () => {
    if (pending) return pending;
    pending = (async () => {
      for (let attempt = 0; more && attempt < 8; attempt++) {
        const page = await load(source, method, {...query, offset});
        const rows = tracksOf(page, method), fresh = normalize(rows).filter(track => { const id = key(track); if (known.has(id)) return false; known.add(id); return true; });
        const next = continuation(offset, page, rows.length);
        more = Boolean(page.more) && next > offset; offset = next;
        if (fresh.length || !more) return {tracks: fresh, more};
      }
      more = false; return {tracks: [], more: false};
    })().finally(() => { pending = null; });
    return pending;
  };
};
