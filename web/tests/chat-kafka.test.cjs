const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const { buildSync } = require('../node_modules/esbuild');

function load(file) {
  const result = buildSync({ entryPoints: [path.join(__dirname, '../src/lib', file)],
    bundle: true, write: false, platform: 'node', format: 'cjs' });
  const module = { exports: {} };
  new Function('module', 'exports', result.outputFiles[0].text)(module, module.exports);
  return module.exports;
}
const { isChatPublishResult } = load('chatPublishResult.ts');
const { mergeChatState, mergeChatEntry, isPersistedChatState, isSameChatMessage } = load('chatState.ts');
const base = { key: 1, id: 'abcdef000000000000000001', fromUserId: 1, toUserId: 2,
  content: '测试', sentAt: 1700000000, state: 'accepted' };

test('受理结果拒绝错误身份、群聊、未知状态和非法字段', () => {
  const result = { ...base, type: 'chat_publish_result', status: 'accepted' };
  assert.equal(isChatPublishResult(result, 1), true);
  assert.equal(isChatPublishResult({ ...result, status: 'unknown' }, 1), true);
  for (const change of [{ type: 'chat' }, { status: 'stored' }, { fromUserId: 2 },
    { toUserId: 1 }, { groupId: 3 }, { id: 'bad' }, { sentAt: 0 }, { content: '' },
    { content: 'a'.repeat(1001) }, { message: {} }]) {
    assert.equal(isChatPublishResult({ ...result, ...change }, 1), false);
  }
  assert.equal(isChatPublishResult(result, 2), false);
});

test('两种到达顺序、重复通知及迟到unknown均不降低保存状态', () => {
  for (const states of [['accepted', 'stored', 'accepted', 'unknown'],
    ['stored', 'accepted', 'unknown', 'stored'], ['unknown', 'accepted', 'forwarded', 'stored']]) {
    assert.equal(states.reduce(mergeChatState), states.includes('forwarded') ? 'forwarded' : 'stored');
  }
  assert.equal(mergeChatState('unknown', 'accepted'), 'accepted');
});

test('合并保留本地key和已读证据，清除过时错误', () => {
  const merged = mergeChatEntry({ ...base, state: 'forwarded', readAt: 20 },
    { ...base, key: 99, state: 'unknown', readAt: 10, error: '未知' });
  assert.equal(merged.state, 'forwarded');
  assert.equal(merged.key, 1);
  assert.equal(merged.readAt, 20);
  assert.equal(merged.error, undefined);
  const history = mergeChatEntry({ ...base, state: 'history' }, base);
  assert.equal(history.state, 'history');
});

test('仅受理/未知不能当作历史；同ID不能悄悄替换正文', () => {
  for (const state of ['pending', 'accepted', 'unknown', 'failed']) assert.equal(isPersistedChatState(state), false);
  for (const state of ['stored', 'forwarded', 'received', 'history']) assert.equal(isPersistedChatState(state), true);
  assert.equal(isSameChatMessage(base, { ...base, id: base.id.toUpperCase() }), true);
  assert.equal(isSameChatMessage(base, { ...base, content: '其他内容' }), false);
});
