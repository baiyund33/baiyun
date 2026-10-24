const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const { buildSync } = require('../node_modules/esbuild');
const React = require('../node_modules/react');

function harness(supported = true) {
  const values = []; let cursor = 0;
  const built = buildSync({ entryPoints: [path.join(__dirname, '../src/pages/WsLoadTestPage.tsx')], bundle: true, platform: 'node', format: 'cjs', write: false,
    external: ['react', 'react/jsx-runtime'], loader: { '.css': 'empty' } });
  const loaded = { exports: {} };
  const hooks = { ...React, useEffect() {}, useRef: value => ({ current: value }), useState(initial) {
    const i = cursor++; if (!(i in values)) values[i] = initial;
    return [values[i], value => { values[i] = typeof value === 'function' ? value(values[i]) : value; }];
  } };
  const resolver = name => name === 'react' ? hooks : name === 'react/jsx-runtime' ? require('../node_modules/react/jsx-runtime') : require(name);
  new Function('require', 'module', 'exports', built.outputFiles[0].text)(resolver, loaded, loaded.exports);
  values[5] = true;
  values[6] = { running: false, runId: '', stage: 'idle', done: 0, total: 0, error: '', setupConcurrencySupported: supported };
  values[7] = true;
  const all = node => !node || typeof node !== 'object' ? [] : Array.isArray(node) ? node.flatMap(all) : [node, ...all(node.props?.children)];
  return { render() { cursor = 0; return all(loaded.exports.WsLoadTestPage()); } };
}

test('在线模式默认10路登录20路握手5ms全局间隔，表单正确提交并保留能力', async () => {
  const h = harness(); let nodes = h.render();
  nodes.find(n => n.type === 'select' && n.props.id === 'ws-test-kind').props.onChange({ target: { value: 'connections' } });
  nodes = h.render();
  assert.equal(nodes.find(n => n.type === 'input' && n.props.max === '100').props.value, 10);
  assert.equal(nodes.find(n => n.type === 'input' && n.props.max === '200').props.value, 20);
  assert.equal(nodes.find(n => n.type === 'input' && n.props.max === '1000').props.value, 5);
  nodes.find(n => n.type === 'input' && n.props.max === '100').props.onChange({ target: { value: '6' } });
  nodes.find(n => n.type === 'input' && n.props.max === '200').props.onChange({ target: { value: '12' } });
  nodes.find(n => n.type === 'select' && n.props.id === 'ws-mode').props.onChange({ target: { value: 'run' } });
  nodes.find(n => n.type === 'input' && n.props.id === 'ws-password').props.onChange({ target: { value: 'memory-only' } });
  const oldFetch = global.fetch; let payload;
  global.fetch = async (url, options) => {
    assert.equal(url, '/ws-loadtest-control/start'); payload = JSON.parse(options.body);
    return new Response(JSON.stringify({ runId: 'concurrent-test' }), { headers: { 'content-type': 'application/json' } });
  };
  try {
    nodes = h.render();
    assert.equal(nodes.find(n => n.type === 'button' && n.props.type === 'submit').props.disabled, false);
    nodes.find(n => n.type === 'form').props.onSubmit({ preventDefault() {} });
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(payload.loginConcurrency, 6); assert.equal(payload.connectConcurrency, 12);
    assert.equal(payload.rampMs, 5); assert.equal(payload.mode, 'run'); assert.equal(payload.connectionsOnly, true);
    nodes = h.render();
    assert.equal(nodes.find(n => n.type === 'input' && n.props.id === 'ws-password').props.value, '');
  } finally { global.fetch = oldFetch; }
});

test('旧引擎明确阻止在线并发模式，消息模式保持兼容并不提交新字段', async () => {
  const h = harness(false); let nodes = h.render();
  assert.equal(nodes.find(n => n.type === 'button' && n.props.type === 'submit').props.disabled, false);
  nodes.find(n => n.type === 'select' && n.props.id === 'ws-test-kind').props.onChange({ target: { value: 'connections' } });
  nodes = h.render();
  assert.equal(nodes.find(n => n.type === 'button' && n.props.type === 'submit').props.disabled, true);
  assert.ok(nodes.some(n => n.props?.role === 'alert' && String(n.props.children).includes('不支持并发')));
  nodes.find(n => n.type === 'select' && n.props.id === 'ws-test-kind').props.onChange({ target: { value: 'messages' } });
  nodes = h.render();
  assert.equal(nodes.some(n => n.type === 'input' && n.props.max === '200'), false);
  const oldFetch = global.fetch; let payload;
  global.fetch = async (_, options) => { payload = JSON.parse(options.body); return new Response(JSON.stringify({ runId: 'legacy' }), { headers: { 'content-type': 'application/json' } }); };
  try {
    nodes.find(n => n.type === 'form').props.onSubmit({ preventDefault() {} });
    await new Promise(resolve => setImmediate(resolve));
    assert.equal('loginConcurrency' in payload, false); assert.equal('connectConcurrency' in payload, false);
  } finally { global.fetch = oldFetch; }
});
