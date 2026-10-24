const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const { buildSync } = require('../node_modules/esbuild');
const built = buildSync({ entryPoints: [path.join(__dirname, '../src/lib/httpBenchAccounts.ts')], bundle: true, write: false, platform: 'node', format: 'cjs' });
const result = { exports: {} };
new Function('module', 'exports', built.outputFiles[0].text)(result, result.exports);
const { DEFAULT_HTTP_ACCOUNT_TEXT, parseHTTPAccounts } = result.exports;

test('默认池恰好100个唯一账号，从wsbench0001至wsbench0100，不包含0000', () => {
  const phones = parseHTTPAccounts(DEFAULT_HTTP_ACCOUNT_TEXT);
  assert.equal(phones.length, 100);
  assert.equal(phones[0], 'wsbench0001');
  assert.equal(phones[99], 'wsbench0100');
  assert.equal(phones.includes('wsbench0000'), false);
});

test('多账号支持粘贴、JSON数组和既有WS账号清单，仅提取字符串phone', () => {
  assert.deepEqual(parseHTTPAccounts(' wsbench0001\nwsbench0002，wsbench0003 '), ['wsbench0001', 'wsbench0002', 'wsbench0003']);
  assert.deepEqual(parseHTTPAccounts('["a","b"]'), ['a', 'b']);
  const phones = parseHTTPAccounts(JSON.stringify({ server: 'https://example.test', accounts: [
    { id: 17, phone: 'a', passwordEnv: 'IGNORED', password: 'never-retain', accessToken: 'never-retain' },
    { id: 18, phone: 'b' },
  ] }));
  assert.deepEqual(phones, ['a', 'b']);
  assert.equal(JSON.stringify(phones).includes('never-retain'), false);
  assert.deepEqual(parseHTTPAccounts(''), []);
});

test('拒绝重复、数字账号、损坏清单及超大列表，错误不回显导入内容', () => {
  for (const text of ['a\na', '[123,456]', '{invalid private-value', '{"wrong":"private-value"}', '[{"phone":"a b"}]', '[null,"a"]', JSON.stringify(['x'.repeat(21), 'a'])]) {
    assert.throws(() => parseHTTPAccounts(text), error => !error.message.includes('private-value'));
  }
  assert.throws(() => parseHTTPAccounts(Array.from({ length: 10001 }, (_, i) => `user${i}`).join('\n')), /10000/);
});
