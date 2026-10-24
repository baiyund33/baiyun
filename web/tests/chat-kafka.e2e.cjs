// 完全本地的React/WS模拟，不使用账号、令牌、真实接口或数据库。
const { test } = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const path = require('node:path');
const { build } = require('../node_modules/esbuild');
const { chromium } = require(process.env.BAIYUN_PLAYWRIGHT_MODULE || 'playwright');
const oid = n => n.toString(16).padStart(24, '0');
const frame = (n, extra = {}) => ({ type: 'chat', id: oid(n), fromUserId: 1, toUserId: 2,
  content: '测试', sentAt: 1700000000 + n, delivery: 'stored', ...extra });
const accepted = n => frame(n, { type: 'chat_publish_result', status: 'accepted', delivery: undefined });

test('真实React组件处理Kafka乱序/重放/断线及历史保存证据', { timeout: 60000 }, async t => {
  const bundle = await build({ stdin: { sourcefile: 'chat-harness.tsx', resolveDir: path.join(__dirname, '..'),
    loader: 'tsx', contents: `
      import React from 'react';
      import { createRoot } from 'react-dom/client';
      import { useChat } from './src/hooks/useChat';
      import { ChatPanel } from './src/components/ChatPanel';
      function App() {
        const [owner, setOwner] = React.useState(1);
        const [panel, setPanel] = React.useState(0);
        const chat = useChat({ id: owner, name: '测试', accessToken: 'mock', accessExpire: 0 });
        window.chat = chat;
        window.setOwner = setOwner;
        window.reloadPanel = () => setPanel(x => x + 1);
        return <><pre id="state">{JSON.stringify(chat)}</pre><ChatPanel key={panel}
          userId={owner} peer={{ id: 2, name: '好友' }} messages={chat.messages}
          connected={chat.status === 'connected'} sending={chat.sending} onSend={chat.send} /></>;
      }
      createRoot(document.getElementById('root')).render(<App />);
    ` }, bundle: true, write: false, format: 'iife', platform: 'browser', jsx: 'automatic',
    define: { 'process.env.NODE_ENV': '"test"' }, plugins: [{ name: 'fake-im-api', setup(build) {
      build.onLoad({ filter: /[\\/]src[\\/]api[\\/]im\.ts$/ }, () => ({ loader: 'js', contents: `
        export async function listChatHistoryApi() { return { list: window.historyRows || [], hasMore: false, nextCursor: '' }; }
        export const listGroupHistoryApi = listChatHistoryApi;
        export async function markMessagesReadApi() { return { updatedCount: 0 }; }
      ` }));
    } }] });
  const server = http.createServer((req, res) => {
    if (req.url === '/harness.js') { res.setHeader('content-type', 'text/javascript'); res.end(bundle.outputFiles[0].text); }
    else { res.setHeader('content-type', 'text/html'); res.end('<div id="root"></div><script src="/harness.js"></script>'); }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  let browser;
  try {
    browser = await chromium.launch({ channel: process.env.BAIYUN_BROWSER_CHANNEL || 'msedge', headless: true });
    async function setup() {
      const page = await browser.newPage();
      const errors = [];
      page.on('pageerror', error => errors.push(error.message));
      await page.addInitScript(() => {
        window.historyRows = [];
        window.sockets = [];
        window.WebSocket = class {
          static OPEN = 1;
          readyState = 1;
          sent = [];
          constructor() { window.sockets.push(this); queueMicrotask(() => this.onopen?.()); }
          send(data) { this.sent.push(data); }
          emit(data) { this.onmessage?.({ data: JSON.stringify(data) }); }
          close() { if (this.readyState === 3) return; this.readyState = 3; this.onclose?.(); }
        };
        const original = window.setTimeout;
        window.setTimeout = (callback, delay, ...args) => {
          if (delay === 30000) window.expireChat = callback;
          return original(callback, delay, ...args);
        };
      });
      await page.goto(`http://127.0.0.1:${server.address().port}`);
      await page.waitForFunction(() => window.chat?.status === 'connected');
      return { page, errors };
    }
    const send = page => page.evaluate(() => window.chat.send(2, '测试'));
    async function emit(page, data) {
      await page.evaluate(data => window.sockets.at(-1).emit(data), data);
      await page.waitForTimeout(20);
    }
    const state = page => page.evaluate(() => JSON.parse(document.querySelector('#state').textContent));
    async function scenario(name, fn) {
      await t.test(name, async () => {
        const { page, errors } = await setup();
        try { await fn(page); assert.deepEqual(errors, []); } finally { await page.close(); }
      });
    }
    await scenario('accepted后最终通知更新同一气泡，已受理不冒充历史', async page => {
      assert.equal(await send(page), true);
      await emit(page, accepted(1));
      let s = await state(page);
      assert.equal(s.messages.length, 1); assert.equal(s.messages[0].state, 'accepted'); assert.equal(s.sending, false);
      assert.match(await page.locator('.chat-history').innerText(), /消息已受理/);
      assert.doesNotMatch(await page.locator('.chat-history').innerText(), /历史消息/);
      await emit(page, frame(1, { delivery: 'forwarded' }));
      await emit(page, accepted(1));
      await emit(page, frame(1));
      s = await state(page);
      assert.equal(s.messages.length, 1); assert.equal(s.messages[0].state, 'forwarded');
    });
    await scenario('最终通知先到，旧受理/重放不能结束下一条同正文等待', async page => {
      await send(page); await emit(page, frame(2));
      await send(page); await emit(page, accepted(2)); await emit(page, frame(2));
      let s = await state(page);
      assert.equal(s.messages.length, 2); assert.equal(s.messages[0].state, 'stored');
      assert.equal(s.messages[1].state, 'pending'); assert.equal(s.sending, true);
      await emit(page, accepted(3)); await emit(page, frame(3));
      s = await state(page); assert.equal(s.messages.length, 2); assert.equal(s.messages[1].state, 'stored');
    });
    await scenario('unknown不自动重发，迟到保存结果可以恢复', async page => {
      await send(page); await emit(page, { ...accepted(4), status: 'unknown' });
      assert.equal((await state(page)).messages[0].state, 'unknown');
      assert.equal(await page.evaluate(() => window.sockets[0].sent.length), 1);
      await emit(page, frame(4)); await emit(page, { ...accepted(4), status: 'unknown' });
      const s = await state(page); assert.equal(s.messages[0].state, 'stored'); assert.equal(s.messages[0].error, undefined);
    });
    await scenario('断线保留已受理事实，重连保存通知更新原消息', async page => {
      await send(page); await emit(page, accepted(5));
      await page.evaluate(() => window.sockets[0].close());
      await page.waitForFunction(() => window.chat.status === 'disconnected');
      let s = await state(page); assert.equal(s.messages[0].state, 'accepted'); assert.match(s.messages[0].error, /保存结果待核实/);
      await page.evaluate(() => window.chat.reconnect());
      await page.waitForFunction(() => window.chat.status === 'connected');
      await emit(page, frame(5)); s = await state(page);
      assert.equal(s.messages.length, 1); assert.equal(s.messages[0].state, 'stored'); assert.equal(s.messages[0].error, undefined);
      assert.equal(await page.evaluate(() => window.sockets[1].sent.length), 0);
    });
    await scenario('历史查询证明已保存时覆盖受理/未知显示', async page => {
      await send(page); await emit(page, { ...accepted(6), status: 'unknown' });
      await page.evaluate(record => { window.historyRows = [record]; window.reloadPanel(); }, frame(6));
      await page.waitForFunction(() => document.querySelector('.chat-history').textContent.includes('历史消息'));
      const text = await page.locator('.chat-history').innerText();
      assert.doesNotMatch(text, /受理结果未确认/);
      assert.equal(await page.locator('.chat-message').count(), 1);
    });
    await scenario('无效受理响应和同ID内容冲突不污染消息或解除pending', async page => {
      await send(page); await emit(page, { ...accepted(7), fromUserId: 3 });
      assert.equal((await state(page)).sending, true);
      await emit(page, accepted(7)); await emit(page, frame(7, { content: '篡改' }));
      const s = await state(page); assert.equal(s.messages[0].content, '测试'); assert.equal(s.messages[0].state, 'accepted');
      assert.match(s.error, /内容不一致/);
    });
    await scenario('原同步单聊、接收方和群聊仍然可用', async page => {
      await send(page); await emit(page, frame(8));
      await emit(page, frame(9, { fromUserId: 2, toUserId: 1 }));
      await emit(page, frame(9, { fromUserId: 2, toUserId: 1 }));
      await page.evaluate(() => window.chat.sendGroup(10, '测试'));
      await emit(page, frame(10, { type: 'group_chat', groupId: 10, toUserId: 0, delivery: 'forwarded' }));
      const s = await state(page);
      assert.deepEqual(s.messages.map(x => x.state), ['stored', 'received', 'forwarded']); assert.equal(s.sending, false);
    });
    await scenario('等待直接响应超时不自动重发，切换账号清空旧消息', async page => {
      await send(page); await page.evaluate(() => window.expireChat());
      await page.waitForFunction(() => window.chat.status === 'disconnected');
      assert.equal((await state(page)).messages[0].state, 'unknown');
      assert.equal(await page.evaluate(() => window.sockets[0].sent.length), 1);
      await page.evaluate(() => window.setOwner(3));
      await page.waitForFunction(() => window.chat.status === 'connected' && window.chat.messages.length === 0);
    });
  } finally {
    if (browser) await browser.close();
    await new Promise(resolve => server.close(resolve));
  }
});
