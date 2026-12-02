// 校验和标准化公开磁力链接；不发起网络请求。
const base32 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';

function fromBase32(value) {
  let bits = 0, buffer = 0, hex = '';
  for (const character of value.toUpperCase()) {
    buffer = (buffer << 5) | base32.indexOf(character);
    bits += 5;
    if (bits >= 8) { bits -= 8; hex += ((buffer >>> bits) & 255).toString(16).padStart(2, '0'); }
  }
  return hex;
}

export function parseMagnet(value) {
  if (typeof value !== 'string' || value.length > 65536 || !value.startsWith('magnet:?')) return null;
  let id, name;
  try {
    for (const part of value.slice(8).split('&')) {
      const at = part.indexOf('=');
      if (at < 0) continue;
      const key = part.slice(0, at), text = decodeURIComponent(part.slice(at + 1).replace(/\+/g, ' '));
      if (key === 'dn') name = text;
      if (key !== 'xt') continue;
      const v1 = /^urn:btih:([a-fA-F0-9]{40}|[A-Za-z2-7]{32})$/.exec(text);
      const v2 = /^urn:btmh:1220([a-fA-F0-9]{64})$/.exec(text);
      if (v1) id = v1[1].length === 32 ? fromBase32(v1[1]) : v1[1].toLowerCase();
      if (v2 && !id) id = v2[1].toLowerCase();
    }
  } catch { return null; }
  return id ? { id, magnet: value, name: name || `磁力资源 ${id.slice(0, 12)}` } : null;
}

export function makeMagnet(hash, name) {
  if (!/^[a-fA-F0-9]{40}$/.test(hash)) return null;
  return `magnet:?xt=urn:btih:${hash.toLowerCase()}&dn=${encodeURIComponent(name)}&tr=${encodeURIComponent('udp://tracker.opentrackr.org:1337/announce')}`;
}

export function sizeText(value) {
  if (!Number.isSafeInteger(value) || value < 0) return '大小待解析';
  if (value >= 1073741824) return `${(value / 1073741824).toFixed(2)} GB`;
  if (value >= 1048576) return `${(value / 1048576).toFixed(1)} MB`;
  if (value >= 1024) return `${(value / 1024).toFixed(1)} KB`;
  return `${value} B`;
}

// 搜索适配参考 Maglev utils/search/providers/{knaben,torrentscsv}.ts（GPL-3.0）；见 NOTICE。

const limit = 100;

export async function searchRequestApi(url, options = {}) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 10000);
  try {
    const response = await fetch(url, { ...options, signal: controller.signal });
    if (!response.ok) throw new Error(`搜索服务返回 HTTP ${response.status}`);
    return await response.json();
  } finally { clearTimeout(timer); }
}

export function parseKnaben(data) {
  if (!Array.isArray(data?.hits)) throw new Error('Knaben 返回格式已变化');
  return data.hits.flatMap((hit) => {
    if (typeof hit.title !== 'string' || !hit.title.trim()) return [];
    const magnet = parseMagnet(hit.magnetUrl) || parseMagnet(makeMagnet(hit.hash || '', hit.title));
    if (!magnet) return [];
    const category = Math.floor(Number(hit.categoryId?.[0]) / 1000000);
    const resourceType = category === 1 ? 'music' : [2, 3, 6].includes(category) ? 'video' : category === 9 ? 'book' : [4, 7].includes(category) ? 'software' : 'other';
    return [{ ...magnet, name: hit.title, size: safeCount(hit.bytes), seeders: safeCount(hit.seeders), provider: 'Knaben', resourceType }];
  });
}

export function parseTorrentsCSV(data) {
  if (!Array.isArray(data?.torrents)) throw new Error('Torrents-CSV 返回格式已变化');
  return data.torrents.flatMap((hit) => {
    if (typeof hit.name !== 'string' || !hit.name.trim()) return [];
    const magnet = parseMagnet(makeMagnet(hit.infohash || '', hit.name));
    return magnet ? [{ ...magnet, name: hit.name, size: safeCount(hit.size_bytes), seeders: safeCount(hit.seeders), provider: 'Torrents-CSV', resourceType: 'other' }] : [];
  });
}

function safeCount(value) { return Number.isSafeInteger(value) && value >= 0 ? value : undefined; }

async function knaben(query) {
  return parseKnaben(await searchRequestApi('https://api.knaben.org/v1', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: JSON.stringify({ query, search_field: 'title', order_by: 'seeders', order_direction: 'desc', size: limit, from: 0, hide_unsafe: true, hide_xxx: true }),
  }));
}

async function torrentscsv(query) {
  return parseTorrentsCSV(await searchRequestApi(`https://torrents-csv.com/service/search?q=${encodeURIComponent(query)}&size=${limit}`, { headers: { Accept: 'application/json' } }));
}

export async function searchProviders(query, engine) {
  if (!['all', 'knaben', 'torrentscsv'].includes(engine)) throw new Error('请选择有效的搜索源');
  const providers = engine === 'knaben' ? [knaben] : engine === 'torrentscsv' ? [torrentscsv] : [knaben, torrentscsv];
  const results = await Promise.allSettled(providers.map((provider) => provider(query)));
  if (results.every((result) => result.status === 'rejected')) throw new Error(`资源搜索失败：${results.map((result) => result.reason?.message || '服务不可用').join('；')}`);
  const merged = new Map();
  for (const result of results) {
    if (result.status !== 'fulfilled') continue;
    for (const item of result.value) {
      const previous = merged.get(item.id);
      if (!previous || (item.seeders ?? -1) > (previous.seeders ?? -1)) merged.set(item.id, item);
    }
  }
  return [...merged.values()].sort((a, b) => (b.seeders ?? -1) - (a.seeders ?? -1));
}

