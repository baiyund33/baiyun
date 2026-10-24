const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const { buildSync } = require('../node_modules/esbuild');
const output = buildSync({ entryPoints: [path.join(__dirname, '../src/api/wsLoadtest.ts')], bundle: true, platform: 'node', format: 'cjs', write: false });
const moduleResult = { exports: {} };
new Function('module', 'exports', output.outputFiles[0].text)(moduleResult, moduleResult.exports);
const { wsControl } = moduleResult.exports;

test('HTTP直连控制走本机引擎，旧引擎明确提示更新', async () => {
  const original = global.fetch;
  try {
    const calls = [];
    global.fetch = async (url, options) => {
      calls.push({ url, options });
      return new Response(JSON.stringify({ runId: 'http-batch' }), { headers: { 'content-type': 'application/json' } });
    };
    await wsControl('http/start', 'nonce', { server: 'https://example.test', levels: [1, 5], password: 'memory-only' });
    await wsControl('http/status', 'nonce');
    assert.equal(calls[0].url, '/ws-loadtest-control/http/start');
    assert.equal(calls[0].options.method, 'POST');
    assert.equal(calls[1].url, '/ws-loadtest-control/http/status');
    assert.equal(calls[1].options.method, 'GET');
    global.fetch = async () => new Response(JSON.stringify({ message: '接口不存在' }), { status: 404, headers: { 'content-type': 'application/json' } });
    await assert.rejects(wsControl('http/status', 'nonce'), /更新并重启/);
  } finally { global.fetch = original; }
});

test('WS前端只调用本机控制代理，状态读取带控制密钥，启动按POST提交参数', async () => {
  const original = global.fetch;
  try {
    const calls = [];
    global.fetch = async (url, options) => {
      calls.push({ url, options });
      return new Response(JSON.stringify({ runId: 'batch' }), { headers: { 'content-type': 'application/json' } });
    };
    const result = await wsControl('start', 'local-nonce', { users: 100, password: 'memory-only' });
    assert.equal(result.runId, 'batch');
    assert.equal(calls[0].url, '/ws-loadtest-control/start');
    assert.equal(calls[0].options.method, 'POST');
    assert.equal(calls[0].options.headers['X-Loadtest-Key'], 'local-nonce');
    assert.equal(calls[0].options.cache, 'no-store');
    assert.equal(calls[0].options.redirect, 'error');
    assert.equal(JSON.parse(calls[0].options.body).users, 100);
    await wsControl('status', 'local-nonce');
    assert.equal(calls[1].options.method, 'GET'); assert.equal(calls[1].options.body, undefined);
  } finally { global.fetch = original; }
});

test('控制引擎离线、HTML回退及409冲突均明确报错，不显示模拟结果', async () => {
  const original = global.fetch;
  try {
    global.fetch = async () => { throw new TypeError('fetch failed'); };
    await assert.rejects(wsControl('session'), /19090/);
    global.fetch = async () => new Response('<html>SPA</html>', { headers: { 'content-type': 'text/html' } });
    await assert.rejects(wsControl('session'), /本地启动/);
    global.fetch = async () => new Response(JSON.stringify({ message: '已有任务运行，请先停止' }), { status: 409, headers: { 'content-type': 'application/json' } });
    await assert.rejects(wsControl('start', 'nonce', {}), /已有任务/);
  } finally { global.fetch = original; }
});
