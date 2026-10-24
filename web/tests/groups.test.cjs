const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const { buildSync } = require('../node_modules/esbuild');
function load(file) {
  const built = buildSync({ entryPoints: [path.join(__dirname, '../src', file)], bundle: true,
    write: false, platform: 'node', format: 'cjs' });
  const result = { exports: {} };
  new Function('module', 'exports', built.outputFiles[0].text)(result, result.exports);
  return result.exports;
}
const { isChatEnvelope } = load('lib/chatEnvelope.ts');
const { isValidHistoryPage } = load('lib/historyPage.ts');
const { isHistoryMessageForUser } = load('lib/recentConversations.ts');
const oid = n => n.toString(16).padStart(24, '0');
const group = { id: oid(10), type: 'group_chat', groupId: 16, fromUserId: 17, toUserId: 0, content: 'hi', sentAt: 1 };
test('群ID与用户ID数值相同仍是不同会话，群消息不会进入私聊缓存', () => {
  assert.equal(isChatEnvelope(group, 16), true);
  assert.equal(isHistoryMessageForUser(group, 16), false);
  assert.equal(isChatEnvelope({ ...group, type: 'chat' }, 16), false);
  assert.equal(isChatEnvelope({ ...group, toUserId: 16 }, 16), false);
  assert.equal(isChatEnvelope({ ...group, groupId: -1 }, 16), false);
});
test('私聊仍校验当前用户，不接受不属于自己的私聊', () => {
  const message = { ...group, type: 'chat', groupId: 0, toUserId: 16 };
  assert.equal(isChatEnvelope(message, 16), true);
  assert.equal(isChatEnvelope({ ...message, toUserId: 18 }, 16), false);
});
test('历史页拒绝混群、混私聊、重复ID及不推进游标', () => {
  const page = list => ({ list, hasMore: false, nextCursor: '' });
  assert.equal(isValidHistoryPage(page([group]), 16, 16, '', 16), true);
  assert.equal(isValidHistoryPage(page([{ ...group, groupId: 18 }]), 16, 16, '', 16), false);
  assert.equal(isValidHistoryPage(page([group]), 16, 17, ''), false);
  assert.equal(isValidHistoryPage(page([group, group]), 16, 16, '', 16), false);
  assert.equal(isValidHistoryPage(page([group]), 16, 16, oid(10), 16), false);
});
test('群列表、创建、邀请、退出、解散及历史HTTP均使用JWT，不传操作者ID', async () => {
  const api = load('api/groups.ts'), im = load('api/im.ts');
  const oldFetch = global.fetch, oldStorage = global.localStorage;
  const calls = [];
  try {
    global.localStorage = { getItem: () => JSON.stringify({ id: 16, name: 'test', accessToken: 'unit-test', accessExpire: Math.floor(Date.now() / 1000) + 600 }) };
    global.fetch = async (url, options) => {
      assert.equal(options.headers.get('Authorization'), 'Bearer unit-test');
      const body = options.body ? JSON.parse(options.body) : undefined;
      assert.equal(body?.userId, undefined);
      calls.push({ url, method: options.method, body });
      return new Response('{}', { status: 200 });
    };
    await api.listGroupsApi(9); await api.createGroupApi('学习群', [17]);
    await api.listGroupMembersApi(9); await api.inviteGroupMembersApi(9, [18]);
    await api.leaveGroupApi(9); await api.dissolveGroupApi(9); await im.listGroupHistoryApi(9, oid(10));
    assert.deepEqual(calls.map(call => call.method), ['GET', 'POST', 'GET', 'POST', 'DELETE', 'DELETE', 'GET']);
    assert.deepEqual(calls[1].body, { name: '学习群', memberIds: [17] });
    assert.deepEqual(calls[3].body, { memberIds: [18] });
    assert.equal(calls[4].url, '/api/social/groups/9/membership');
    assert.equal(calls[5].url, '/api/social/groups/9');
    assert.match(calls[6].url, /\/api\/im\/groups\/9\/messages\?limit=20&beforeId=/);
  } finally { global.fetch = oldFetch; global.localStorage = oldStorage; }
});
