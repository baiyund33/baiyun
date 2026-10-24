const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const { buildSync } = require('../node_modules/esbuild');
const React = require('../node_modules/react');

// 在内存中渲染组件并触发表单事件，不访问浏览器或真实业务服务器。
function pageHarness(supportsMulti = true) {
  const values = []; let cursor = 0;
  const built = buildSync({ entryPoints: [path.join(__dirname, '../src/pages/GoHttpLoadTestPage.tsx')], bundle: true, write: false,
    platform: 'node', format: 'cjs', external: ['react', 'react/jsx-runtime'], loader: { '.css': 'empty' } });
  const hooks = { ...React, useEffect() {}, useRef: value => ({ current: value }), useState(initial) {
    const i = cursor++;
    if (!(i in values)) values[i] = initial;
    return [values[i], value => { values[i] = typeof value === 'function' ? value(values[i]) : value; }];
  } };
  const loaded = { exports: {} };
  const resolver = name => name === 'react' ? hooks : name === 'react/jsx-runtime' ? require('../node_modules/react/jsx-runtime') : require(name);
  new Function('require', 'module', 'exports', built.outputFiles[0].text)(resolver, loaded, loaded.exports);
  // 仅替代引擎状态轮询，其他状态均通过真实表单事件更新。
  values[13] = { running: false, results: [], accountModes: supportsMulti ? ['single', 'multi'] : undefined };
  values[14] = true;
  const render = () => { cursor = 0; return loaded.exports.GoHttpLoadTestPage(); };
  const all = node => !node || typeof node !== 'object' ? [] : Array.isArray(node) ? node.flatMap(all) : [node, ...all(node.props?.children)];
  return { render, all };
}

test('多账号界面通过真实表单事件提交独立账号池，总并发不乘账号数，并清空密码', async () => {
  const h = pageHarness(); let nodes = h.all(h.render());
  nodes.find(n => n.type === 'button' && n.props.children?.[0] === '多账号').props.onClick();
  nodes = h.all(h.render());
  assert.ok(nodes.find(n => n.type === 'input' && n.props.type === 'file'));
  assert.equal(nodes.some(n => n.type === 'option' && n.props.value === 'history'), false);
  nodes.find(n => n.type === 'textarea' && n.props.id === 'http-account-list').props.onChange({ target: { value: 'one\ntwo\nthree' } });
  nodes.find(n => n.type === 'input' && n.props.type === 'password').props.onChange({ target: { value: 'memory-password' } });
  const oldFetch = global.fetch;
  let payload;
  global.fetch = async (url, options) => {
    assert.equal(url, '/ws-loadtest-control/http/start');
    payload = JSON.parse(options.body);
    return new Response(JSON.stringify({ runId: 'multi-test' }), { headers: { 'content-type': 'application/json' } });
  };
  try {
    nodes = h.all(h.render());
    assert.equal(nodes.find(n => n.type === 'button' && n.props.className === 'loadtest-start').props.disabled, false);
    nodes.find(n => n.type === 'form').props.onSubmit({ preventDefault() {} });
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(payload.accountMode, 'multi');
    assert.deepEqual(payload.accounts, ['one', 'two', 'three']);
    assert.equal(payload.phone, ''); assert.equal(payload.accountCount, 3);
    assert.deepEqual(payload.levels, [1, 5, 10, 20, 50]);
    nodes = h.all(h.render());
    assert.equal(nodes.find(n => n.type === 'input' && n.props.type === 'password').props.value, '');
    assert.equal(nodes.find(n => n.type === 'textarea' && n.props.id === 'http-account-list').props.disabled, true);
  } finally { global.fetch = oldFetch; }
});

test('旧引擎不支持时多账号开始按钮禁用，单账号仍可用', () => {
  const h = pageHarness(false); let nodes = h.all(h.render());
  assert.equal(nodes.find(n => n.type === 'button' && n.props.className === 'loadtest-start').props.disabled, false);
  nodes.find(n => n.type === 'button' && n.props.children?.[0] === '多账号').props.onClick();
  nodes = h.all(h.render());
  assert.equal(nodes.find(n => n.type === 'textarea' && n.props.id === 'http-account-list').props.value.split('\n').length, 100);
  nodes.find(n => n.type === 'textarea' && n.props.id === 'http-account-list').props.onChange({ target: { value: 'one\ntwo' } });
  nodes = h.all(h.render());
  assert.equal(nodes.find(n => n.type === 'button' && n.props.className === 'loadtest-start').props.disabled, true);
  assert.ok(nodes.some(n => n.props?.role === 'alert' && String(n.props.children).includes('不支持多账号')));
  assert.ok(nodes.some(n => n.props?.className === 'http-engine-command' && n.props.children.includes('go run')));
});

test('多账号默认池可直接使用，修改后可恢复指定的100账号范围', () => {
  const h = pageHarness(); let nodes = h.all(h.render());
  nodes.find(n => n.type === 'button' && n.props.children?.[0] === '多账号').props.onClick();
  nodes = h.all(h.render());
  const accounts = nodes.find(n => n.type === 'textarea' && n.props.id === 'http-account-list');
  assert.equal(accounts.props.value.split('\n')[0], 'wsbench0001');
  assert.equal(accounts.props.value.split('\n').at(-1), 'wsbench0100');
  assert.equal(nodes.find(n => n.type === 'button' && n.props.className === 'loadtest-start').props.disabled, false);
  accounts.props.onChange({ target: { value: 'custom-one\ncustom-two' } });
  nodes = h.all(h.render());
  nodes.find(n => n.type === 'button' && n.props.children === '恢复默认100账号').props.onClick();
  nodes = h.all(h.render());
  assert.equal(nodes.find(n => n.type === 'textarea' && n.props.id === 'http-account-list').props.value.split('\n').length, 100);
});
