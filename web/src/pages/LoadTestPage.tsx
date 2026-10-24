import { useEffect, useRef, useState } from 'react';
import { getSavedSession } from '../api/auth';
import { LoadOptions, LoadSnapshot, runHttpLoadTest } from '../lib/httpLoadTest';
import './LoadTestPage.css';

const targets = [
  { id: 'friends', name: '好友列表', path: '/api/social/friends?page=1&pageSize=20', group: '社交服务' },
  { id: 'groups', name: '群聊列表', path: '/api/social/groups?limit=20', group: '社交服务' },
  { id: 'conversations', name: '最近会话', path: '/api/im/conversations?limit=20', group: '消息服务' },
  { id: 'history', name: '单聊历史', path: '', group: '消息服务' },
];
const number = (value: number, digits = 1) => value.toLocaleString('zh-CN', { maximumFractionDigits: digits });

export function LoadTestPage() {
  const [target, setTarget] = useState('friends');
  const [friendId, setFriendId] = useState('');
  const [concurrency, setConcurrency] = useState(5);
  const [duration, setDuration] = useState(15);
  const [maxRequests, setMaxRequests] = useState(1000);
  const [timeout, setTimeoutMs] = useState(5000);
  const [result, setResult] = useState<LoadSnapshot | null>(null);
  const [runOptions, setRunOptions] = useState<LoadOptions | null>(null);
  const [error, setError] = useState('');
  const [running, setRunning] = useState(false);
  const controller = useRef<AbortController | null>(null);
  const mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; controller.current?.abort(); }; }, []);
  const chosen = targets.find(item => item.id === target)!;
  const path = target === 'history' ? `/api/im/messages/${friendId}?limit=20` : chosen.path;
  async function start() {
    if (controller.current) return;
    const session = getSavedSession();
    if (!session) { setError('请先在聊天页面登录，再回到此页面开始测试。'); return; }
    const options = { path, concurrency, durationSeconds: duration, maxRequests, timeoutMs: timeout };
    const current = new AbortController(); controller.current = current;
    setError(''); setResult(null); setRunOptions(options); setRunning(true);
    try {
      await runHttpLoadTest(options, session.accessToken, current.signal, snapshot => {
        if (mounted.current) setResult(snapshot);
      });
    } catch (reason) { if (mounted.current) setError(reason instanceof Error ? reason.message : '无法启动测试'); }
    finally { controller.current = null; if (mounted.current) setRunning(false); }
  }
  function download() {
    if (!result || !runOptions) return;
    const report = { exportedAt: new Date().toISOString(), origin: window.location.origin,
      model: 'browser-http-closed-loop', options: runOptions, result };
    const url = URL.createObjectURL(new Blob([JSON.stringify(report, null, 2)], { type: 'application/json' }));
    const link = document.createElement('a'); link.href = url;
    link.download = `baiyun-http-loadtest-${Date.now()}.json`; link.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  const state = running ? '测试进行中' : result?.state === 'unauthorized' ? '登录已失效，测试终止'
    : result?.state === 'stopped' ? '已手动停止' : result ? '测试已结束' : '准备就绪';
  const progress = result && runOptions ? Math.min(100, Math.max(result.elapsedSeconds / runOptions.durationSeconds,
    result.attempted / runOptions.maxRequests) * 100) : 0;
  const elapsed = result?.elapsedSeconds || 0;
  const seconds = result ? Math.max(1, Math.ceil(elapsed)) : 10;
  const bucketMap = new Map(result?.points.map(point => [point.second, point]) || []);
  const bars = Array.from({ length: seconds }, (_, second) => bucketMap.get(second)?.completed || 0);
  const maxBucket = Math.max(1, ...bars);
  const chartPoints = bars.map((value, index) => `${index / Math.max(1, bars.length - 1) * 740 + 10},${168 - value / maxBucket * 144}`).join(' ');
  const display = (value: number | undefined, digits = 1) => result && result.completed ? number(value || 0, digits) : '—';
  return <main className="loadtest-page">
    <header className="loadtest-header"><a href="/" className="loadtest-brand">☁ 白云 <span>实验室</span></a><nav><a href="/loadtest/ws">WS 消息压测 ↗</a><span>HTTP 性能测试</span><a href="/">返回聊天 ↗</a></nav></header>
    <div className="loadtest-container"><section className="loadtest-intro"><div><p className="loadtest-eyebrow">PERFORMANCE LAB</p><h1>让性能，有据可看。</h1><p>用真实请求，观察接口在持续负载下的吞吐量与响应延迟。</p></div><span className={`loadtest-state ${running ? 'is-running' : ''}`} role="status"><i />{state}</span></section>
      <div className="loadtest-layout"><form className="loadtest-config loadtest-card" onSubmit={event => { event.preventDefault(); void start(); }}>
        <div className="loadtest-card-title"><span className="loadtest-step">01</span><div><h2>配置测试</h2><p>同源 · GET · 当前登录账号</p></div></div>
        <label htmlFor="load-target">测试接口</label><select id="load-target" value={target} disabled={running} onChange={event => setTarget(event.target.value)}>{targets.map(item => <option key={item.id} value={item.id}>{item.name} · {item.group}</option>)}</select>
        {target === 'history' && <><label htmlFor="load-friend">聊天对象用户 ID</label><input id="load-friend" value={friendId} disabled={running} required inputMode="numeric" pattern="[1-9][0-9]*" onChange={event => setFriendId(event.target.value)} placeholder="填写你的好友用户 ID" /></>}
        <code className="loadtest-endpoint">GET {path}</code>
        <div className="loadtest-field-grid"><label>并发请求数<input type="number" min="1" step="1" required disabled={running} value={concurrency} onChange={event => setConcurrency(Number(event.target.value))} /><small>正整数，实际并发受浏览器限制</small></label>
          <label>持续时间 / 秒<input type="number" min="1" max="120" required disabled={running} value={duration} onChange={event => setDuration(Number(event.target.value))} /><small>最长 120 秒</small></label>
          <label>请求数量上限<input type="number" min="1" max="20000" required disabled={running} value={maxRequests} onChange={event => setMaxRequests(Number(event.target.value))} /><small>达到上限即结束</small></label>
          <label>单次超时 / 毫秒<input type="number" min="100" max="10000" required disabled={running} value={timeout} onChange={event => setTimeoutMs(Number(event.target.value))} /><small>超时计入失败</small></label></div>
        <p className="loadtest-scope">请求发往 <strong>{window.location.host}</strong>。同一账号的数据查询，每个任务完成后再发下一次，不自动创建账号或写入消息。</p>
        {error && <p className="loadtest-error" role="alert">{error}</p>}
        {result?.state === 'unauthorized' && <p className="loadtest-error" role="alert">登录令牌失效，已停止后续请求。请重新登录。</p>}
        <div className="loadtest-controls"><button className="loadtest-start" disabled={running} type="submit">{running ? '● 测试进行中' : '▶ 开始压测'}</button><button className="loadtest-stop" type="button" disabled={!running} onClick={() => controller.current?.abort()}>停止</button></div>
        <p className="loadtest-footnote">建议从小并发开始；保持页面前台，浏览器后台限流会影响结果。测试会产生实际服务器负载。</p>
      </form>
      <div className="loadtest-results"><div className="loadtest-metrics">
        <Metric title="完成 QPS" value={display(result?.qps)} unit="req/s" hint="成功与失败请求数 ÷ 实际耗时" primary />
        <Metric title="成功率" value={display(result?.successRate, 2)} unit="%" hint="2xx 且有效 JSON / 完成请求" />
        <Metric title="P95 延迟" value={display(result?.p95Ms)} unit="ms" hint="95% 完成请求的耗时不超过此值" />
        <Metric title="P99 延迟" value={display(result?.p99Ms)} unit="ms" hint="观察尾部慢请求，包含失败样本" />
      </div>
        <section className="loadtest-card loadtest-chart-card"><header><div><h2>吞吐趋势</h2><p>每秒完成请求数 · 首尾时间桶可能不足一秒</p></div><button className="loadtest-export" disabled={!result || running} onClick={download}>导出 JSON ↗</button></header>
          <div className="loadtest-chart"><span className="loadtest-chart-max">{maxBucket > 1 ? maxBucket : '0'} 次/秒</span><svg role="img" aria-label="每秒完成请求数量趋势" viewBox="0 0 760 180" preserveAspectRatio="none"><defs><linearGradient id="loadtest-area" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor="#3ba5ee" stopOpacity=".22" /><stop offset="100%" stopColor="#3ba5ee" stopOpacity="0" /></linearGradient></defs>{[24, 72, 120, 168].map(y => <line key={y} x1="10" x2="750" y1={y} y2={y} stroke="#edf1f6" strokeDasharray="4 5" />)}
            {result && <><polygon points={`10,168 ${chartPoints} 750,168`} fill="url(#loadtest-area)" /><polyline points={chartPoints} fill="none" stroke="#339de5" strokeWidth="2.5" vectorEffect="non-scaling-stroke" /></>}</svg>
            {!result && <div className="loadtest-chart-empty">开始测试后，在这里查看真实请求趋势</div>}</div>
          <div className="loadtest-chart-axis"><span>0s</span><span>{number(elapsed)}s</span></div>
          <div className="loadtest-progress" role="progressbar" aria-label="测试进度" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(progress)}><i style={{ width: `${progress}%` }} /></div>
          <div className="loadtest-run-summary"><span>耗时 <strong>{number(elapsed)}s</strong></span><span>已发起 <strong>{result?.attempted || 0}</strong></span><span>在途 <strong>{result?.inFlight || 0}</strong></span><span>取消 <strong>{result?.cancelled || 0}</strong></span></div>
        </section>
        <div className="loadtest-bottom-grid"><section className="loadtest-card"><h2>请求与延迟</h2><dl className="loadtest-details"><div><dt>完成 / 成功 / 失败</dt><dd>{result?.completed || 0} / <em>{result?.succeeded || 0}</em> / <b>{result?.failed || 0}</b></dd></div><div><dt>成功 QPS</dt><dd>{display(result?.successQps)} req/s</dd></div><div><dt>平均 / P50</dt><dd>{display(result?.averageMs)} / {display(result?.p50Ms)} ms</dd></div><div><dt>最大响应时间</dt><dd>{display(result?.maxMs)} ms</dd></div></dl></section>
          <section className="loadtest-card"><h2>异常分布</h2>{result?.errors.length ? <ul className="loadtest-error-list">{result.errors.map(item => <li key={item.reason}><span>{item.reason}</span><strong>{item.count}</strong></li>)}</ul> : <div className="loadtest-no-errors">{result?.completed ? '✓ 暂无请求错误' : '尚无测试数据'}</div>}<p className="loadtest-footnote">手动停止或到时中断的在途请求单列取消，不计入成功率。401 自动终止。</p></section></div>
        <aside className="loadtest-method"><strong>如何理解这份结果？</strong><p>这是当前账号、当前数据量下的浏览器固定并发测试。耗时包含网络、服务端处理和完整响应读取/解析，不等于服务器极限 QPS；成功率不包含业务数据正确性断言。WS 的在线人数、消息吞吐量、确认与实收需使用独立 WS 压测工具。CPU、内存和数据库负载需在服务器另行观测。</p></aside>
      </div></div></div>
  </main>;
}

function Metric({ title, value, unit, hint, primary = false }: { title: string; value: string; unit: string; hint: string; primary?: boolean }) {
  return <section className={`loadtest-metric loadtest-card ${primary ? 'is-primary' : ''}`}><h2>{title}</h2><div>{value}<span>{unit}</span></div><p>{hint}</p></section>;
}
