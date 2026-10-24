const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const { buildSync } = require('../node_modules/esbuild');

// 仅在内存中编译纯函数模块；不启动浏览器、不调用真实接口或数据库。
const built = buildSync({
  entryPoints: [path.join(__dirname, '../src/lib/recentConversations.ts')],
  bundle: true, write: false, platform: 'node', format: 'cjs', target: 'node18',
});
const loaded = { exports: {} };
new Function('module', 'exports', 'require', built.outputFiles[0].text)(loaded, loaded.exports, require);
const {
  readRecentConversations, writeRecentConversations, mergeRecentConversation,
  isHistoryMessageForUser,
} = loaded.exports;

const now = Math.floor(Date.now() / 1000);
const objectId = value => value.toString(16).padStart(24, '0');
const message = (peer, n = peer, time = now - 10) => ({
  id: objectId(n), fromUserId: 1, toUserId: peer, content: `消息${n}`, sentAt: time,
});
const storage = () => {
  const values = new Map();
  return { values, getItem: key => values.get(key) ?? null, setItem: (key, value) => values.set(key, value) };
};

test('只接受当前账号与指定好友之间、格式有效的历史消息', () => {
  assert.equal(isHistoryMessageForUser(message(18), 1, 18), true);
  assert.equal(isHistoryMessageForUser({ ...message(18), fromUserId: 18, toUserId: 1 }, 1, 18), true);
  for (const changed of [
    { id: 'broken' }, { fromUserId: 17 }, { toUserId: 1 }, { content: '  ' },
    { content: '字'.repeat(1001) }, { sentAt: -1 }, { sentAt: Number.MAX_SAFE_INTEGER },
    { sentAt: now + 3600 }, { toUserId: Number.MAX_SAFE_INTEGER + 1 },
  ]) assert.equal(isHistoryMessageForUser({ ...message(18), ...changed }, 1, 18), false);
  assert.equal(isHistoryMessageForUser(message(18), 2, 18), false);
  assert.equal(isHistoryMessageForUser(message(18), 1, 19), false);
  assert.equal(isHistoryMessageForUser(null, 1), false);
});

test('会话按账号缓存，只保留允许的字段，不保存JWT', () => {
  const memory = storage();
  const entry = {
    id: 18, name: '好友', openedAt: Date.now() - 1000,
    latest: { ...message(18), accessToken: 'must-not-save' }, accessToken: 'must-not-save', unread: 9,
  };
  writeRecentConversations(1, { 18: entry }, memory);
  const restored = readRecentConversations(1, memory);
  assert.deepEqual(restored[18], {
    id: 18, name: '好友', openedAt: entry.openedAt, latest: message(18),
  });
  const raw = [...memory.values.values()][0];
  assert.equal(raw.includes('must-not-save'), false);
  assert.equal(raw.includes('unread'), false);
  assert.deepEqual(readRecentConversations(2, memory), {});
  // 即使存储错误地返回另一个账号的内容，也不能读入。
  assert.deepEqual(readRecentConversations(2, { getItem: () => raw }), {});
});

test('损坏缓存、跨用户消息、非法时间不会使页面崩溃', () => {
  for (const raw of [null, 'invalid-json', 'null', '[]', '{"version":99}', '{"version":1,"userId":1,"items":{}}']) {
    assert.deepEqual(readRecentConversations(1, { getItem: () => raw }), {});
  }
  const raw = JSON.stringify({ version: 1, userId: 1, items: [
    { id: 18, name: '错误身份', openedAt: 0, latest: { ...message(18), fromUserId: 17 } },
    { id: 19, name: '未来时间', openedAt: Date.now() + 3600000 },
    { id: 1, name: '自己', openedAt: 0 },
    { id: 20, name: '有效', openedAt: 0, latest: message(20) },
  ] });
  assert.deepEqual(Object.keys(readRecentConversations(1, { getItem: () => raw })), ['20']);
  assert.doesNotThrow(() => writeRecentConversations(1, {}, { setItem: () => { throw Error('quota'); } }));
  assert.deepEqual(readRecentConversations(1, { getItem: () => { throw Error('disabled'); } }), {});
});

test('最多缓存最近200会话，保留最新摘要', () => {
  const memory = storage();
  const items = {};
  for (let id = 2; id <= 202; id++) {
    items[id] = { id, name: `好友${id}`, openedAt: 0, latest: message(id, id, now - 300 + id) };
  }
  writeRecentConversations(1, items, memory);
  const restored = readRecentConversations(1, memory);
  assert.equal(Object.keys(restored).length, 200);
  assert.equal(restored[2], undefined);
  assert.ok(restored[202]);
});

test('恢复的旧历史不能覆盖新WS消息；保留原openedAt和真实昵称', () => {
  const previous = { 18: { id: 18, name: '真实昵称', openedAt: 123, latest: message(18, 100, now - 5) } };
  const unchanged = mergeRecentConversation(previous, {
    id: 18, name: '用户 18', openedAt: 999, latest: message(18, 99, now - 10),
  });
  assert.equal(unchanged, previous);
  const renamed = mergeRecentConversation(previous, { id: 18, name: '改名后', openedAt: 999 });
  assert.equal(renamed[18].name, '改名后');
  assert.equal(renamed[18].openedAt, 123);
  assert.equal(renamed[18].latest, previous[18].latest);
  const newer = mergeRecentConversation(previous, {
    id: 18, name: '真实昵称', openedAt: 999, latest: message(18, 101, now - 5),
  });
  assert.equal(newer[18].latest.id, objectId(101));
  assert.equal(newer[18].openedAt, 123);
  assert.equal(previous[18].latest.id, objectId(100));
  assert.equal(mergeRecentConversation(previous, { ...previous[18], latest: { ...previous[18].latest } }), previous);
});

test('昵称从占位名恢复为好友名，手动打开的空会话可以缓存', () => {
  const previous = { 18: { id: 18, name: '用户 18', openedAt: 123 } };
  const merged = mergeRecentConversation(previous, { id: 18, name: '真实昵称', openedAt: 0, latest: message(18) });
  assert.equal(merged[18].name, '真实昵称');
  assert.equal(merged[18].openedAt, 123);
  const memory = storage();
  writeRecentConversations(1, previous, memory);
  assert.deepEqual(readRecentConversations(1, memory), previous);
});

