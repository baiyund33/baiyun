const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const { buildSync } = require('../node_modules/esbuild');
const built = buildSync({ entryPoints: [path.join(__dirname, '../src/lib/httpLoadTest.ts')],
  bundle: true, write: false, platform: 'node', format: 'cjs' });
const result = { exports: {} };
new Function('module', 'exports', built.outputFiles[0].text)(result, result.exports);
const { runHttpLoadTest, validateLoadOptions } = result.exports;
const defaults = { path: '/api/social/friends?page=1&pageSize=20', concurrency: 3,
  durationSeconds: 2, maxRequests: 12, timeoutMs: 1000 };
const json = (status = 200) => new Response('{}', { status, headers: { 'content-type': 'application/json' } });
const abortError = () => new DOMException('Aborted', 'AbortError');

test('仅允许明确只读同源路径，拒绝写入地址、外部地址和无限负载参数', () => {
  for (const path of ['/api/user/register', 'https://example.com/api/social/groups?limit=20',
    '//example.com', '/api/im/messages/../1?limit=20', '/api/social/groups?limit=20&extra=1']) {
    assert.throws(() => validateLoadOptions({ ...defaults, path }));
  }
  for (const changed of [{ concurrency: 0 }, { concurrency: Number.MAX_SAFE_INTEGER + 1 }, { concurrency: 1.5 }, { durationSeconds: 121 },
    { maxRequests: 20001 }, { maxRequests: NaN }, { timeoutMs: 0 }]) {
    assert.throws(() => validateLoadOptions({ ...defaults, ...changed }));
  }
  validateLoadOptions({ ...defaults, concurrency: 10000 });
});

test('允许超过30并发，总任务仍受请求预算约束', async () => {
  let current = 0, peak = 0;
  const fetcher = async () => {
    current++; peak = Math.max(peak, current);
    await new Promise(resolve => setTimeout(resolve, 5)); current--;
    return json();
  };
  const result = await runHttpLoadTest({ ...defaults, concurrency: 10000, maxRequests: 40 }, 'token', new AbortController().signal, () => {}, fetcher);
  assert.equal(peak, 40); assert.equal(result.attempted, 40); assert.equal(result.succeeded, 40);
});

test('并发不超上限、总请求不超预算、只统计真实完成并带身份与禁用缓存', async () => {
  let current = 0, peak = 0, requests = 0;
  const snapshots = [];
  const fetcher = async (url, init) => {
    assert.equal(url, defaults.path); assert.equal(init.method, 'GET');
    assert.equal(init.cache, 'no-store'); assert.equal(init.redirect, 'error');
    assert.equal(init.headers.Authorization, 'Bearer test-token');
    requests++; current++; peak = Math.max(peak, current);
    await new Promise(resolve => setTimeout(resolve, 5)); current--;
    return json();
  };
  const result = await runHttpLoadTest(defaults, 'test-token', new AbortController().signal, s => snapshots.push(s), fetcher);
  assert.equal(requests, 12); assert.equal(peak, 3); assert.equal(result.attempted, 12);
  assert.equal(result.succeeded, 12); assert.equal(result.failed, 0); assert.equal(result.inFlight, 0);
  assert.equal(result.state, 'completed'); assert.equal(result.successRate, 100);
  assert.equal(result.points.reduce((sum, item) => sum + item.completed, 0), 12);
  assert.equal(result.qps, result.completed / result.elapsedSeconds);
  assert.ok(result.p50Ms <= result.p95Ms && result.p95Ms <= result.p99Ms);
  assert.equal(snapshots[0].completed, 0); assert.equal(snapshots.at(-1).completed, 12);
});

test('HTTP失败、HTML首页和无效JSON均不能被标为成功，计时覆盖响应体读取', async () => {
  let index = 0;
  const fetcher = async () => {
    switch (index++) {
      case 0: return json(503);
      case 1: return new Response('<html>SPA</html>', { headers: { 'content-type': 'text/html' } });
      case 2: return new Response('invalid', { headers: { 'content-type': 'application/json' } });
      default: return { ok: true, status: 200, headers: new Headers({ 'content-type': 'application/json' }),
        json: async () => { await new Promise(resolve => setTimeout(resolve, 25)); return {}; } };
    }
  };
  const result = await runHttpLoadTest({ ...defaults, concurrency: 1, maxRequests: 4 }, 'token', new AbortController().signal, () => {}, fetcher);
  assert.equal(result.completed, 4); assert.equal(result.succeeded, 1); assert.equal(result.failed, 3);
  assert.equal(result.successRate, 25); assert.ok(result.maxMs >= 20);
  assert.equal(result.errors.reduce((sum, item) => sum + item.count, 0), 3);
});

test('手动停止取消在途请求，不计为服务器失败，结束后不继续发送或发布', async () => {
  const abort = new AbortController(); let requests = 0, updates = 0;
  const fetcher = (_, { signal }) => { requests++; return new Promise((_, reject) => {
    signal.addEventListener('abort', () => reject(abortError()), { once: true });
  }); };
  const promise = runHttpLoadTest(defaults, 'token', abort.signal, () => updates++, fetcher);
  abort.abort(); const result = await promise;
  assert.equal(result.state, 'stopped'); assert.equal(requests, 3);
  assert.equal(result.cancelled, 3); assert.equal(result.failed, 0); assert.equal(result.inFlight, 0);
  const finalUpdates = updates;
  await new Promise(resolve => setTimeout(resolve, 550));
  assert.equal(updates, finalUpdates); assert.equal(requests, 3);
});

test('超时计为失败而非取消；达到时间停止并清理在途请求', async () => {
  const fetcher = (_, { signal }) => new Promise((_, reject) => signal.addEventListener('abort', () => reject(abortError()), { once: true }));
  const result = await runHttpLoadTest({ ...defaults, concurrency: 1, maxRequests: 1, timeoutMs: 100 }, 'token', new AbortController().signal, () => {}, fetcher);
  assert.equal(result.failed, 1); assert.equal(result.cancelled, 0);
  assert.deepEqual(result.errors, [{ reason: '请求超时', count: 1 }]);
  const expiry = await runHttpLoadTest({ ...defaults, durationSeconds: 1, timeoutMs: 5000 }, 'token', new AbortController().signal, () => {}, fetcher);
  assert.equal(expiry.state, 'completed'); assert.equal(expiry.cancelled, 3); assert.equal(expiry.failed, 0);
});

test('401立即停止后续请求，401为失败而其他取消请求单列', async () => {
  let requests = 0;
  const fetcher = (_, { signal }) => {
    if (++requests === 1) return Promise.resolve(json(401));
    return new Promise((_, reject) => signal.addEventListener('abort', () => reject(abortError()), { once: true }));
  };
  const result = await runHttpLoadTest(defaults, 'expired-token', new AbortController().signal, () => {}, fetcher);
  assert.equal(result.state, 'unauthorized'); assert.equal(requests, 3);
  assert.equal(result.failed, 1); assert.equal(result.cancelled, 2); assert.equal(result.inFlight, 0);
  assert.deepEqual(result.errors, [{ reason: 'HTTP 401', count: 1 }]);
});
