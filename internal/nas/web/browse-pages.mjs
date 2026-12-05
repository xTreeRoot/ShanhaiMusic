/** 对齐桌面Browse：单栏目详情才续页，多栏目“更多”保持导航；令牌只交回插件。 */
const fields = ['tracks', 'albums', 'artists', 'playlists', 'shows', 'stations', 'links'];
const bytes = text => new TextEncoder().encode(text).length;
const validToken = value => typeof value === 'string' && bytes(value) <= 4096;
const count = section => fields.reduce((sum, field) => sum + (section[field]?.length || 0), 0);
export const browseTracks = data => (data?.sections || []).flatMap(section => section.tracks || []);
export const browseContinuation = (data, visited) => {
  if (data?.sections?.length !== 1 || visited.size >= 2000 || [...visited].some(token => !validToken(token)) || [...visited].reduce((total, token) => total + bytes(token), 0) > 131072) return '';
  const section = data.sections[0], next = section.morePage;
  return count(section) > 0 && validToken(next) && next && !visited.has(next) ? next : '';
};
const consume = (data, visited) => ({
  next: browseContinuation(data, visited),
  data: {...data, sections: (data?.sections || []).map(section => data.sections.length === 1 ? {...section, morePage: ''} : {...section})},
});
const itemKey = (field, item) => field === 'tracks' ? JSON.stringify([item.source || '', item.id, item.device || '']) : field === 'links' ? item.page : item.id;
const appendItems = (previous, incoming, field) => {
  const result = [...(previous || [])], seen = new Set(result.map(item => itemKey(field, item)));
  for (const item of incoming || []) { const key = itemKey(field, item); if (!seen.has(key)) { seen.add(key); result.push(item); } }
  return result;
};
/** 保留栏目身份和原顺序；只有两边唯一的同名同布局栏目才跨位置合并。 */
export const appendBrowseSections = (previous, incoming) => {
  const result = previous.map(section => ({...section})); let added = false;
  for (const [index, section] of incoming.entries()) {
    const matches = candidate => (candidate.title || '') === (section.title || '') && (candidate.trackLayout || '') === (section.trackLayout || '');
    let at = -1;
    if (previous.length === 1 && incoming.length === 1) at = 0;
    else if (index < previous.length && matches(previous[index])) at = index;
    else if (previous.filter(matches).length === 1 && incoming.filter(matches).length === 1) at = previous.findIndex(matches);
    if (at < 0) { result.push({...section}); added ||= count(section) > 0; continue; }
    const before = count(result[at]);
    for (const field of fields) if (section[field]?.length) result[at][field] = appendItems(result[at][field], section[field], field);
    added ||= count(result[at]) > before;
  }
  return {sections: result, added};
};
export const createBrowseCollection = ({source, context, page = '', initial, load, current = () => true}) => {
  const visited = new Set([page]); let {data, next} = consume(initial, visited), pending;
  return {
    get data() { return data; },
    get next() { return next; },
    get visited() { return [...visited]; },
    read() {
      if (pending) return pending;
      if (!next || !current()) return Promise.resolve(false);
      const token = next;
      pending = Promise.resolve().then(() => load(source, 'browse', {page: token, ...(context ? {context} : {})})).then(reply => {
        if (!current()) return false;
        visited.add(token);
        const incoming = consume(reply, visited), combined = appendBrowseSections(data.sections, incoming.data.sections);
        data = {...data, sections: combined.sections}; next = combined.added ? incoming.next : '';
        return true;
      }).finally(() => { pending = null; });
      return pending;
    },
  };
};
const descriptorValid = page => page && page.method === 'browse' && typeof page.source === 'string' && page.source.length > 0 && page.source.length <= 128 &&
  typeof page.context === 'string' && /^[a-f0-9]{64}$/.test(page.context) && validToken(page.page) && page.page.length > 0 &&
  Array.isArray(page.visited) && page.visited.length > 0 && page.visited.length <= 2000 && page.visited.every(validToken) && new Set(page.visited).size === page.visited.length &&
  page.visited.reduce((total, value) => total + bytes(value), 0) <= 131072 && !page.visited.includes(page.page) &&
  (page.id === undefined || page.id === '') && (page.query === undefined || page.query === '') && (page.kind === undefined || page.kind === '') && (page.offset === undefined || page.offset === 0);
const normalize = (tracks, source) => tracks.filter(track => track?.id && typeof track.id === 'string').map(track => ({...track, source: track.source || source}));
const trackKey = track => JSON.stringify([track.source, track.id, track.device || '']);
const makeFeed = (descriptor, tracks, load) => {
  const {source, context} = descriptor, visited = new Set(descriptor.visited), known = new Set(normalize(tracks, source).map(trackKey));
  let next = descriptor.page, pending;
  const read = () => {
    if (pending) return pending;
    pending = (async () => {
      for (let empty = 0; next && empty < 8; empty++) {
        const token = next, data = await load(source, 'browse', {page: token, ...(context ? {context} : {})});
        visited.add(token); next = browseContinuation(data, visited);
        const fresh = normalize(browseTracks(data), source).filter(track => { const key = trackKey(track); if (known.has(key)) return false; known.add(key); return true; });
        if (fresh.length || !next) return {tracks: fresh, more: Boolean(next)};
      }
      next = ''; return {tracks: [], more: false};
    })().finally(() => { pending = null; });
    return pending;
  };
  read.snapshot = () => {
    const page = {source, context, method: 'browse', page: next, visited: [...visited]};
    return next && descriptorValid(page) ? page : null;
  };
  return read;
};
export const createBrowseTrackPageFeed = ({source, context, collection, load}) => collection.next
  ? makeFeed({source, context, page: collection.next, visited: collection.visited}, browseTracks(collection.data), load) : null;
export const restoreBrowseTrackPageFeed = (descriptor, tracks, load) => descriptorValid(descriptor) ? makeFeed(descriptor, tracks, load) : null;
