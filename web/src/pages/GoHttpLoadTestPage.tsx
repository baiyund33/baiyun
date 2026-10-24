import { useEffect, useRef, useState } from 'react';
import { wsControl, WsLatency } from '../api/wsLoadtest';
import { DEFAULT_HTTP_ACCOUNT_TEXT, parseHTTPAccounts } from '../lib/httpBenchAccounts';
import './LoadTestPage.css';
import './WsLoadTestPage.css';
import './GoHttpLoadTestPage.css';

interface Settings { server: string; path: string; levels: number[]; durationSeconds: number; maxRequests: number; timeoutMs: number; accountMode?: 'single' | 'multi'; accountCount?: number }
interface Stage {
  concurrency: number; startedAt: string; state: string; attempted: number; completed: number; succeeded: number;
  cancelled: number; inFlight: number; elapsedSeconds: number; qps: number; successRate: number;
  latency: WsLatency; connectionWait: WsLatency; dns: WsLatency; tcp: WsLatency; tls: WsLatency; firstByte: WsLatency;
  reusedConnections: number; errors: Record<string, number>; protocols: Record<string, number>;
  accountsUsed?: number; accountsCompleted?: number;
}
interface State { running: boolean; runId: string; stage: string; error: string; settings?: Settings; results: Stage[] | null; current?: Stage;
  accountModes?: string[]; login?: { total: number; completed: number; succeeded: number; failed: number; cancelled: number } }
const targets = [
  ['好友列表 · 社交服务', '/api/social/friends?page=1&pageSize=20'],
  ['群聊列表 · 社交服务', '/api/social/groups?limit=20'],
  ['最近会话 · 消息服务', '/api/im/conversations?limit=20'],
  ['单聊历史 · 消息服务', 'history'],
];
const num = (value?: number) => value === undefined ? '—' : value.toLocaleString('zh-CN', { maximumFractionDigits: 2 });
const latency = (value?: WsLatency) => value?.samples ? num(value.p95Ms) : '—';

