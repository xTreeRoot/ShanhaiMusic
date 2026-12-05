/** 通用曲目分页续队列：固定来源/账号代际，保存安全游标，去重及有限跳空页。 */
import { createRadioFeed } from './radio.mjs';
import { restoreBrowseTrackPageFeed } from './browse-pages.mjs';
const methods = ['search', 'liked', 'playlist', 'artist', 'show'];
const tracksOf = (page, method) => method === 'show' ? page.episodes || [] : page.tracks || [];
const key = track => JSON.stringify([track.source, track.id, track.device || '']);
const normalize = (tracks, source) => tracks.filter(track => track && typeof track.id === 'string' && track.id).map(track => ({...track, source: track.source || source}));
const continuation = (offset, page, count) => {
  if (page.nextOffset !== undefined && page.nextOffset !== 0) {
    return Number.isInteger(page.nextOffset) && page.nextOffset > offset && page.nextOffset <= 10000000 ? page.nextOffset : offset;
  }
  return Math.min(10000000, offset + count);
};
const validDescriptor = page => page && typeof page.source === 'string' && page.source.length > 0 && page.source.length <= 128 &&
  typeof page.context === 'string' && /^[a-f0-9]{64}$/.test(page.context) && methods.includes(page.method) && Number.isInteger(page.offset) && page.offset >= 0 && page.offset <= 10000000 &&
  (page.id === undefined || typeof page.id === 'string' && page.id.length <= 4096) && (page.query === undefined || typeof page.query === 'string' && page.query.length <= 8192) &&
  (page.kind === undefined || typeof page.kind === 'string' && ['', 'tracks', 'resources', 'albums', 'artists', 'playlists', 'shows'].includes(page.kind)) &&
  (!['playlist', 'artist', 'show'].includes(page.method) || Boolean(page.id));
const makeFeed = ({source, method, context, query, offset: start}, tracks, load, available = true) => {
  const known = new Set(normalize(tracks, source).map(key));
  let offset = start, more = available, pending;
  const snapshot = () => {
    const page = {source, method, context, ...query, offset};
    return more && validDescriptor(page) ? page : null;
  };
  const read = () => {
    if (pending) return pending;
    pending = (async () => {
      for (let attempt = 0; more && attempt < 8; attempt++) {
        const page = await load(source, method, {...query, offset, ...(context ? {context} : {})});
        const rows = tracksOf(page, method), fresh = normalize(rows, source).filter(track => { const id = key(track); if (known.has(id)) return false; known.add(id); return true; });
        const next = continuation(offset, page, rows.length);
        more = Boolean(page.more) && next > offset; offset = next;
        if (fresh.length || !more) return {tracks: fresh, more};
      }
      more = false; return {tracks: [], more: false};
    })().finally(() => { pending = null; });
    return pending;
  };
  read.snapshot = snapshot;
  return read;
};
export const createTrackPageFeed = ({source, method, context, params, initial, load}) => {
  if (!methods.includes(method) || !initial.more) return null;
  const query = Object.fromEntries(Object.entries(params).filter(([name]) => ['id', 'query', 'kind'].includes(name)));
  const offset = continuation(params.offset || 0, initial, tracksOf(initial, method).length);
  return makeFeed({source, method, context, query, offset}, tracksOf(initial, method), load, offset > (params.offset || 0));
};
export const restoreTrackPageFeed = (page, tracks, load) => {
  if (page?.method === 'stationNext') return createRadioFeed(page, tracks, load);
  if (page?.method === 'browse') return restoreBrowseTrackPageFeed(page, tracks, load);
  if (!validDescriptor(page)) return null;
  const query = Object.fromEntries(Object.entries(page).filter(([name]) => ['id', 'query', 'kind'].includes(name)));
  return makeFeed({source: page.source, method: page.method, context: page.context, offset: page.offset, query}, tracks, load);
};
