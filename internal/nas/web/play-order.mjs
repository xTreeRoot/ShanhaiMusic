/** 与桌面PlayOrder一致的固定队列顺序；条目使用索引区分，重复曲目不合并。 */
export const validPlayOrder = (order, size) => Array.isArray(order) && order.length === size &&
  new Set(order).size === size && order.every(index => Number.isInteger(index) && index >= 0 && index < size);

export const createPlayOrder = (size, current, shuffled, saved) => {
  let order = [];
  const reset = (length, first, random) => {
    order = Array.from({length}, (_, index) => index);
    if (!random) return;
    for (let at = order.length - 1; at > 0; at--) {
      const other = Math.floor(Math.random() * (at + 1));
      [order[at], order[other]] = [order[other], order[at]];
    }
    const at = order.indexOf(first);
    if (at >= 0) [order[0], order[at]] = [order[at], order[0]];
  };
  if (shuffled && validPlayOrder(saved, size)) order = [...saved];
  else reset(size, current, shuffled);
  return {
    entries: () => [...order],
    position: index => order.indexOf(index),
    at: position => order[position] ?? -1,
    reset,
    // 桌面追加页也排在现有播放顺序后，不重洗已播放历史。
    append: length => { while (order.length < length) order.push(order.length); },
    remove: index => { order = order.filter(value => value !== index).map(value => value > index ? value - 1 : value); },
    swap: (a, b) => { [order[a], order[b]] = [order[b], order[a]]; },
  };
};
