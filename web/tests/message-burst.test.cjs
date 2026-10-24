const assert = require('node:assert/strict');
const { test } = require('node:test');
const path = require('node:path');
const React = require('../node_modules/react');
const { renderToStaticMarkup } = require('../node_modules/react-dom/server');
const { buildSync } = require('../node_modules/esbuild');
function load(file) {
  const built = buildSync({entryPoints:[path.join(__dirname, '../src', file)],bundle:true,platform:'node',format:'cjs',write:false,loader:{'.css':'empty'},external:['react','react/jsx-runtime']});
  const m = { exports:{} };
  new Function('require','module','exports',built.outputFiles[0].text)(name => name==='react'?React:name==='react/jsx-runtime'?require('../node_modules/react/jsx-runtime'):require(name),m,m.exports);
  return m.exports;
}
const { defaultBurst, burstProblem, burstPresets } = load('lib/burstLoadTest.ts');
const { BurstResults, MessageBurstPage } = load('pages/MessageBurstPage.tsx');
test('突发消息默认小流量，预设和整数、规模、URL均受约束',()=>{
  assert.equal(burstProblem(defaultBurst),'');assert.equal(defaultBurst.ensureFriends,false);
  for (const phases of Object.values(burstPresets)) assert.equal(burstProblem({...defaultBurst,phases}),'');
  for (const update of [{users:3},{users:0},{users:2.5},{payloadBytes:1001},{timeoutMs:0},{prefix:'../p'},{userApi:'http://u:secret@example.test'},{ws:'wss://example.test/ws?token=secret'},{phases:[{name:'x',rate:10000,seconds:600}]}]) assert.notEqual(burstProblem({...defaultBurst,...update}),'');
});

test('Kafka等待模式与在途上限校验，默认保留保存确认对照', () => {
  assert.equal(defaultBurst.waitFor, 'stored');
  assert.equal(defaultBurst.maxInFlight, 0);
  assert.equal(burstProblem({...defaultBurst, waitFor:'accepted', maxInFlight:2000}), '');
  for (const update of [{waitFor:'received'}, {maxInFlight:-1}, {maxInFlight:20001}, {maxInFlight:1.5}]) {
    assert.notEqual(burstProblem({...defaultBurst, ...update}), '');
  }
});

test('消息总量支持3000每秒100秒，累计超过30万仍拒绝', () => {
  const phases = [{name:'steady',rate:3000,seconds:100}];
  assert.equal(burstProblem({...defaultBurst, phases}), '');
  assert.notEqual(burstProblem({...defaultBurst, phases:[...phases,{name:'extra',rate:1,seconds:1}]}), '');
});

test('V3报告分开显示受理和最终保存，旧报告不伪造受理数', () => {
  const latency={samples:1,p50Ms:1,p95Ms:2,p99Ms:3,maxMs:3};
  const report={statisticsVersion:3,percentilesFinal:true,runId:'v3',config:{waitFor:'accepted'},
    peakInFlight:8,phase:'finished',recoverySeconds:1,stages:[],points:[],audit:{enabled:false},
    messages:{written:10,accepted:10,acknowledged:6,received:5,acceptedPendingSave:4,publishUnknown:1,
      unresolvedPublish:0,duplicatePublish:2,acceptanceLatency:latency},failures:[]};
  const html=renderToStaticMarkup(React.createElement(BurstResults,{report}));
  for(const text of ['Kafka已受理','保存确认','已受理待保存确认','受理 P95 / P99','不是Kafka消费组Lag','受理后继续']) assert.ok(html.includes(text),text);
  assert.match(html,/2.0 \/ 3.0ms/);
  const old=renderToStaticMarkup(React.createElement(BurstResults,{report:{...report,messages:{written:10},config:{}}}));
  assert.match(old,/Kafka已受理 <b>—<\/b>/);
});
test('消息界面首次渲染不伪造吞吐，缺少凭据与引擎时禁止开始',()=>{
  const html=renderToStaticMarkup(React.createElement(MessageBurstPage));
  assert.match(html,/开始消息压测/);assert.match(html,/button[^>]*disabled[^>]*>▶ 开始消息压测/);
  assert.match(html,/只登录已有账号/);assert.match(html,/确认此次测试/);assert.match(html,/不含密码/);assert.ok(!html.includes('100%'));
});
test('报告区分未发出、超时、晚确认与历史未核实，动态文本安全转义',()=>{
  const latency={samples:1,p50Ms:2,p95Ms:3,p99Ms:4,maxMs:4};
  const report={runId:'id',phase:'finished',recoverySeconds:-1,businessFailureCounts:{server_reported_save_failure:2},messages:{written:4,acknowledged:2,received:1,missingAck:2,missingReceive:3,ackTimeouts:2,businessErrors:2,writeErrors:0,duplicateAck:0,duplicateReceive:0,idMismatches:0,unexpectedDisconnects:0},stages:[{name:'<script>bad</script>',rate:10,seconds:1,elapsed:1,planned:10,offered:10,busy:6,generatorLate:0,written:4,ack:2,received:1,ackTimeouts:2,lateAck:1,ackLatency:latency,receiveLatency:latency}],points:[{pendingAck:2,pendingReceive:3}],audit:{enabled:true,conversations:1,complete:0,truncated:1,errors:0,matched:2,duplicates:0,notFound:0,unresolved:2,ackNotFound:0,unackedPersisted:0,idMismatches:0},failures:[]};
  const html=renderToStaticMarkup(React.createElement(BurstResults,{report}));
  for(const text of ['忙未发','晚确认','尚未核实','未在排空期收齐','&lt;script&gt;','服务端报告保存失败'])assert.ok(html.includes(text),text);
  assert.ok(!html.includes('<script>'));assert.ok(!html.includes('永久丢失率'));
});

