/** 可取消的来源搜索建议；过期请求和清空后的响应不能重新弹出结果。 */
export const createSuggestions = ({ request, publish, fail = () => {}, schedule = (fn) => setTimeout(fn, 180), cancel = (id) => clearTimeout(id) }) => {
  let generation = 0, timer;
  const dismiss = () => { generation++; cancel(timer); publish([]); };
  return {
    dismiss,
    change(source, query) {
      dismiss();
      if (!query.trim()) return;
      const epoch = generation;
      timer = schedule(async () => {
        try {
          const result = await request(source, query.trim());
          if (epoch === generation) publish([...new Set((result || []).filter((item) => typeof item === 'string' && item.trim()))].slice(0, 8));
        } catch (error) { if (epoch === generation) fail(error); }
      });
    },
  };
};
