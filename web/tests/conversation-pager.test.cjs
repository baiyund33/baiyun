const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const { buildSync } = require('../node_modules/esbuild');

function load(relative) {
  const built = buildSync({ entryPoints: [path.join(__dirname, relative)],
    bundle: true, write: false, platform: 'node', format: 'cjs', target: 'node18', external: ['react', 'react/jsx-runtime'] });
  const result = { exports: {} };
  new Function('module', 'exports', 'require', built.outputFiles[0].text)(result, result.exports, require);
  return result.exports;
}
const { createConversationPager, validateConversationPage } = load('../src/lib/conversationPager.ts');
const { mergeRecentConversation } = load('../src/lib/recentConversations.ts');
const oid = n => n.toString(16).padStart(24, '0');
const row = (peer, n) => ({ conversationId: `1_${peer}`, peerUserId: peer, name: `用户${peer}`,
  lastMessage: { id: oid(n), fromUserId: 1, toUserId: peer, content: '你好', sentAt: Math.floor(Date.now() / 1000) - 10 } });
const page = (list, more = false) => ({ list, hasMore: more, nextCursor: more ? list.at(-1).lastMessage.id : '' });
function harness(fetcher) {
  const pages = [], states = [];
  const pager = createConversationPager(1, fetcher, (list, replace) => pages.push({ list, replace }), state => states.push(state));
  return { pager, pages, states, state: () => states.at(-1) };
}
const deferred = () => { let resolve; const promise = new Promise(r => { resolve = r; }); return { promise, resolve }; };

test('首页、下一页使用末条消息ID；到底后不再请求，不查好友历史', async () => {
  const calls = [];
  const h = harness(async (cursor, limit, signal) => {
    calls.push(cursor); assert.equal(limit, 20); assert.ok(signal instanceof AbortSignal);
    return cursor ? page([row(19, 8)]) : page([row(18, 10), row(20, 9)], true);
  });
  await h.pager.loadMore();
  assert.equal(h.state().hasMore, true);
  await h.pager.loadMore(); await h.pager.loadMore();
  assert.deepEqual(calls, ['', oid(9)]);
  assert.deepEqual(h.pages.map(p => p.replace), [true, false]);
  assert.deepEqual(h.state(), { loading: false, initialized: true, hasMore: false, error: '' });
});

test('失败不推进游标、不清空已有页，重试请求相同一页', async () => {
  let n = 0; const cursors = [];
  const h = harness(async cursor => {
    cursors.push(cursor); n++;
    if (n === 2) throw { message: '服务暂不可用' };
    return n === 1 ? page([row(18, 10)], true) : page([row(19, 8)]);
  });
  await h.pager.loadMore(); await h.pager.loadMore();
  assert.equal(h.pages.length, 1); assert.match(h.state().error, /服务暂不可用/);
  await h.pager.loadMore();
  assert.deepEqual(cursors, ['', oid(10), oid(10)]);
  assert.equal(h.state().error, '');
});

test('首页失败可重试，空页正常完成，刷新重新从首页读取', async () => {
  let n = 0;
  const h = harness(async cursor => { assert.equal(cursor, ''); if (++n === 1) throw Error('断网'); return page([]); });
  await h.pager.loadMore(); assert.equal(h.state().initialized, false);
  await h.pager.loadMore(); assert.equal(h.state().hasMore, false);
  await h.pager.reload(); assert.equal(n, 3);
  assert.deepEqual(h.pages, [{ list: [], replace: true }, { list: [], replace: true }]);
});

test('触底与按钮同时触发时只发送一个请求', async () => {
  const d = deferred(); let calls = 0;
  const h = harness(() => { calls++; return d.promise; });
  const first = h.pager.loadMore();
  await h.pager.loadMore(); assert.equal(calls, 1);
  d.resolve(page([])); await first; assert.equal(h.state().loading, false);
});

test('刷新取消旧请求；旧响应和finally不能覆盖新页或解锁正在加载的新请求', async () => {
  const old = deferred(), fresh = deferred(); let calls = 0; let oldSignal;
  const h = harness((_cursor, _limit, signal) => { calls++; if (calls === 1) { oldSignal = signal; return old.promise; } return fresh.promise; });
  const first = h.pager.loadMore(); const second = h.pager.reload();
  assert.equal(oldSignal.aborted, true);
  old.resolve(page([row(18, 10)])); await first;
  assert.equal(h.pages.length, 0); assert.equal(h.state().loading, true);
  await h.pager.loadMore(); assert.equal(calls, 2);
  fresh.resolve(page([row(19, 11)])); await second;
  assert.equal(h.pages[0].list[0].peerUserId, 19);
});

test('退出/切换账号后，即使网络忽略取消，也不能发布旧账号结果', async () => {
  const d = deferred(); let signal;
  const h = harness((_cursor, _limit, s) => { signal = s; return d.promise; });
  const work = h.pager.loadMore(); const count = h.states.length;
  h.pager.dispose(); d.resolve(page([row(18, 10)])); await work;
  assert.equal(signal.aborted, true); assert.equal(h.pages.length, 0); assert.equal(h.states.length, count);
  await h.pager.reload(); assert.equal(h.states.length, count);
});

