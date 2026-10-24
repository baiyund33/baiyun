export interface LoadOptions {
  path: string; concurrency: number; durationSeconds: number; maxRequests: number; timeoutMs: number;
}
export interface LoadPoint { second: number; completed: number; succeeded: number }
export interface LoadSnapshot {
  state: 'running' | 'completed' | 'stopped' | 'unauthorized';
  attempted: number; completed: number; succeeded: number; failed: number; cancelled: number; inFlight: number;
  elapsedSeconds: number; qps: number; successQps: number; successRate: number;
  averageMs: number; p50Ms: number; p95Ms: number; p99Ms: number; maxMs: number;
  points: LoadPoint[]; errors: { reason: string; count: number }[];
}

// 压测工具只允许当前站点的明确只读接口，不能输入任意地址或写入接口。
export function validateLoadOptions(options: LoadOptions) {
  const allowed = /^\/api\/social\/friends\?page=1&pageSize=20$|^\/api\/social\/groups\?limit=20$|^\/api\/im\/conversations\?limit=20$|^\/api\/im\/messages\/[1-9]\d*\?limit=20$/;
  if (!allowed.test(options.path)) throw Error('只能选择列表中的只读接口');
  if (!Number.isSafeInteger(options.concurrency) || options.concurrency < 1) throw Error('并发数应为正的安全整数');
  const ranges: [number, number, number, string][] = [
    [options.durationSeconds, 1, 120, '持续时间'],
    [options.maxRequests, 1, 20000, '请求上限'], [options.timeoutMs, 100, 10000, '超时时间'],
  ];
  for (const [value, minimum, maximum, label] of ranges) {
    if (!Number.isInteger(value) || value < minimum || value > maximum) throw Error(`${label}应为${minimum}至${maximum}的整数`);
  }
}

// 每个worker完成一个请求才发送下一个：这是固定并发的闭环负载，不是固定目标RPS。
export async function runHttpLoadTest(
  options: LoadOptions, token: string, signal: AbortSignal, publish: (value: LoadSnapshot) => void,
  fetcher: typeof fetch = fetch,
): Promise<LoadSnapshot> {
  validateLoadOptions(options);
  if (!token) throw Error('请先登录');
  const started = performance.now();
  const controller = new AbortController();
  let unauthorized = false, endedByUser = signal.aborted;
  let attempted = 0, completed = 0, succeeded = 0, cancelled = 0, inFlight = 0;
  let sumMs = 0, maxMs = 0;
  const durations: number[] = []; // 最多maxRequests条，避免持续测试无限占用内存。
  const points = new Map<number, LoadPoint>();
  const errors = new Map<string, number>();
  const elapsed = () => Math.max(0, (performance.now() - started) / 1000);
  const stop = () => { endedByUser = true; controller.abort(); };
  signal.addEventListener('abort', stop, { once: true });
  if (signal.aborted) controller.abort();
  const timer = setTimeout(() => controller.abort(), options.durationSeconds * 1000);
  function snapshot(state: LoadSnapshot['state']): LoadSnapshot {
    const seconds = elapsed();
    const sorted = [...durations].sort((a, b) => a - b);
    const percentile = (p: number) => sorted.length ? sorted[Math.ceil(sorted.length * p) - 1] : 0;
    return { state, attempted, completed, succeeded, failed: completed - succeeded, cancelled, inFlight,
      elapsedSeconds: seconds, qps: seconds ? completed / seconds : 0, successQps: seconds ? succeeded / seconds : 0,
      successRate: completed ? succeeded / completed * 100 : 0,
      averageMs: completed ? sumMs / completed : 0, p50Ms: percentile(.5), p95Ms: percentile(.95), p99Ms: percentile(.99), maxMs,
      points: [...points.values()].map(point => ({ ...point })),
      errors: [...errors].map(([reason, count]) => ({ reason, count })),
    };
  }
  const updates = setInterval(() => publish(snapshot('running')), 500);
  publish(snapshot('running'));
  async function worker() {
    while (!controller.signal.aborted && attempted < options.maxRequests && elapsed() < options.durationSeconds) {
      attempted++; inFlight++;
      const requestStarted = performance.now();
      const requestController = new AbortController();
      let timedOut = false, ok = false, cancelledRequest = false, reason = '';
      const abort = () => requestController.abort();
      controller.signal.addEventListener('abort', abort, { once: true });
      const timeout = setTimeout(() => { timedOut = true; requestController.abort(); }, options.timeoutMs);
      try {
        const response = await fetcher(options.path, { method: 'GET', cache: 'no-store', redirect: 'error',
          headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' }, signal: requestController.signal });
        if (response.status === 401) { reason = 'HTTP 401'; unauthorized = true; controller.abort(); }
        // 读取完整响应后才结束计时，也防止SPA返回HTML被误计为成功。
        if (response.status === 401) { /* 身份失效立即结束，不继续排队发送。 */ }
        else if (!response.ok) { await response.arrayBuffer(); reason = `HTTP ${response.status}`; }
        else if (!response.headers.get('content-type')?.includes('application/json')) {
          await response.arrayBuffer(); reason = '响应不是JSON';
        } else { await response.json(); ok = true; }
      } catch {
        if (timedOut) reason = '请求超时';
        else if (controller.signal.aborted) cancelledRequest = true;
        else reason = '网络或响应解析错误';
      } finally {
        clearTimeout(timeout); controller.signal.removeEventListener('abort', abort); inFlight--;
      }
      // 401本身计为失败；停止/到时取消的其他在途请求单列，不伪装成服务器失败。
      if (cancelledRequest && !reason) { cancelled++; continue; }
      const latency = performance.now() - requestStarted;
      completed++; if (ok) succeeded++;
      sumMs += latency; maxMs = Math.max(maxMs, latency); durations.push(latency);
      if (!ok) { const key = reason || '请求失败'; errors.set(key, (errors.get(key) || 0) + 1); }
      const second = Math.floor(elapsed());
      const point = points.get(second) || { second, completed: 0, succeeded: 0 };
      point.completed++; if (ok) point.succeeded++; points.set(second, point);
    }
  }
  try {
    // 总请求少于并发数时，无需创建永远领不到请求的任务。
    await Promise.all(Array.from({ length: Math.min(options.concurrency, options.maxRequests) }, () => worker()));
    const result = snapshot(unauthorized ? 'unauthorized' : endedByUser ? 'stopped' : 'completed');
    publish(result); return result;
  } finally {
    clearInterval(updates); clearTimeout(timer); signal.removeEventListener('abort', stop); controller.abort();
  }
}