export function GoHttpLoadTestPage() {
  const [server, setServer] = useState('https://im.heiyao.icu');
  const [target, setTarget] = useState(targets[0][1]);
  const [friendId, setFriendId] = useState('');
  const [levels, setLevels] = useState('1,5,10,20,50');
  const [duration, setDuration] = useState(30);
  const [maxRequests, setMaxRequests] = useState(20000);
  const [timeout, setTimeoutMs] = useState(5000);
  const [phone, setPhone] = useState('');
  const [password, setPassword] = useState('');
  const [accountMode, setAccountMode] = useState<'single' | 'multi'>('single');
  const [accountText, setAccountText] = useState(DEFAULT_HTTP_ACCOUNT_TEXT);
  const [importBusy, setImportBusy] = useState(false);
  const [notes, setNotes] = useState('');
  const [state, setState] = useState<State>();
  const [connected, setConnected] = useState(false);
  const [engineError, setEngineError] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [reconnect, setReconnect] = useState(0);
  const key = useRef('');
  const mutation = useRef(false);
  const version = useRef(0);
  const owned = useRef('');
  const active = useRef<State>();
  useEffect(() => {
    let disposed = false;
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      const observedVersion = version.current;
      try {
        if (!key.current) key.current = (await wsControl<{ key: string }>('session')).key;
        const value = await wsControl<State>('http/status', key.current);
        if (disposed) return;
        if (typeof value.running !== 'boolean') throw Error('请更新Go压测引擎后重试');
        if (!mutation.current && observedVersion === version.current) { setState(value); active.current = value; }
        setConnected(true); setEngineError('');
      } catch (reason) {
        if (!disposed) { setConnected(false); setEngineError(reason instanceof Error ? reason.message : '读取引擎失败'); key.current = ''; }
      } finally { if (!disposed) timer = setTimeout(() => void poll(), 1000); }
    }
    void poll();
    return () => { disposed = true; clearTimeout(timer); };
  }, [reconnect]);
  useEffect(() => {
    const stop = () => {
      if (!owned.current || !active.current?.running || owned.current !== active.current.runId) return;
      void fetch('/ws-loadtest-control/http/stop', { method: 'POST', keepalive: true,
        headers: { 'Content-Type': 'application/json', 'X-Loadtest-Key': key.current }, body: JSON.stringify({ runId: owned.current }) }).catch(() => {});
    };
    window.addEventListener('pagehide', stop);
    return () => { window.removeEventListener('pagehide', stop); stop(); };
  }, []);
  const running = Boolean(state?.running);
  const locked = running || busy || importBusy;
  const supportsMulti = state?.accountModes?.includes('multi') === true;
  let accountCount = 0, accountError = '';
  try { accountCount = parseHTTPAccounts(accountText).length; }
  catch (reason) { accountError = reason instanceof Error ? reason.message : '账号格式无效'; }
  const startBlockedReason = !connected ? (engineError || '正在检查本机引擎连接…')
    : accountMode === 'multi' && !supportsMulti ? '19090端口仍是旧版Go引擎，不支持多账号。请先退出旧引擎，再运行下方命令，随后点击“重新连接”。'
    : accountMode === 'multi' && accountError ? accountError
    : accountMode === 'multi' && accountCount < 2 ? '多账号模式至少需要2个不同的账号。'
    : '';
  async function importAccounts(file?: File) {
    if (!file || locked) return;
    setImportBusy(true); setError('');
    try {
      if (file.size > 1024 * 1024) throw Error('账号文件不能超过1MB');
      const phones = parseHTTPAccounts(await file.text());
      setAccountText(phones.join('\n'));
    } catch (reason) { setError(reason instanceof Error ? reason.message : '读取账号文件失败'); }
    finally { setImportBusy(false); }
  }
  async function start() {
    if (locked || mutation.current) return;
    mutation.current = true; version.current++; setBusy(true); setError('');
    try {
      const accounts = accountMode === 'multi' ? parseHTTPAccounts(accountText) : [];
      if (accountMode === 'multi' && !supportsMulti) throw Error('当前Go引擎不支持多账号，请更新并重启引擎后重新连接');
      if (accountMode === 'multi' && accounts.length < 2) throw Error('请提供至少2个不同的已有账号');
      if (accountMode === 'multi' && target === 'history') throw Error('多账号请使用好友列表、群列表或最近会话接口');
      const settings: Settings = { server, path: target === 'history' ? `/api/im/messages/${friendId}?limit=20` : target,
        levels: levels.split(/[,，\s]+/).filter(Boolean).map(Number), durationSeconds: duration, maxRequests, timeoutMs: timeout,
        ...(supportsMulti ? { accountMode, accountCount: accountMode === 'multi' ? accounts.length : 1 } : {}) };
      const result = await wsControl<{ runId: string }>('http/start', key.current, { ...settings, phone: accountMode === 'single' ? phone : '', password,
        ...(accountMode === 'multi' ? { accounts } : {}) });
      owned.current = result.runId;
      const next: State = { running: true, runId: result.runId, stage: 'logging_in', error: '', settings, results: [], accountModes: state?.accountModes };
      active.current = next; setState(next); setPassword(''); setNotes('');
    } catch (reason) { setError(reason instanceof Error ? reason.message : '启动失败'); }
    finally { mutation.current = false; setBusy(false); }
  }
  async function stop() {
    if (!state || mutation.current) return;
    mutation.current = true; version.current++; setBusy(true);
    try { await wsControl('http/stop', key.current, { runId: state.runId }); }
    catch (reason) { setError(reason instanceof Error ? reason.message : '停止失败'); }
    finally { mutation.current = false; setBusy(false); }
  }
  function download() {
    if (!state) return;
    const report = { model: 'go-http-direct-closed-loop', exportedAt: new Date().toISOString(), ...state,
      serverTelemetry: { collectedAutomatically: false, notes, description: '手动填写，非压测引擎测量；不得填写密码或令牌' } };
    const url = URL.createObjectURL(new Blob([JSON.stringify(report, null, 2)], { type: 'application/json' }));
    const a = document.createElement('a'); a.href = url; a.download = `baiyun-http-${state.runId}.json`; a.click(); setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  const results = state?.results || [];
  const rows = [...results, ...(state?.current ? [state.current] : [])];
  const current = state?.current || results[results.length - 1];
  const stageName = ({ logging_in: '登录测试账号', running: '逐档测试中', completed: '测试结束', stopped: '已停止', failed: '启动失败', unauthorized: '登录失效' } as Record<string, string>)[state?.stage || ''] || '准备就绪';
  return <main className="loadtest-page go-http-page"><header className="loadtest-header"><a href="/" className="loadtest-brand">☁ 白云 <span>实验室</span></a><nav><a href="/loadtest/messages">突发消息压测</a><a href="/loadtest/ws">WS 压测</a><a href="/loadtest/browser">浏览器对照测试</a><a href="/">返回聊天</a></nav></header>
    <div className="loadtest-container"><section className="loadtest-intro"><div><p className="loadtest-eyebrow">HTTP · GO DIRECT</p><h1>绕过排队，看清吞吐。</h1><p>Go 直接请求服务器域名；页面只配置和读取结果，业务流量不经过浏览器或 Vite。</p></div><span className="loadtest-state">{stageName}</span></section>
      <div className={`ws-engine ${connected ? 'is-connected' : ''}`}><div><strong>{connected ? '● 本机 Go 引擎已就绪' : '○ 引擎尚未就绪'}</strong><p>{engineError || '直接连接目标服务器 · 每档独立统计 · 与WS任务互斥'}</p>{!connected && <code>go run ./tools/ws-loadtest -mode dashboard</code>}</div><button type="button" className="loadtest-export" disabled={busy} onClick={() => { key.current = ''; version.current++; setReconnect(n => n + 1); }}>重新连接</button></div>
      <div className="loadtest-layout"><form className="loadtest-config loadtest-card" onSubmit={e => { e.preventDefault(); void start(); }}><div className="loadtest-card-title"><span className="loadtest-step">01</span><div><h2>配置测试</h2><p>只读 GET · Go 直连 · 逐档并发</p></div></div>
        <label>服务器站点<input value={server} onChange={e => setServer(e.target.value)} disabled={locked} required /></label>
        <div className="http-account-mode" role="group" aria-label="账号模式">
          <button type="button" className={accountMode === 'single' ? 'is-active' : ''} aria-pressed={accountMode === 'single'} disabled={locked} onClick={() => setAccountMode('single')}>单账号<span>热缓存对照</span></button>
          <button type="button" className={accountMode === 'multi' ? 'is-active' : ''} aria-pressed={accountMode === 'multi'} disabled={locked} onClick={() => { setAccountMode('multi'); if (target === 'history') setTarget(targets[0][1]); }}>多账号<span>独立身份轮询</span></button>
        </div>
        <label>测试接口<select value={target} onChange={e => setTarget(e.target.value)} disabled={locked}>{targets.filter(([, path]) => accountMode !== 'multi' || path !== 'history').map(([name, path]) => <option key={path} value={path}>{name}</option>)}</select></label>
        {target === 'history' && <label>好友 ID<input value={friendId} onChange={e => setFriendId(e.target.value)} disabled={locked} required inputMode="numeric" /></label>}
        <label>并发档位（递增，逗号分隔）<input value={levels} onChange={e => setLevels(e.target.value)} disabled={locked} required /></label>
        <div className="loadtest-field-grid"><label>每档时长 / 秒<input type="number" min="1" max="120" value={duration} onChange={e => setDuration(Number(e.target.value))} disabled={locked} required /></label><label>每档请求上限<input type="number" min="1" max="200000" value={maxRequests} onChange={e => setMaxRequests(Number(e.target.value))} disabled={locked} required /></label><label>单次超时 / ms<input type="number" min="100" max="30000" value={timeout} onChange={e => setTimeoutMs(Number(e.target.value))} disabled={locked} required /></label></div>
        {accountMode === 'single' ? <label>服务器测试账号<input value={phone} onChange={e => setPhone(e.target.value)} disabled={locked} autoComplete="off" required /></label> : <section className="http-account-pool">
          <div className="http-account-pool-title"><strong>已有账号池 <span>{accountCount} 个</span></strong><label className={`http-account-import ${locked ? 'is-disabled' : ''}`}>导入清单<input type="file" accept=".json,.txt" disabled={locked} aria-label="导入多账号清单" onChange={e => { const file = e.target.files?.[0]; e.target.value = ''; void importAccounts(file); }} /></label></div>
          <label htmlFor="http-account-list">账号列表（每行一个，也可用逗号分隔）</label>
          <textarea id="http-account-list" value={accountText} onChange={e => setAccountText(e.target.value)} disabled={locked} rows={6} required placeholder={'wsbench0001\nwsbench0002\nwsbench0003'} spellCheck={false} />
          <div className="http-account-default"><span>默认 wsbench0001–wsbench0100</span><button type="button" disabled={locked} onClick={() => setAccountText(DEFAULT_HTTP_ACCOUNT_TEXT)}>恢复默认100账号</button></div>
          <p>支持导入WS压测生成的账号JSON清单；只读取phone字段。所有账号须已存在且使用下方统一密码，不会自动注册或创建好友。</p>
          {accountError && <p className="http-account-warning" role="alert">{accountError}</p>}
          {!supportsMulti && connected && <p className="http-account-warning" role="alert">当前引擎版本不支持多账号，请更新并重启Go引擎后重新连接。</p>}
          {accountCount > maxRequests && <p className="http-account-warning">每档请求上限小于账号数，本轮无法覆盖全部账号。</p>}
        </section>}
        <label>{accountMode === 'multi' ? '账号池统一密码' : '密码'}<input type="password" value={password} onChange={e => setPassword(e.target.value)} disabled={locked} autoComplete="off" required /></label>
        <p className="loadtest-footnote">{accountMode === 'multi' ? '每个账号登录一次，全部成功才开始；整档总并发按请求轮询账号，不乘以账号数量。' : '账号只登录一次。'}登录不计入查询压测；账号清单、密码和JWT不写入报告。只查询，不创建账号或发送消息。最多8档，每档并发至10000。</p>
        {(error || state?.error) && <p className="loadtest-error" role="alert">{error || state?.error}</p>}
        <div className="go-http-actions">{startBlockedReason && <div className="go-http-start-hint" role="status">暂不能开始：{startBlockedReason}{(!connected || (accountMode === 'multi' && !supportsMulti)) && <code className="http-engine-command">go run ./tools/ws-loadtest -mode dashboard</code>}</div>}<div className="loadtest-controls"><button className="loadtest-start" disabled={locked || !!startBlockedReason}>{busy ? '正在处理…' : running ? '● 压测进行中' : '▶ 开始逐档压测'}</button><button type="button" className="loadtest-stop" disabled={!running || busy} onClick={() => void stop()}>停止</button></div></div>
      </form><div className="loadtest-results"><div className="loadtest-metrics">{[['当前档 QPS', num(current?.qps), 'req/s'], ['成功率', current?.completed ? num(current.successRate) : '—', '%'], ['P95', latency(current?.latency), 'ms'], ['P99', current?.latency.samples ? num(current.latency.p99Ms) : '—', 'ms']].map(([title, value, unit]) => <section key={title} className="loadtest-card loadtest-metric"><h2>{title}</h2><div>{value}<span>{unit}</span></div></section>)}</div>
        <section className="loadtest-card ws-disconnects"><header><h2>并发档位对照</h2><button className="loadtest-export" disabled={!state?.runId || running || busy} onClick={download}>导出 JSON ↗</button></header><p>固定总并发闭环；每档单独计时、预算和连接池。到时取消的在途请求单列；任一账号401终止后续档位。</p>
          {state?.settings && <div className="http-account-summary"><span>{state.settings.accountMode === 'multi' ? '多账号轮询' : '单账号对照'}</span><strong>{state.settings.accountCount || 1} 个身份</strong><p>{state.login ? `登录完成 ${state.login.completed}/${state.login.total} · 成功 ${state.login.succeeded} · 失败 ${state.login.failed} · 取消 ${state.login.cancelled}` : '登录进度等待引擎返回'}</p></div>}
          <div className="ws-disconnect-table"><table><thead><tr>{['总并发', '状态 / 耗时', 'QPS', '成功率', 'P95 / P99 ms', '完成 / 失败 / 取消', '账号覆盖¹', '协议'].map(x => <th key={x}>{x}</th>)}</tr></thead><tbody>{rows.map((s, i) => <tr key={i}><td>{s.concurrency}</td><td>{s.state}<br />{num(s.elapsedSeconds)}s</td><td>{num(s.qps)}</td><td>{s.completed ? `${num(s.successRate)}%` : '—'}</td><td>{s.latency.samples ? `${num(s.latency.p95Ms)} / ${num(s.latency.p99Ms)}` : '—'}</td><td>{s.completed} / {s.completed - s.succeeded} / {s.cancelled}</td><td>{s.accountsUsed === undefined ? '旧报告无统计' : `${s.accountsUsed} / ${s.accountsCompleted} / ${state?.settings?.accountCount || 1}`}</td><td>{Object.entries(s.protocols).map(([p, n]) => `${p}: ${n}`).join(', ')}</td></tr>)}</tbody></table></div>
          <p className="loadtest-footnote">¹ 已发起账号数 / 有完成响应的账号数 / 账号池总数。完成包含失败响应，不等于全部账号业务成功；单次请求取消仍计入已发起覆盖。</p>
          {!rows.length && <div className="go-http-empty"><span>▥</span><strong>等待第一组测试结果</strong><p>配置左侧参数并开始，逐档对比吞吐与延迟。</p></div>}</section>
        <div className="loadtest-bottom-grid"><section className="loadtest-card"><h2>当前档客户端耗时 P95</h2><dl className="loadtest-details">{[['获取连接（含建连）', latency(current?.connectionWait)], ['DNS（有新解析时）', latency(current?.dns)], ['TCP（有新建连时）', latency(current?.tcp)], ['TLS（有握手时）', latency(current?.tls)], ['写完请求至首字节', latency(current?.firstByte)]].map(([title, value]) => <div key={title}><dt>{title}</dt><dd>{value} ms</dd></div>)}</dl><p className="loadtest-footnote">各项有重叠、样本数量不同，不可相加。首字节包含网络和服务处理，不等于纯后端耗时。总耗时含完整响应读取和JSON校验。</p></section>
          <section className="loadtest-card"><h2>当前档异常分布</h2>{Object.keys(current?.errors || {}).length ? <ul className="loadtest-error-list">{Object.entries(current?.errors || {}).map(([reason, count]) => <li key={reason}><span>{reason}</span><strong>{count}</strong></li>)}</ul> : <div className="go-http-empty"><span>✓</span><strong>{current ? '当前没有请求错误' : '尚无测试数据'}</strong><p>超时、网络错误和HTTP错误会分别统计。</p></div>}<p className="loadtest-footnote">在途 {current?.inFlight || 0} · 已发起 {current?.attempted || 0} · 耗时 {current ? num(current.elapsedSeconds) : '—'} 秒 · 复用连接 {current?.reusedConnections || 0}</p></section></div>
        <section className="loadtest-card ws-disconnects"><h2>服务器观测记录（手动）</h2><p>本工具不自动采集服务器CPU、内存、MySQL连接/慢查询或API/RPC耗时。按每档 startedAt 对照日志，在这里记录，随页面JSON导出；不要填写凭据。</p><textarea rows={5} value={notes} onChange={e => setNotes(e.target.value)} placeholder="并发10：CPU…；内存…；MySQL连接…；Nginx/API/RPC耗时…" /><p>在服务器另开终端：<code>docker stats</code>。其他只读采集步骤见开发文档。</p></section>
        <aside className="loadtest-method"><strong>结果边界</strong><p>单账号用于热缓存对照；多账号轮询独立登录身份，但不保证数据量相同或缓存均为冷态，空好友账号不能与已有好友的数据混同。并发数是整档总并发，不是账号数，也不是账号数乘并发。验证2xx与有效JSON，不逐字段校验业务语义，不代表消息吞吐或所有用户分布。每档使用冷连接池、不自动预热；缓存可跨档变热。观察压测机CPU和网络。</p></aside>
      </div></div></div></main>;
}
