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

// 媒体身份与类型判断。最终解码与轨道识别由宿主原生播放器完成。
const audioExtensions = new Set(['mp3', 'flac', 'm4a', 'aac', 'wav', 'ogg', 'opus', 'aiff', 'aif', 'alac', 'ape', 'wv', 'wma', 'ac3', 'dts', 'm4b']);
const videoExtensions = new Set(['mp4', 'mkv', 'webm', 'mov', 'm4v', 'avi', 'ts', 'm2ts', 'mpeg', 'mpg', 'ogv', 'flv', 'wmv', 'm3u8']);
const imageExtensions = new Set(['jpg', 'jpeg', 'png', 'webp', 'gif', 'heic', 'avif', 'bmp']);

export function mediaExtension(name) {
  return String(name || '').split(/[?#]/, 1)[0].split('.').pop().toLowerCase();
}

export function mediaType(name) {
  const extension = mediaExtension(name);
  if (audioExtensions.has(extension)) return 'music';
  if (videoExtensions.has(extension)) return 'video';
  if (imageExtensions.has(extension)) return 'image';
  if (['srt', 'ass', 'ssa', 'vtt'].includes(extension)) return 'subtitle';
  return 'other';
}

export function parseMediaLink(text) {
  if (typeof text !== 'string' || text.length > 8192 || /[\s\u0000-\u001f\u007f]/.test(text)) return null;
  const match = /^https:\/\/([^/?#]+)(\/[^?#]*)?(?:[?#]|$)/i.exec(text);
  if (!match || match[1].includes('@') || !match[2]) return null;
  const kind = mediaType(match[2]);
  if (!['music', 'video'].includes(kind)) return null;
  let name;
  try { name = decodeURIComponent(match[2].split('/').pop()); } catch { return null; }
  return { id: 'url:' + text, url: text, name, resourceType: kind, transport: 'stream', provider: '播放链接', providers: ['播放链接'] };
}

export function resourceFileID(parentID, index) {
  if (!Number.isSafeInteger(index) || index < 0) throw new Error('文件索引无效');
  return 'resource-file:' + encodeURIComponent(parentID) + ':' + index;
}

export function parseResourceFileID(id) {
  if (typeof id !== 'string' || !id.startsWith('resource-file:')) return null;
  const at = id.lastIndexOf(':'), index = Number(id.slice(at + 1));
  if (at <= 14 || !/^\d+$/.test(id.slice(at + 1)) || !Number.isSafeInteger(index)) return null;
  try { return { parentID: decodeURIComponent(id.slice(14, at)), index }; } catch { return null; }
}

export function toFileTrack(item, file) {
  return {
    id: resourceFileID(item.id, file.index), name: String(file.name).split(/[\\/]/).pop(), duration: 0,
    artists: [{ id: 'resource-library', name: '本地资源' }], album: { id: item.id, name: item.name },
    resourceType: file.mediaType || mediaType(file.name), resourceParentId: item.id, resourceFileIndex: file.index,
  };
}

export function localFileURL(path) {
  if (typeof path !== 'string' || !path.startsWith('/') || /[\u0000\r\n]/.test(path)) throw new Error('下载文件路径无效');
  return 'file://' + path.split('/').map(encodeURIComponent).join('/');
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
      const best = !previous || (item.seeders ?? -1) > (previous.seeders ?? -1) ? item : previous;
      merged.set(item.id, { ...best, providers: [...new Set([...(previous?.providers || []), ...(item.providers || [item.provider])])].filter(Boolean) });
    }
  }
  const names = engine === 'knaben' ? ['Knaben'] : engine === 'torrentscsv' ? ['Torrents-CSV'] : ['Knaben', 'Torrents-CSV'];
  return { items: [...merged.values()].sort((a, b) => (b.seeders ?? -1) - (a.seeders ?? -1)),
    sources: results.map((result, index) => ({ name: names[index], state: result.status === 'fulfilled' ? 'complete' : 'error', count: result.status === 'fulfilled' ? result.value.length : 0 })) };
}

// 收藏使用宿主隔离存储；搜索缓存有数量上限，下载内容由宿主管理。

export const favorites = () => host.storage.get('favorites') || {};
export const catalog = () => host.storage.get('catalog') || {};
export const resourceFolders = () => host.storage.get('resourceFolders') || [];

export function remember(items) {
  const entries = new Map(items.map((item) => [item.id, item]));
  for (const item of Object.values(catalog())) if (!entries.has(item.id) && entries.size < 500) entries.set(item.id, item);
  host.storage.set('catalog', Object.fromEntries(entries));
}

export function resource(id) {
  const value = favorites()[id] || catalog()[id] || resourceFolders().flatMap(folder => folder.items || []).find(item => item.id === id)
    || (host.storage.get('resourcePlaybackHistory') || []).find(entry => entry.resourceId === id)?.resourceItem;
  if (!value || !(parseMagnet(value.magnet) || parseMediaLink(value.url))) throw new Error('此资源记录不存在，请重新搜索');
  return value;
}

export function toTrack(item) {
  return {
    id: item.id, name: item.name, duration: 0,
    artists: [{ id: 'resource-index', name: item.provider || '本地资源' }],
    album: { id: 'bittorrent', name: '磁力资源' },
    resourceType: item.resourceType || 'other', resourceUrl: item.magnet || item.url,
    resourceSize: item.size, resourceSeeders: item.seeders, resourceSources: item.providers || [item.provider].filter(Boolean),
    resourceTransport: item.transport || 'torrent',
    description: `${sizeText(item.size)}${item.seeders === undefined ? '' : ` · 做种 ${item.seeders}`}${item.state ? ` · ${stateText(item.state)}` : ''}`,
  };
}

export function stateText(state) {
  return { metadata: '获取文件列表', ready: '等待下载', downloading: '正在下载', paused: '已暂停', complete: '已完成', error: '下载出错' }[state] || state;
}

// 资源库业务仅保存在插件独立存储中，不携带宿主路径、账号或原生播放内核。

const maximumLibraryBytes = 512 * 1024;
const listValue = key => host.storage.get(key) || [];

function writeLibraryValue(key, value) {
  if (JSON.stringify(value).length > maximumLibraryBytes) throw new Error('资源库内容过多，请先整理后再保存');
  host.storage.set(key, value);
}

function libraryName(value) {
  const name = String(value || '').trim();
  if (!name || name.length > 120) throw new Error('名称需要为 1–120 个字符');
  return name;
}

export function recordResourceSearch(query, item) {
  const now = Date.now();
  let entries = [{ id: String(now) + '-' + Math.random().toString(36).slice(2, 9), query, label: item?.name || query, at: now },
    ...listValue('resourceSearchHistory').filter(entry => entry.query !== query)].slice(0, 40);
  while (entries.length > 1 && JSON.stringify(entries).length > 100 * 1024) entries.pop();
  writeLibraryValue('resourceSearchHistory', entries);
}

function checkpoint(key, items) { writeLibraryValue('resourceUndo', { key, items }); }

function undoResourceLibrary() {
  const undo = host.storage.get('resourceUndo');
  if (!undo?.key || !Array.isArray(undo.items)) return;
  const current = listValue(undo.key), known = new Set(current.map(entry => entry.id));
  const restored = [...current, ...undo.items.filter(entry => !known.has(entry.id))];
  if (undo.key !== 'resourceFolders') restored.sort((a, b) => (b.updatedAt || b.at || 0) - (a.updatedAt || a.at || 0));
  writeLibraryValue(undo.key, restored);
  host.storage.set('resourceUndo', null);
}

export function resourceLibrarySnapshot() {
  const folders = resourceFolders();
  return {
    searchHistory: listValue('resourceSearchHistory'), favorites: Object.values(favorites()).map(toTrack),
    folders: folders.map(folder => ({ id: folder.id, name: folder.name, createdAt: folder.createdAt, resources: folder.items.map(toTrack) })),
    playbackHistory: listValue('resourcePlaybackHistory'), undoAvailable: !!host.storage.get('resourceUndo'),
  };
}

export async function resolveResourceFile(id, index, actions) {
  const item = resource(id), state = await actions.resourceAction({ id, action: 'inspect' });
  const file = state.files.find(file => file.index === index);
  if (!file) throw new Error('文件列表尚未就绪，请稍后刷新');
  const kind = file.mediaType || mediaType(file.name);
  if (!['music', 'video'].includes(kind)) throw new Error('这个文件不是可播放的音频或视频');
  if (!file.path && !file.url) throw new Error('这个文件尚未下载完成，请先下载');
  return { item, state, file: { ...file, mediaType: kind }, track: toFileTrack(item, { ...file, mediaType: kind }) };
}

export function recordResourcePlayback(input) {
  const parsed = parseResourceFileID(input.id);
  if (!parsed) throw new Error('播放记录的文件身份无效');
  const item = resource(parsed.parentID), entries = listValue('resourcePlaybackHistory');
  const previous = entries.find(entry => entry.id === input.id);
  const position = input.position ?? previous?.position ?? 0;
  const duration = input.duration ?? previous?.duration ?? 0;
  if (![position, duration].every(value => Number.isFinite(value) && value >= 0 && value <= 1e12)) throw new Error('播放进度无效');
  const track = input.track || previous?.track;
  if (!track || track.id !== input.id || track.resourceParentId !== item.id) throw new Error('播放记录缺少资源信息');
  const entry = { id: input.id, resourceId: item.id, resourceItem: item, fileIndex: parsed.index, track, mediaType: track.resourceType,
    position: duration > 0 ? Math.min(position, duration) : position, duration, updatedAt: Date.now() };
  writeLibraryValue('resourcePlaybackHistory', [entry, ...entries.filter(entry => entry.id !== input.id)].slice(0, 200));
}

export async function performResourceLibrary(input = {}, actions) {
  const action = input.action || 'snapshot';
  let searchResult, playable, queue, downloads;
  if (action === 'search') {
    searchResult = await actions.search({ query: input.query, offset: input.offset || 0, kind: 'resources',
      resourceType: input.mediaType || 'all', sort: input.sort || 'seeders', source: input.source || 'all', hideNoSeeders: input.hideNoSeeders });
  } else if (action === 'downloads') {
    downloads = await actions.downloads();
  } else if (action === 'createFolder') {
    const folders = resourceFolders();
    if (folders.length >= 100) throw new Error('目录已达到 100 个，请先整理已有目录');
    let item;
    if (input.resourceId) item = resource(input.resourceId);
    else if (input.url) {
      item = parseMagnet(String(input.url).trim()) || parseMediaLink(String(input.url).trim());
      if (!item) throw new Error('请输入完整磁力链接或 HTTPS 音视频链接');
      remember([item]);
    }
    const folder = { id: 'folder-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2, 10),
      name: libraryName(input.name), createdAt: Date.now(), items: item ? [item] : [] };
    writeLibraryValue('resourceFolders', [...folders, folder]);
  } else if (['renameFolder', 'removeFolder', 'addToFolder', 'removeFromFolder'].includes(action)) {
    const folders = resourceFolders(), folder = folders.find(folder => folder.id === input.id);
    if (!folder) throw new Error('目录不存在，请刷新后重试');
    if (action === 'renameFolder') folder.name = libraryName(input.name);
    if (action === 'addToFolder') {
      const item = resource(input.resourceId);
      if (!folder.items.some(existing => existing.id === item.id)) folder.items.push(item);
    }
    if (action === 'removeFromFolder') folder.items = folder.items.filter(item => item.id !== input.resourceId);
    if (action === 'removeFolder') checkpoint('resourceFolders', [folder]);
    writeLibraryValue('resourceFolders', action === 'removeFolder' ? folders.filter(item => item !== folder) : folders);
  } else if (['removeSearchHistory', 'clearSearchHistory', 'removePlaybackHistory', 'clearPlaybackHistory'].includes(action)) {
    const key = action.includes('Playback') ? 'resourcePlaybackHistory' : 'resourceSearchHistory', entries = listValue(key);
    const removed = action.startsWith('clear') ? entries : entries.filter(entry => entry.id === input.id);
    checkpoint(key, removed);
    writeLibraryValue(key, action.startsWith('clear') ? [] : entries.filter(entry => entry.id !== input.id));
  } else if (action === 'undo') undoResourceLibrary();
  else if (action === 'recordPlayback') recordResourcePlayback(input);
  else if (action === 'playFile') {
    const value = await resolveResourceFile(input.resourceId || input.id, input.fileIndex ?? 0, actions);
    playable = value.track;
    queue = value.state.files.filter(file => (file.path || file.url) && ['music', 'video'].includes(file.mediaType || mediaType(file.name)))
      .map(file => toFileTrack(value.item, file));
  } else if (action !== 'snapshot') throw new Error('不支持的资源库操作');
  return { ...resourceLibrarySnapshot(), ...(searchResult ? { searchResult } : {}), ...(playable ? { playable, queue } : {}), ...(downloads ? { downloads } : {}) };
}

// 山海通用资源插件：搜索、磁力解析、本地 BT 下载与独立收藏。

const pageSize = 20;
const searches = new Map();

function slice(items, offset) {
  if (!Number.isSafeInteger(offset) || offset < 0) throw new Error('无效的分页偏移');
  const nextOffset = offset + pageSize;
  return { tracks: items.slice(offset, nextOffset).map(toTrack), more: nextOffset < items.length, nextOffset };
}

export async function search({ query, kind = 'tracks', offset = 0, resourceType = 'all', sort = 'seeders', source = 'all', hideNoSeeders = false, refresh = false }) {
  if (!['tracks', 'resources'].includes(kind)) return { tracks: [], more: false };
  if (!Number.isSafeInteger(offset) || offset < 0) throw new Error('无效的分页偏移');
  const text = String(query || '').trim();
  if (!text) return { tracks: [], more: false };
  if (/^(magnet:|https:\/\/)/i.test(text)) {
    const item = parseMagnet(text) || parseMediaLink(text);
    if (!item) throw new Error('磁力链接缺少有效的资源哈希，请粘贴完整链接');
    remember([item]);
    if (offset === 0) recordResourceSearch(text, item);
    return { tracks: offset === 0 ? [toTrack(item)] : [], more: false, total: 1 };
  }
  const engine = host.setting('searchEngine') || 'all';
  const key = `${engine}:${text}`;
  if (offset === 0) {
    recordResourceSearch(text);
    if (refresh || !searches.has(key) || Date.now() - searches.get(key).at > 5 * 60 * 1000) {
      const report = await searchProviders(text, engine);
      remember(report.items); searches.set(key, { ...report, at: Date.now() });
    }
    while (searches.size > 4) searches.delete(searches.keys().next().value);
  }
  if (!searches.has(key)) throw new Error('这次搜索已过期，请重新搜索');
  if (!['all', 'music', 'video', 'mixed', 'image', 'book', 'software', 'other'].includes(resourceType)) throw new Error('资源类型无效');
  if (!['seeders', 'size', 'name'].includes(sort)) throw new Error('排序方式无效');
  if (!['all', 'Knaben', 'Torrents-CSV'].includes(source)) throw new Error('搜索源筛选无效');
  const report = searches.get(key);
  const items = report.items.filter(item => (resourceType === 'all' || item.resourceType === resourceType)
    && (source === 'all' || (item.providers || [item.provider]).includes(source)) && (!hideNoSeeders || item.seeders !== 0));
  items.sort(sort === 'size' ? (a, b) => (a.size ?? Infinity) - (b.size ?? Infinity) : sort === 'name' ? (a, b) => a.name.localeCompare(b.name) : (a, b) => (b.seeders ?? -1) - (a.seeders ?? -1));
  return { ...slice(items, offset), total: items.length, resourceSources: report.sources,
    warnings: report.sources.filter(item => item.state === 'error').map(item => `${item.name} 暂不可用，已显示其他来源的结果`) };
}

export const searchResources = search;

export function home() {
  const library = resourceLibrarySnapshot();
  return { title: '磁力资源', sections: [
    { title: '搜索历史', links: library.searchHistory.slice(0, 8).map(entry => ({ title: entry.label, page: 'search:' + encodeURIComponent(entry.query) })) },
    { title: '我的目录', links: library.folders.map(folder => ({ title: folder.name, subtitle: `${folder.resources.length} 条资源`, page: 'folder:' + folder.id })) },
    { title: '最近收藏', tracks: library.favorites.slice(0, 6), morePage: 'favorites', empty: '搜索资源后可以收藏到本机' },
  ] };
}

async function torrent(options) {
  if (!host.capabilities?.torrent || typeof host.torrent !== 'function') throw new Error('请升级到支持 BT 下载的山海版本');
  return await host.torrent(options);
}

export async function browse({ page }) {
  if (page.startsWith('search:')) return { title: '搜索结果', sections: [{ tracks: (await search({ query: decodeURIComponent(page.slice(7)) })).tracks }] };
  if (page === 'folders') return { title: '我的目录', sections: [{ links: resourceLibrarySnapshot().folders.map(folder => ({ title: folder.name, page: 'folder:' + folder.id })) }] };
  if (page.startsWith('folder:')) {
    const folder = resourceLibrarySnapshot().folders.find(item => item.id === page.slice(7));
    if (!folder) throw new Error('目录不存在');
    return { title: folder.name, sections: [{ tracks: folder.resources, empty: '目录中还没有资源' }] };
  }
  if (page === 'watch-history') return { title: '观看历史', sections: [{ tracks: resourceLibrarySnapshot().playbackHistory.map(entry => entry.track), empty: '播放资源后可以在这里继续观看' }] };
  if (page === 'favorites') return { title: '本地收藏', sections: [{ tracks: Object.values(favorites()).map(toTrack), empty: '还没有收藏的资源' }] };
  if (page !== 'downloads') throw new Error('资源页面不存在');
  return { title: '下载任务', sections: [{ tracks: (await resourceDownloads()).map(entry => entry.resource), empty: '还没有下载任务' }] };
}

async function resourceDownloads() {
  const tasks = await torrent({ action: 'list' });
  if (!Array.isArray(tasks)) throw new Error('下载任务返回格式错误');
  const identifiers = host.storage.get('engineIds') || {};
  const entries = tasks.flatMap((task) => {
    const magnet = parseMagnet(task.magnet);
    if (!magnet) return [];
    identifiers[magnet.id] = task.id;
    const item = { ...catalog()[magnet.id], ...magnet, name: task.name || catalog()[magnet.id]?.name || magnet.name, size: task.size, state: task.state };
    remember([item]);
    return [{ resource: toTrack(item), state: { ...task, transport: 'torrent', files: task.files.map(file => ({ ...file, mediaType: mediaType(file.name) })) } }];
  });
  host.storage.set('engineIds', identifiers);
  return entries;
}

export async function resourceAction({ id, action }) {
  if (!['inspect', 'status', 'start', 'pause', 'resume', 'remove'].includes(action)) throw new Error('不支持的资源操作');
  const item = resource(id);
  if (item.transport === 'stream') {
    if (!['inspect', 'status'].includes(action)) throw new Error('这个资源可直接播放，无需创建 BT 下载任务');
    return { id: item.id, name: item.name, state: 'ready', transport: 'stream', files: [{ index: 0, name: item.name, mediaType: item.resourceType, url: item.url, size: 0, downloaded: 0 }] };
  }
  const identifiers = host.storage.get('engineIds') || {};
  const request = ['inspect', 'start'].includes(action) ? { action, magnet: item.magnet } : { action, id: identifiers[id] || id };
  const state = await torrent(request);
  if (action === 'remove') {
    if (state?.removed !== true) throw new Error('下载任务未删除');
    delete identifiers[id];
    host.storage.set('engineIds', identifiers);
    return { id, state: 'removed', transport: 'torrent', files: [] };
  }
  if (!state || typeof state.id !== 'string' || !Array.isArray(state.files)) throw new Error('下载组件返回格式错误');
  identifiers[id] = state.id;
  host.storage.set('engineIds', identifiers);
  return { ...state, transport: 'torrent', name: state.name || item.name, files: state.files.map(file => ({ ...file, mediaType: mediaType(file.name) })) };
}

export async function resourceLibrary(input = {}) {
  return await performResourceLibrary(input, { search, resourceAction, downloads: resourceDownloads });
}

async function resolvePlayableResource(id) {
  const file = parseResourceFileID(id);
  if (!file) throw new Error('请选择资源里的一个音频或视频文件');
  return await resolveResourceFile(file.parentID, file.index, { resourceAction });
}

export async function track({ id }) { return (await resolvePlayableResource(id)).track; }

export async function stream({ id }) {
  const value = await resolvePlayableResource(id);
  return { url: value.file.url || localFileURL(value.file.path), decoder: 'universal', type: mediaExtension(value.file.name), size: value.file.size || 0 };
}

export async function video({ id }) {
  const value = await resolvePlayableResource(id);
  if (value.file.mediaType !== 'video') throw new Error('这个文件不包含视频');
  return { url: value.file.url || localFileURL(value.file.path), decoder: 'universal', type: mediaExtension(value.file.name) };
}

export async function played({ id }) {
  const value = await resolvePlayableResource(id);
  recordResourcePlayback({ id, track: value.track });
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
