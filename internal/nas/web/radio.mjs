/** 复用Source.StationNext的电台流；恢复只带站点和来源代际，不带账号凭据。 */
const key = track => JSON.stringify([track.source, track.id, track.device || '']);
const bytes = value => new TextEncoder().encode(value).length;
export const validRadio = radio => radio && radio.method === 'stationNext' && typeof radio.source === 'string' && radio.source.length > 0 && radio.source.length <= 128 &&
  typeof radio.context === 'string' && /^[a-f0-9]{64}$/.test(radio.context) && typeof radio.id === 'string' && radio.id.length > 0 && bytes(radio.id) <= 4096 &&
  (radio.label === undefined || typeof radio.label === 'string' && bytes(radio.label) <= 240) &&
  (radio.offset === undefined || radio.offset === 0) && (radio.query === undefined || radio.query === '') && (radio.kind === undefined || radio.kind === '') && (radio.page === undefined || radio.page === '') && (radio.visited === undefined || Array.isArray(radio.visited) && radio.visited.length === 0);
export const createRadioFeed = (input, tracks, load) => {
  if (!validRadio(input)) return null;
  const radio = {source: input.source, context: input.context, method: 'stationNext', id: input.id, ...(input.label ? {label: input.label} : {})};
  const known = new Set(tracks.map(key)); let pending;
  const read = () => {
    if (pending) return pending;
    pending = (async () => {
      for (let attempt = 0; attempt < 3; attempt++) {
        const batch = await load(radio.source, 'stationNext', {id: radio.id, context: radio.context});
        if (!Array.isArray(batch)) throw Error('电台没有返回曲目列表');
        const fresh = batch.filter(track => track && typeof track.id === 'string' && track.id && !track.unavailable)
          .map(track => ({...track, source: track.source || radio.source})).filter(track => { const id = key(track); if (known.has(id)) return false; known.add(id); return true; });
        if (fresh.length) return {tracks: fresh, more: true};
      }
      return {tracks: [], more: true};
    })().finally(() => { pending = null; });
    return pending;
  };
  read.snapshot = () => ({...radio}); read.radio = true;
  return read;
};
