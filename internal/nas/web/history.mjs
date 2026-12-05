/** 保存页面、来源及前进栈；新导航丢弃旧前进分支，返回不重复入栈。 */
export const createHistory = (initial) => {
  let current = initial;
  const past = [], future = [];
  const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
  return {
    get current() { return current; },
    get canBack() { return past.length > 0; },
    get canForward() { return future.length > 0; },
    open(route) {
      if (!same(route, current)) { past.push(current); current = route; future.length = 0; }
      return current;
    },
    back() { if (past.length) { future.push(current); current = past.pop(); } return current; },
    forward() { if (future.length) { past.push(current); current = future.pop(); } return current; },
  };
};
