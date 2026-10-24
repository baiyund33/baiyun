// 每次仅报告实际可见的具体ID，不用“进入会话”代替阅读，也不按ID范围清零。
export function createReadReporter(
  send: (ids: string[], signal: AbortSignal) => Promise<{ updatedCount: number }>,
  onSuccess: (ids: string[]) => void,
  onError: (message: string) => void,
) {
  let visible: string[] = [];
  const confirmed = new Set<string>();
  let disposed = false;
  let failed = false;
  let active: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  function schedule() {
    if (disposed || failed || active || timer || !visible.some(id => !confirmed.has(id))) return;
    timer = setTimeout(() => { timer = undefined; void flush(); }, 250);
  }
  async function flush() {
    if (disposed || active || failed) return;
    const ids = visible.filter(id => !confirmed.has(id)).slice(0, 100);
    if (!ids.length) return;
    const controller = new AbortController();
    active = controller;
    const timeout = setTimeout(() => controller.abort(), 15000);
    try {
      const result = await send(ids, controller.signal);
      if (disposed) return;
      if (controller.signal.aborted) throw Error('请求超时');
      if (!result || !Number.isSafeInteger(result.updatedCount) || result.updatedCount < 0 || result.updatedCount > ids.length) {
        throw Error('已读响应格式异常');
      }
      ids.forEach(id => confirmed.add(id));
      onError('');
      onSuccess(ids); // updatedCount为0同样成功，支持重复报告。
    } catch {
      if (!disposed) { failed = true; onError('已读状态同步失败，消息未在本页标记成功，请重试'); }
    } finally {
      clearTimeout(timeout);
      if (active === controller) active = undefined;
      schedule();
    }
  }
  return {
    setVisible(ids: string[]) {
      visible = [...new Set(ids.filter(id => /^[a-f0-9]{24}$/i.test(id)).map(id => id.toLowerCase()))];
      schedule();
    },
    retry() { failed = false; onError(''); schedule(); },
    dispose() { disposed = true; clearTimeout(timer); active?.abort(); },
  };
}
