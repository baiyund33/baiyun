const { test } = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const path = require('node:path');
const { build } = require('../node_modules/esbuild');
const { chromium } = require(process.env.BAIYUN_PLAYWRIGHT_MODULE || 'playwright');

test('Kafka压测页面实际浏览器提交V3参数并分开展示结果（模拟引擎）', { timeout: 30000 }, async () => {
  const script = await build({ stdin: { sourcefile:'burst-harness.tsx', resolveDir:path.join(__dirname,'..'), loader:'tsx',
    contents:`import React from 'react'; import {createRoot} from 'react-dom/client';
      import {MessageBurstPage} from './src/pages/MessageBurstPage';
      createRoot(document.getElementById('root')).render(<MessageBurstPage/>);` },
    bundle:true, write:false, platform:'browser', jsx:'automatic', loader:{'.css':'empty'}, define:{'process.env.NODE_ENV':'"test"'} });
  const latency = {samples:10,p50Ms:2,p95Ms:3,p99Ms:4,maxMs:5};
  let submitted;
  const engine = http.createServer(async (req,res) => {
    if (req.url === '/harness.js') { res.setHeader('content-type','text/javascript'); res.end(script.outputFiles[0].text); return; }
    if (!req.url.startsWith('/ws-loadtest-control/')) { res.setHeader('content-type','text/html');res.end('<div id="root"></div><script src="/harness.js"></script>');return; }
    res.setHeader('content-type','application/json');
    if (req.url.endsWith('/session')) { res.end(JSON.stringify({key:'mock-only'})); return; }
    if (req.url.endsWith('/start')) {
      let body=''; for await (const chunk of req) body+=chunk;
      submitted=JSON.parse(body); res.statusCode=202; res.end(JSON.stringify({runId:'mock-v3'}));return;
    }
    const report = submitted ? {runId:'mock-v3',status:'failed',phase:'finished',statisticsVersion:3,percentilesFinal:true,
      config:{...submitted,password:undefined},peakInFlight:30,recoverySeconds:-1,
      messages:{written:100,accepted:100,acknowledged:80,received:75,missingAck:20,missingReceive:25,
        acceptedPendingSave:20,publishUnknown:2,unresolvedPublish:0,duplicatePublish:3,acceptanceLatency:latency},
      stages:[],points:[],audit:{enabled:false},failures:[],businessFailureCounts:{}} : undefined;
    res.end(JSON.stringify({supported:true,kafkaSupported:true,running:false,runId:submitted?'mock-v3':'',report}));
  });
  await new Promise(resolve=>engine.listen(0,'127.0.0.1',resolve));
  let browser;
  try {
    browser=await chromium.launch({channel:process.env.BAIYUN_BROWSER_CHANNEL||'msedge',headless:true});
    const page=await browser.newPage(); const errors=[];page.on('pageerror',e=>errors.push(e.message));
    await page.goto(`http://127.0.0.1:${engine.address().port}`);
    await page.getByText('● 本机引擎已连接',{exact:true}).waitFor();
    await page.getByLabel('发压等待模式').selectOption('accepted');
    await page.getByLabel('全局在途上限（0沿用账号数）').fill('2000');
    await page.getByLabel('统一密码').fill('mock-password');
    await page.getByLabel('我确认此次测试会真实占用服务器资源并保存聊天消息。').check();
    await page.getByRole('button',{name:'▶ 开始消息压测'}).click();
    await page.getByRole('heading',{name:'受理与保存分开观察'}).waitFor();
    await page.waitForFunction(()=>document.body.textContent.includes('100')&&document.body.textContent.includes('受理后继续'));
    assert.equal(submitted.waitFor,'accepted');assert.equal(submitted.maxInFlight,2000);
    assert.equal(await page.getByLabel('统一密码').inputValue(),'');
    const admission=page.locator('section').filter({has:page.getByRole('heading',{name:'受理与保存分开观察'})});
    assert.match(await admission.innerText(),/Kafka已受理\s+100/);
    assert.match(await admission.innerText(),/已受理待保存确认\s+20/);
    assert.match(await page.locator('[aria-label="消息压测指标"]').innerText(),/保存确认\s*80/);
    assert.match(await page.locator('[aria-label="消息压测指标"]').innerText(),/接收方实收\s*75/);
    assert.deepEqual(errors,[]);
  } finally {
    if(browser)await browser.close();
    engine.closeAllConnections();await new Promise(resolve=>engine.close(resolve));
  }
});