function formHarness(supported = true) {
  const values = []; let cursor = 0;
  const built = buildSync({entryPoints:[path.join(__dirname,'../src/pages/MessageBurstPage.tsx')],bundle:true,platform:'node',format:'cjs',write:false,loader:{'.css':'empty'},external:['react','react/jsx-runtime']});
  const hooks = {...React,useEffect(){},useRef:v=>({current:v}),useState(initial){
    const i=cursor++; if(!(i in values)) values[i]=typeof initial==='function'?initial():initial;
    return [values[i],v=>{values[i]=typeof v==='function'?v(values[i]):v;}];
  }};
  const m={exports:{}};
  new Function('require','module','exports',built.outputFiles[0].text)(n=>n==='react'?hooks:n==='react/jsx-runtime'?require('../node_modules/react/jsx-runtime'):require(n),m,m.exports);
  values[3]='test-control-key'; values[4]={running:false,runId:'',supported};
  const all=n=>!n||typeof n!=='object'?[]:Array.isArray(n)?n.flatMap(all):[n,...all(n.props?.children)];
  return ()=>{cursor=0;return all(m.exports.MessageBurstPage());};
}

test('消息表单需密码和确认才能开始，提交后清空密码并锁定配置',async()=>{
  const render=formHarness();let nodes=render();
  const start=()=>nodes.find(n=>n.props?.className==='burst-primary');
  assert.equal(start().props.disabled,true);
  nodes.find(n=>n.type==='input'&&n.props.type==='password').props.onChange({target:{value:'only-in-memory'}});
  nodes=render();assert.equal(start().props.disabled,true);
  nodes.filter(n=>n.type==='input'&&n.props.type==='checkbox').at(-1).props.onChange({target:{checked:true}});
  nodes=render();assert.equal(start().props.disabled,false);
  const oldFetch=global.fetch;let payload;
  global.fetch=async(url,options)=>{
    assert.equal(url,'/ws-loadtest-control/burst/start');
    assert.equal(options.headers['X-Loadtest-Key'],'test-control-key');
    payload=JSON.parse(options.body);
    return new Response(JSON.stringify({runId:'mock-burst'}),{headers:{'content-type':'application/json'}});
  };
  try {
    start().props.onClick();await new Promise(resolve=>setImmediate(resolve));
    assert.equal(payload.users,100);assert.equal(payload.confirmData,true);assert.equal(payload.ensureFriends,false);
    assert.equal(payload.phases.reduce((sum,p)=>sum+p.rate*p.seconds,0),10);
    nodes=render();assert.equal(start().props.disabled,true);
    assert.equal(nodes.find(n=>n.type==='input'&&n.props.type==='password').props.value,'');
    assert.equal(nodes.find(n=>n.type==='fieldset').props.disabled,true);
  } finally {global.fetch=oldFetch;}
});

test('旧引擎即使填写完整也不能提交突发消息任务',()=>{
  const render=formHarness(false);let nodes=render();
  nodes.find(n=>n.type==='input'&&n.props.type==='password').props.onChange({target:{value:'memory'}});
  nodes.filter(n=>n.type==='input'&&n.props.type==='checkbox').at(-1).props.onChange({target:{checked:true}});
  nodes=render();assert.equal(nodes.find(n=>n.props?.className==='burst-primary').props.disabled,true);
});

test('已支持旧突发功能但无Kafka能力的引擎不能启动受理模式', () => {
  const render=formHarness(true); let nodes=render();
  nodes.find(n=>n.type==='input'&&n.props.type==='password').props.onChange({target:{value:'memory'}});
  nodes.filter(n=>n.type==='input'&&n.props.type==='checkbox').at(-1).props.onChange({target:{checked:true}});
  nodes.find(n=>n.type==='select'&&n.props.value==='stored').props.onChange({target:{value:'accepted'}});
  nodes=render();
  assert.equal(nodes.find(n=>n.props?.className==='burst-primary').props.disabled,true);
});


test('V2运行中解释最终百分位，展示发压进程开销且不伪造不支持的CPU',()=>{
  const report={runId:'v2',statisticsVersion:2,percentilesFinal:false,recoverySeconds:-1,stages:[],points:[],audit:{enabled:false},failures:[],generator:[{at:'now',phase:'burst',heapBytes:1048576,totalAllocatedBytes:2097152,goroutines:20,gcCycles:3,gcCpuSeconds:0.1,gcPauseCpuSeconds:0.01,snapshotMs:0.02}]};
  const html=renderToStaticMarkup(React.createElement(BurstResults,{report}));
  assert.match(html,/运行中仅更新计数/);assert.match(html,/发压进程开销/);assert.match(html,/未提供/);assert.match(html,/0.02ms/);
});
