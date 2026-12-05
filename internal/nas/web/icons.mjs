/** 通用播放器图标，使用静态 SVG，不包含信息源或平台分支。 */
const paths = {
  search: '<circle cx="10" cy="10" r="7"/><path d="m15 15 6 6"/>',
  library: '<path d="M4 4h6v16H4zM14 4h6v16h-6zM7 7h.01M17 7h.01"/>',
  home: '<circle cx="12" cy="12" r="9"/><path d="m16 8-2.5 5.5L8 16l2.5-5.5Z"/>',
  liked: '<path d="M20.8 5.6a5.4 5.4 0 0 0-8 0l-.8.8-.8-.8a5.4 5.4 0 0 0-8 7.2L12 21l8.8-8.2a5.4 5.4 0 0 0 0-7.2Z"/>',
  playlists: '<path d="M4 6h12M4 11h12M4 16h7M18 13v8m-4-4h8"/>',
  recent: '<circle cx="12" cy="12" r="9"/><path d="M12 6v6l4 2"/>',
  savedAlbums: '<rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="12" cy="12" r="5"/><circle cx="12" cy="12" r="1"/>',
  shows: '<path d="M8 17a7 7 0 1 1 8 0M5 20a11 11 0 1 1 14 0"/><circle cx="12" cy="10" r="2"/><path d="m10 15 1 7h2l1-7Z"/>',
  stations: '<rect x="3" y="7" width="18" height="14" rx="3"/><path d="m5 7 13-5M6 11h12M16 16h2"/><circle cx="8" cy="16" r="2"/>',
  resourceLibrary: '<path d="M3 7h7l2-3h9v16H3Z"/>',
};
export const icon = (name) => {
  const node = document.createElement('span');
  node.className = 'nav-icon'; node.setAttribute('aria-hidden', 'true');
  node.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">' + (paths[name] || paths.playlists) + '</svg>';
  return node;
};