// 收藏使用宿主隔离存储；搜索缓存有数量上限，下载内容由宿主管理。

export const favorites = () => host.storage.get('favorites') || {};
export const catalog = () => host.storage.get('catalog') || {};

export function remember(items) {
  const entries = new Map(items.map((item) => [item.id, item]));
  for (const item of Object.values(catalog())) if (!entries.has(item.id) && entries.size < 500) entries.set(item.id, item);
  host.storage.set('catalog', Object.fromEntries(entries));
}

export function resource(id) {
  const value = favorites()[id] || catalog()[id];
  if (!value || !parseMagnet(value.magnet)) throw new Error('此资源记录不存在，请重新搜索');
  return value;
}

export function toTrack(item) {
  return {
    id: item.id, name: item.name, duration: 0,
    artists: [{ id: 'resource-index', name: item.provider || '本地资源' }],
    album: { id: 'bittorrent', name: '磁力资源' },
    resourceType: item.resourceType || 'other', resourceUrl: item.magnet,
    description: `${sizeText(item.size)}${item.seeders === undefined ? '' : ` · 做种 ${item.seeders}`}${item.state ? ` · ${stateText(item.state)}` : ''}`,
  };
}

export function stateText(state) {
  return { metadata: '获取文件列表', ready: '等待下载', downloading: '正在下载', paused: '已暂停', complete: '已完成', error: '下载出错' }[state] || state;
}

// 山海通用资源插件：搜索、磁力解析、本地 BT 下载与独立收藏。

const pageSize = 20;
const searches = new Map();

function slice(items, offset) {
  if (!Number.isSafeInteger(offset) || offset < 0) throw new Error('无效的分页偏移');
  const nextOffset = offset + pageSize;
  return { tracks: items.slice(offset, nextOffset).map(toTrack), more: nextOffset < items.length, nextOffset };
}

export async function search({ query, kind = 'tracks', offset = 0 }) {
  if (!['tracks', 'resources'].includes(kind)) return { tracks: [], more: false };
  if (!Number.isSafeInteger(offset) || offset < 0) throw new Error('无效的分页偏移');
  const text = String(query || '').trim();
  if (!text) return { tracks: [], more: false };
  if (/^magnet:/i.test(text)) {
    const item = parseMagnet(text);
    if (!item) throw new Error('磁力链接缺少有效的资源哈希，请粘贴完整链接');
    remember([item]);
    return { tracks: offset === 0 ? [toTrack(item)] : [], more: false };
  }
  const engine = host.setting('searchEngine') || 'all';
  const key = `${engine}:${text}`;
  if (offset === 0) {
    const items = await searchProviders(text, engine);
    remember(items); searches.set(key, items);
    while (searches.size > 4) searches.delete(searches.keys().next().value);
  }
  if (!searches.has(key)) throw new Error('这次搜索已过期，请重新搜索');
  return slice(searches.get(key), offset);
}

export const searchResources = search;

export function home() {
  return { title: '磁力资源', sections: [{ links: [
    { title: '下载任务', page: 'downloads' }, { title: '本地收藏', page: 'favorites' },
  ] }] };
}

async function torrent(options) {
  if (!host.capabilities?.torrent || typeof host.torrent !== 'function') throw new Error('请升级到支持 BT 下载的山海版本');
  return await host.torrent(options);
}

export async function browse({ page }) {
  if (page === 'favorites') return { title: '本地收藏', sections: [{ tracks: Object.values(favorites()).map(toTrack), empty: '还没有收藏的资源' }] };
  if (page !== 'downloads') throw new Error('资源页面不存在');
  const tasks = await torrent({ action: 'list' });
  if (!Array.isArray(tasks)) throw new Error('下载任务返回格式错误');
  const items = tasks.flatMap((task) => {
    const magnet = parseMagnet(task.magnet);
    if (!magnet) return [];
    return [{ ...catalog()[magnet.id], ...magnet, name: task.name || catalog()[magnet.id]?.name || magnet.name, size: task.size, state: task.state }];
  });
  remember(items);
  return { title: '下载任务', sections: [{ tracks: items.map(toTrack), empty: '还没有下载任务' }] };
}

export async function resourceAction({ id, action }) {
  if (!['inspect', 'status', 'start', 'pause', 'resume'].includes(action)) throw new Error('不支持的资源操作');
  const item = resource(id);
  const identifiers = host.storage.get('engineIds') || {};
  const request = ['inspect', 'start'].includes(action) ? { action, magnet: item.magnet } : { action, id: identifiers[id] || id };
  const state = await torrent(request);
  if (!state || typeof state.id !== 'string' || !Array.isArray(state.files)) throw new Error('下载组件返回格式错误');
  identifiers[id] = state.id;
  host.storage.set('engineIds', identifiers);
  return { ...state, name: state.name || item.name };
}

export function account() { return { id: 'local', name: '本地收藏' }; }

export function like({ id, on }) {
  const all = favorites();
  if (on) all[id] = resource(id);
  else delete all[id];
  host.storage.set('favorites', all);
}

export function isLiked({ ids }) {
  const all = favorites();
  return Object.fromEntries(ids.map((id) => [id, Object.prototype.hasOwnProperty.call(all, id)]));
}

export function liked({ offset = 0 } = {}) { return slice(Object.values(favorites()), offset); }
