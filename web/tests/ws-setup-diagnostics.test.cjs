const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const React = require('../node_modules/react');
const { renderToStaticMarkup } = require('../node_modules/react-dom/server');
const { buildSync } = require('../node_modules/esbuild');
const built = buildSync({ entryPoints: [path.join(__dirname, '../src/components/SetupDiagnostics.tsx')], bundle: true, platform: 'node', format: 'cjs', write: false, external: ['react', 'react/jsx-runtime'] });
const loaded = { exports: {} };
new Function('require', 'module', 'exports', built.outputFiles[0].text)(name => name === 'react' ? React : name === 'react/jsx-runtime' ? require('../node_modules/react/jsx-runtime') : require(name), loaded, loaded.exports);
const render = props => renderToStaticMarkup(React.createElement(loaded.exports.SetupDiagnostics, props));

test('失败诊断展示分类总数、HTTP、系统码和省略样本数，文本安全转义', () => {
  const html = render({ supported: true, report: { setupDiagnosticsVersion: 1,
    setupFailureCounts: { 'handshake/http_upgrade/http/HTTP_503': 73 }, setupFailuresOmitted: 23,
    setupFailures: [{ at: '2026-10-21T05:00:00Z', stage: 'handshake', accountIndex: 7, userId: 17, category: 'http', phase: 'http_upgrade', httpStatus: 503, socketCode: 10054, durationMs: 123.4, message: '<script>example</script>' }] } });
  for (const text of ['73 次', 'HTTP 503', '10054', '#7', '23', '123.4', 'HTTP升级', '&lt;script&gt;']) assert.ok(html.includes(text), text);
  assert.ok(!html.includes('<script>'));
});

test('旧报告不伪造零失败，新报告无错误时显示明确空态', () => {
  assert.match(render({ supported: true, report: {} }), /旧报告无法补回/);
  assert.match(render({ supported: false }), /请更新本机Go引擎/);
  assert.match(render({ supported: true, report: { setupDiagnosticsVersion: 1 } }), /暂未记录登录或握手失败/);
});
