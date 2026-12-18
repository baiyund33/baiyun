const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const { buildSync } = require('../node_modules/esbuild');
const built = buildSync({ entryPoints: [path.join(__dirname, '../src/lib/readReporter.ts')],
  bundle: true, write: false, platform: 'node', format: 'cjs' });
const loaded = { exports: {} };
new Function('module', 'exports', built.outputFiles[0].text)(loaded, loaded.exports);
const { createReadReporter } = loaded.exports;
const oid = n => n.toString(16).padStart(24, '0');
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
async function until(check) {
  const deadline = Date.now() + 4000;
  while (!check()) { if (Date.now() > deadline) throw Error('timed out'); await wait(10); }
}

test('去重并分成最多100条的批次，重复0条也确认成功', async () => {
  const calls = [], success = [];
  const reporter = createReadReporter(async ids => { calls.push(ids); return { updatedCount: 0 }; },
    ids => success.push(...ids), () => {});
  try {
    const ids = Array.from({ length: 205 }, (_, n) => oid(n + 1));
    reporter.setVisible([...ids, ids[0], 'invalid']);
    await until(() => success.length === 205);
    assert.deepEqual(calls.map(ids => ids.length), [100, 100, 5]);
    reporter.setVisible(ids); await wait(300);
    assert.equal(calls.length, 3);
  } finally { reporter.dispose(); }
});

test('后台或滚出视口在发送前清空可见集合，不提交整页消息', async () => {
  let calls = 0;
  const reporter = createReadReporter(async () => { calls++; return { updatedCount: 1 }; }, () => {}, () => {});
  try {
    reporter.setVisible([oid(1)]); reporter.setVisible([]);
    await wait(320); assert.equal(calls, 0);
    reporter.setVisible([oid(2)]); await until(() => calls === 1);
  } finally { reporter.dispose(); }
});

test('失败不确认、不自动循环；手动重试成功后才通知计数刷新', async () => {
  let calls = 0; const success = [], errors = [];
  const reporter = createReadReporter(async () => {
    calls++; if (calls === 1) throw Error('offline'); return { updatedCount: 1 };
  }, ids => success.push(...ids), message => errors.push(message));
  try {
    reporter.setVisible([oid(1)]); await until(() => errors.some(Boolean));
    assert.equal(success.length, 0);
    reporter.setVisible([oid(1)]); await wait(320); assert.equal(calls, 1);
    reporter.retry(); await until(() => success.length === 1);
    assert.equal(calls, 2); assert.equal(errors.at(-1), '');
  } finally { reporter.dispose(); }
});

test('退出或切换会话取消请求，迟到响应不回写旧账号状态', async () => {
  let resolve, signal; let success = 0;
  const reporter = createReadReporter((ids, current) => {
    signal = current; return new Promise(done => { resolve = done; });
  }, () => success++, () => {});
  reporter.setVisible([oid(1)]); await until(() => !!resolve);
  reporter.dispose(); assert.equal(signal.aborted, true);
  resolve({ updatedCount: 1 }); await wait(20); assert.equal(success, 0);
});

test('异常响应不能把消息当成已读', async () => {
  let error = '', success = 0;
  const reporter = createReadReporter(async () => ({ updatedCount: 2 }), () => success++, value => { error = value; });
  try {
    reporter.setVisible([oid(1)]); await until(() => !!error); assert.equal(success, 0);
  } finally { reporter.dispose(); }
});

const countsBuild = buildSync({ entryPoints: [path.join(__dirname, '../src/lib/unreadCounts.ts')],
  bundle: true, write: false, platform: 'node', format: 'cjs' });
const countsModule = { exports: {} };
new Function('module', 'exports', countsBuild.outputFiles[0].text)(countsModule, countsModule.exports);
const { fetchUnreadCounts } = countsModule.exports;
const conversation = (peer, id, count) => ({ conversationId: `1_${peer}`, peerUserId: peer,
  name: `用户${peer}`, unreadCount: count,
  lastMessage: { id: oid(id), fromUserId: peer, toUserId: 1, content: 'hi', sentAt: 1 } });

test('未读同步只读取已加载页，使用服务端数量而不是累计本地消息', async () => {
  const calls = [];
  const fetchPage = async cursor => {
    calls.push(cursor);
    return cursor ? { list: [conversation(3, 8, 2)], nextCursor: '', hasMore: false }
      : { list: [conversation(2, 9, 4)], nextCursor: oid(9), hasMore: true };
  };
  const signal = new AbortController().signal;
  assert.deepEqual(await fetchUnreadCounts(1, 2, signal, fetchPage), { 2: 4, 3: 2 });
  assert.deepEqual(calls, ['', oid(9)]);
  assert.deepEqual(await fetchUnreadCounts(1, 1, signal, fetchPage), { 2: 4 });
});

test('未读响应缺字段或后续页失败不产生部分成功快照', async () => {
  const signal = new AbortController().signal;
  await assert.rejects(fetchUnreadCounts(1, 1, signal, async () => ({
    list: [conversation(2, 9, undefined)], nextCursor: '', hasMore: false,
  })));
  await assert.rejects(fetchUnreadCounts(1, 2, signal, async cursor => {
    if (cursor) throw Error('offline');
    return { list: [conversation(2, 9, 4)], nextCursor: oid(9), hasMore: true };
  }));
});

test('取消未读同步后不继续请求其他页', async () => {
  const controller = new AbortController(); let calls = 0;
  await assert.rejects(fetchUnreadCounts(1, 2, controller.signal, async () => {
    calls++; controller.abort();
    return { list: [conversation(2, 9, 4)], nextCursor: oid(9), hasMore: true };
  }));
  assert.equal(calls, 1);
});

test('已读HTTP请求复用JWT，正文只传消息IDs、不允许指定阅读者', async () => {
  const apiBuild = buildSync({ entryPoints: [path.join(__dirname, '../src/api/im.ts')],
    bundle: true, write: false, platform: 'node', format: 'cjs' });
  const apiModule = { exports: {} };
  new Function('module', 'exports', apiBuild.outputFiles[0].text)(apiModule, apiModule.exports);
  const oldFetch = global.fetch, oldStorage = global.localStorage;
  try {
    global.localStorage = { getItem: () => JSON.stringify({ id: 1, name: 'test', accessToken: 'test-token',
      accessExpire: Math.floor(Date.now() / 1000) + 600 }) };
    const signal = new AbortController().signal;
    global.fetch = async (url, options) => {
      assert.equal(url, '/api/im/messages/2/read'); assert.equal(options.method, 'POST');
      assert.equal(options.headers.get('Authorization'), 'Bearer test-token');
      assert.equal(options.signal, signal);
      assert.deepEqual(JSON.parse(options.body), { messageIds: [oid(3)] });
      return new Response(JSON.stringify({ updatedCount: 0 }), { status: 200 });
    };
    assert.deepEqual(await apiModule.exports.markMessagesReadApi(2, [oid(3)], signal), { updatedCount: 0 });
  } finally { global.fetch = oldFetch; global.localStorage = oldStorage; }
});
