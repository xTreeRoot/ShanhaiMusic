/** 专辑与歌单共用桌面式信息头；只渲染来源真实字段与业务操作。 */
import { el, button, image } from "./api.mjs";
export const collectionHeader = ({ kind, data, can, openArtist, parent }) => {
  const record = kind === "album" ? data.album || {} : data;
  const header = el("header", "collection-header");
  const cover = el("div", "collection-cover");
  if (record.imageUrl) cover.append(image(record.imageUrl));
  const body = el("div", "collection-body"), meta = el("div", "collection-meta");
  body.append(el("h1", "collection-title", record.name || ""));
  if (kind === "album") {
    for (const artist of record.artists || []) {
      if (!artist.name) continue;
      meta.append(artist.id && can("artist")
        ? button(artist.name, () => openArtist(artist.id), "track-metadata")
        : el("span", "", artist.name));
    }
    if (record.released) meta.append(el("span", "", record.released));
  } else if (record.owner) meta.append(el("span", "", record.owner));
  const count = kind === "playlist" && data.trackCount > 0 ? data.trackCount : (data.tracks || []).length;
  meta.append(el("span", "", `${count}${data.more && !data.trackCount ? "+" : ""} 首`));
  const duration = (data.tracks || []).reduce((sum, track) => sum + Math.max(0, Number(track.duration) || 0), 0);
  if (duration && !data.more && (!data.trackCount || data.trackCount === (data.tracks || []).length)) meta.append(el("span", "", `${Math.ceil(duration / 60000)} 分钟`));
  body.append(meta);
  const actions = el("div", "actions collection-actions");
  body.append(actions); header.append(cover, body); parent.append(header);
  return actions;
};