test('拒绝跨账号消息、错误会话ID、重复用户、倒序异常和不推进的游标', () => {
  const valid = row(18, 10);
  validateConversationPage(page([valid], true), 1, '');
  for (const invalid of [
    { ...valid, peerUserId: 1 }, { ...valid, peerUserId: 1.5 },
    { ...valid, conversationId: '18_1' },
    { ...valid, lastMessage: { ...valid.lastMessage, fromUserId: 9 } },
    { ...valid, name: null },
  ]) assert.throws(() => validateConversationPage(page([invalid]), 1, ''));
  for (const invalid of [null, { ...page([]), list: null }, page([valid, valid]),
    page([row(19, 9), valid]), { ...page([valid], true), nextCursor: oid(11) },
    { ...page([valid]), nextCursor: oid(10) }, { list: [], hasMore: true, nextCursor: oid(10) }]) {
    assert.throws(() => validateConversationPage(invalid, 1, ''));
  }
  assert.throws(() => validateConversationPage(page([valid]), 1, oid(10)));
});

test('格式异常不发布页面，不推进游标；下一次仍可重试', async () => {
  let calls = 0; const cursors = [];
  const h = harness(async cursor => { cursors.push(cursor); return ++calls === 1
    ? { ...page([row(18, 10)], true), nextCursor: 'bad' } : page([row(18, 10)]); });
  await h.pager.loadMore(); assert.equal(h.pages.length, 0); assert.match(h.state().error, /游标异常/);
  await h.pager.loadMore(); assert.deepEqual(cursors, ['', '']); assert.equal(h.pages.length, 1);
});

test('HTTP旧页不覆盖WS新消息，消息ID顺序优先于秒级时间', () => {
  const newer = row(18, 11).lastMessage;
  const previous = { 18: { id: 18, name: '好友', openedAt: 0, latest: newer } };
  const olderWithLaterClock = { ...row(18, 10).lastMessage, sentAt: newer.sentAt + 1 };
  const merged = mergeRecentConversation(previous, { id: 18, name: '好友', openedAt: 0, latest: olderWithLaterClock });
  assert.equal(merged, previous);
});

test('会话请求复用登录鉴权，正确传递游标、数量和取消信号', async () => {
  // 模拟浏览器环境和网络，不读取本机存储或真实令牌。
  const oldWindow = global.window, oldStorage = global.localStorage, oldFetch = global.fetch;
  const session = { id: 1, name: '测试', accessToken: 'test-only-token', accessExpire: Math.floor(Date.now() / 1000) + 60 };
  const memory = { getItem: () => JSON.stringify(session), removeItem() {} };
  global.window = { localStorage: memory }; global.localStorage = memory;
  const signal = new AbortController().signal;
  let seen;
  global.fetch = async (url, options) => { seen = { url, options }; return { ok: true, text: async () => JSON.stringify(page([])) }; };
  try {
    const { listConversationsApi } = load('../src/api/im.ts');
    assert.deepEqual(await listConversationsApi(oid(10), 20, signal), page([]));
    assert.equal(seen.url, `/api/im/conversations?limit=20&beforeId=${oid(10)}`);
    assert.equal(seen.options.signal, signal);
    assert.equal(seen.options.headers.get('Authorization'), 'Bearer test-only-token');
  } finally { global.window = oldWindow; global.localStorage = oldStorage; global.fetch = oldFetch; }
});

test('会话组件保留列表并显示分页重试；空态、加载态及搜索范围明确', () => {
  const React = require('../node_modules/react');
  const { renderToStaticMarkup } = require('../node_modules/react-dom/server');
  const { ConversationList } = load('../src/components/ConversationList.tsx');
  const base = { conversations: [], searching: false, onSelect() {}, onShowContacts() {}, onLoadMore() {}, onRetry() {} };
  const render = extra => renderToStaticMarkup(React.createElement(ConversationList, { ...base, ...extra }));
  assert.match(render({ loading: true }), /正在同步最近会话/);
  assert.doesNotMatch(render({ loading: true }), /暂无会话/);
  assert.match(render({ initialized: true }), /暂无会话/);
  const items = [{ id: 18, name: '测试好友', preview: '你好', unread: 0 }];
  const failed = render({ initialized: true, conversations: items, error: '会话加载失败' });
  assert.match(failed, /测试好友/); assert.match(failed, /重试/); assert.doesNotMatch(failed, /暂无会话/);
  assert.match(render({ initialized: true, conversations: items, hasMore: true }), /加载更多会话/);
  assert.match(render({ initialized: true, conversations: items }), /已到会话列表底部/);
  assert.match(render({ initialized: true, searching: true }), /仅搜索已加载的会话/);
});
