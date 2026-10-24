import { useEffect, useRef, useState } from 'react';
import { wsControl, WsLatency, WsSettings, WsStart, WsState } from '../api/wsLoadtest';
import './LoadTestPage.css';
import './WsLoadTestPage.css';
import { SetupDiagnostics } from '../components/SetupDiagnostics';

const defaults: WsSettings = { server: 'https://im.heiyao.icu', mode: 'all', users: 10, targetId: 0,
  prefix: 'wsbench', durationSeconds: 30, intervalMs: 1000, rampMs: 100, timeoutMs: 10000, drainSeconds: 10, connectionsOnly: false,
  loginConcurrency: 10, connectConcurrency: 20 };
const stages: Record<string, string> = { idle: '准备就绪', preparing: '正在准备', connecting: '登录与建立连接',
  running: '正在发送消息', logging_in: '登录测试账号', holding: '保持在线连接', draining: '等待在途确认与实收', stopping: '正在停止', stopped: '已停止', failed: '任务失败', completed: '任务结束' };
const format = (value: number, digits = 1) => value.toLocaleString('zh-CN', { maximumFractionDigits: digits });

export function WsLoadTestPage() {
  const [settings, setSettings] = useState<WsSettings>(defaults);
  const [topology, setTopology] = useState<'pairs' | 'hub'>('pairs');
  const [password, setPassword] = useState('');
  const [targetPhone, setTargetPhone] = useState('');
  const [targetPassword, setTargetPassword] = useState('');
  const [confirmData, setConfirmData] = useState(false);
  const [state, setState] = useState<WsState | null>(null);
  const [connected, setConnected] = useState(false);
  const [error, setError] = useState('');
  const [engineError, setEngineError] = useState('');
  const [busy, setBusy] = useState(false);
  const [reconnect, setReconnect] = useState(0);
  const [series, setSeries] = useState<{ second: number; rate: number }[]>([]);
  const key = useRef('');
  const active = useRef<WsState | null>(null);
  const connectionVersion = useRef(0);
  const mutation = useRef(false);
  useEffect(() => {
    let disposed = false; let timer: ReturnType<typeof setTimeout>;
    const version = ++connectionVersion.current;
    async function poll() {
      try {
        if (!key.current) {
          const session = await wsControl<{ key: string }>('session');
          if (disposed) return;
          if (!session.key) throw Error('控制服务握手响应无效');
          key.current = session.key;
        }
        const next = await wsControl<WsState>('status', key.current);
        if (disposed || version !== connectionVersion.current) return;
        if (typeof next.running !== 'boolean' || typeof next.stage !== 'string') throw Error('控制服务状态格式无效');
        // 开始/停止请求在途时不使用旧状态覆盖新的任务状态。
        if (!mutation.current) {
          const previous = active.current; active.current = next; setState(next);
          if (next.runId !== previous?.runId) setSeries([]);
          if (next.report && (next.report.topology === 'connections' || next.report.sendWindowSeconds > 0) &&
            (next.runId !== previous?.runId || next.report.elapsedSeconds !== previous?.report?.elapsedSeconds)) {
            const point = next.report.topology === 'connections'
              ? { second: next.report.elapsedSeconds, rate: next.report.activeConnections }
              : { second: next.report.sendWindowSeconds, rate: next.report.actualWritesPerSecond };
            setSeries(values => next.runId !== previous?.runId ? [point] : [...values.slice(-599), point]);
          }
        }
        setConnected(true); setEngineError('');
      } catch (reason) {
        if (!disposed) { setConnected(false); setEngineError(reason instanceof Error ? reason.message : '读取引擎状态失败'); }
      } finally { if (!disposed) timer = setTimeout(() => void poll(), 1000); }
    }
    void poll();
    return () => { disposed = true; clearTimeout(timer); };
  }, [reconnect]);
  useEffect(() => {
    // 离开工具页尽力停止本页控制的任务；服务仍有30分钟最终上限。
    const stopOnLeave = () => {
      if (!active.current?.running || !key.current) return;
      void fetch('/ws-loadtest-control/stop', { method: 'POST', keepalive: true,
        headers: { 'Content-Type': 'application/json', 'X-Loadtest-Key': key.current },
        body: JSON.stringify({ runId: active.current.runId }) }).catch(() => {});
    };
    window.addEventListener('pagehide', stopOnLeave);
    return () => { window.removeEventListener('pagehide', stopOnLeave); stopOnLeave(); };
  }, []);
  const running = Boolean(state?.running);
  const locked = running || busy;
  const setupSupported = state?.setupConcurrencySupported === true;
  function setNumber(field: keyof WsSettings, value: string) { setSettings(current => ({ ...current, [field]: Number(value) })); }
  async function start() {
    if (locked || mutation.current) return;
    setBusy(true); mutation.current = true; setError('');
    try {
      if (settings.connectionsOnly && !setupSupported) throw Error('当前引擎不支持并发建连，请更新并重启Go引擎后重新连接');
      const request: WsStart = { ...settings, targetId: !settings.connectionsOnly && topology === 'hub' ? settings.targetId : 0,
        password, targetPhone: !settings.connectionsOnly && topology === 'hub' ? targetPhone : '', targetPassword: !settings.connectionsOnly && topology === 'hub' ? targetPassword : '', confirmData };
      if (!settings.connectionsOnly) { delete request.loginConcurrency; delete request.connectConcurrency; }
      const response = await wsControl<{ runId: string }>('start', key.current, request);
      // 只保留公开配置，不能将口令跟随JSON导出。
      const next: WsState = { running: true, runId: response.runId, stage: 'preparing', done: 0, total: 0, error: '', settings: { ...settings, targetId: request.targetId }, setupConcurrencySupported: setupSupported, setupDiagnosticsSupported: state?.setupDiagnosticsSupported };
      active.current = next; setState(next); setSeries([]);
      setPassword(''); setTargetPassword('');
    } catch (reason) { setError(reason instanceof Error ? reason.message : '开始失败'); }
    finally { mutation.current = false; setBusy(false); }
  }
  async function stop() {
    if (!state || mutation.current) return;
    setBusy(true); mutation.current = true;
    try {
      await wsControl('stop', key.current, { runId: state.runId });
      const next = { ...state, stage: 'stopping' }; active.current = next; setState(next);
    } catch (reason) { setError(reason instanceof Error ? reason.message : '停止失败'); }
    finally { mutation.current = false; setBusy(false); }
  }
  function download() {
    if (!state?.report) return;
    const url = URL.createObjectURL(new Blob([JSON.stringify({ settings: state.settings, report: state.report }, null, 2)], { type: 'application/json' }));
    const link = document.createElement('a'); link.href = url; link.download = `baiyun-ws-${state.runId}.json`; link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  const setupValue = (value?: number) => value === undefined ? "—" : format(value, 2);
  const report = state?.report;
  const connectionReport = report ? report.topology === 'connections' : (state?.running ? state.settings?.connectionsOnly : settings.connectionsOnly);
  const handshakeRate = report?.connectionAttempts ? report.connected / report.connectionAttempts * 100 : 0;
  const rate = report?.written ? (report.received / report.written * 100) : 0;
  const maximum = Math.max(1, ...series.map(point => point.rate));
  const maxSeconds = Math.max(1, ...series.map(point => point.second));
  const points = series.map(point => `${10 + point.second / maxSeconds * 740},${168 - point.rate / maximum * 144}`).join(' ');
  const expected = state?.settings ? state.settings.users + (state.settings.targetId ? 1 : 0) : settings.users + (!settings.connectionsOnly && topology === 'hub' ? 1 : 0);
  const stage = state ? stages[state.stage] || state.stage : '等待连接引擎';
  const shown = (value: number | undefined) => report ? format(value || 0) : '—';
  const latency = (summary: WsLatency | undefined, field: 'p50Ms' | 'p95Ms' | 'p99Ms' | 'maxMs') => summary?.samples ? format(summary[field]) : '—';
  return <main className="loadtest-page ws-loadtest-page">
    <header className="loadtest-header"><a className="loadtest-brand" href="/loadtest">☁ 白云 <span>实验室</span></a><nav><a href="/loadtest/messages">突发消息压测</a><a href="/loadtest">HTTP QPS</a><span>WebSocket 在线 / 消息压测</span><a href="/">返回聊天 ↗</a></nav></header>
    <div className="loadtest-container"><section className="loadtest-intro"><div><p className="loadtest-eyebrow">REAL USERS · REAL DELIVERY</p><h1>{settings.connectionsOnly ? '让每条连接，稳定在线。' : '从发出，到真正收到。'}</h1><p>本机 Go 引擎连接服务器，前端实时观察在线容量与消息收发指标。</p></div><span className={`loadtest-state ${running ? 'is-running' : ''}`} role="status"><i />{stage}</span></section>
      <section className={`ws-engine ${connected ? 'is-connected' : ''}`}><div><strong>{connected ? '✓ 本机压测引擎已连接' : '先启动本机 Go 压测引擎'}</strong><p>在项目根目录执行；工具仅监听 127.0.0.1:19090，不需要部署到服务器。</p><code>go run ./tools/ws-loadtest -mode dashboard</code></div><button className="loadtest-export" onClick={() => { key.current = ''; setReconnect(value => value + 1); }}>重新连接</button></section>
      <div className="loadtest-layout"><form className="loadtest-config loadtest-card" onSubmit={event => { event.preventDefault(); void start(); }}>
        <div className="loadtest-card-title"><span className="loadtest-step">WS</span><div><h2>独立账号与连接</h2><p>在线连接容量 / 消息收发</p></div></div>
        <label htmlFor="ws-test-kind">压测类型</label><select id="ws-test-kind" disabled={locked} value={settings.connectionsOnly ? 'connections' : 'messages'} onChange={event => setSettings(current => ({ ...current, connectionsOnly: event.target.value === 'connections', rampMs: event.target.value === 'connections' ? 5 : 100 }))}><option value="messages">消息收发压测</option><option value="connections">仅在线连接压测（不发消息）</option></select>
        <label htmlFor="ws-server">服务器站点</label><input id="ws-server" type="url" required disabled={locked} value={settings.server} onChange={event => setSettings(current => ({ ...current, server: event.target.value }))} />
        {!settings.connectionsOnly && <><label htmlFor="ws-topology">发送场景</label><select id="ws-topology" value={topology} disabled={locked} onChange={event => setTopology(event.target.value as 'pairs' | 'hub')}><option value="pairs">两两配对互发</option><option value="hub">全部发给一个已有用户</option></select></>}
        <label htmlFor="ws-mode">执行模式</label><select id="ws-mode" disabled={locked} value={settings.mode} onChange={event => setSettings(current => ({ ...current, mode: event.target.value as WsSettings['mode'] }))}><option value="all">{settings.connectionsOnly ? '准备账号，再建连保持' : '准备账号/好友，再压测'}</option><option value="prepare">{settings.connectionsOnly ? '仅准备账号' : '仅准备账号与好友'}</option><option value="run">复用已有清单，只压测</option></select>
        <div className="loadtest-field-grid"><label>{settings.connectionsOnly ? '在线用户数' : '发送用户数'}<input type="number" min={!settings.connectionsOnly && topology === 'pairs' ? 2 : 1} max="10000" step={!settings.connectionsOnly && topology === 'pairs' ? 2 : 1} required disabled={locked} value={settings.users} onChange={event => setNumber('users', event.target.value)} /><small>{settings.connectionsOnly ? '每账号一条连接，无需好友' : '配对需偶数，集中模式另加接收者'}</small></label><label>{settings.connectionsOnly ? '保持在线 / 秒' : '发送时长 / 秒'}<input type="number" min="1" max="600" required disabled={locked} value={settings.durationSeconds} onChange={event => setNumber('durationSeconds', event.target.value)} /><small>全部建连尝试结束后计时</small></label>
          {settings.connectionsOnly && <><label>登录并发<input type="number" min="1" max="100" required disabled={locked} value={settings.loginConcurrency ?? 10} onChange={event => setNumber('loginConcurrency', event.target.value)} /><small>最多同时登录多少账号</small></label><label>建连并发<input type="number" min="1" max="200" required disabled={locked} value={settings.connectConcurrency ?? 20} onChange={event => setNumber('connectConcurrency', event.target.value)} /><small>最多同时进行多少个WS握手</small></label></>}
          {!settings.connectionsOnly && <label>每人发送间隔 / ms<input type="number" min="100" max="60000" required disabled={locked} value={settings.intervalMs} onChange={event => setNumber('intervalMs', event.target.value)} /></label>}<label>{settings.connectionsOnly ? '全局建连发起间隔 / ms' : '建连间隔 / ms'}<input type="number" min="0" max="1000" required disabled={locked} value={settings.rampMs} onChange={event => setNumber('rampMs', event.target.value)} />{settings.connectionsOnly && <small>5ms约限制为每秒最多200次发起；0表示仅受并发上限约束</small>}</label>
          <label>{settings.connectionsOnly ? '登录/握手超时 / ms' : '确认超时 / ms'}<input type="number" min="500" max="30000" required disabled={locked} value={settings.timeoutMs} onChange={event => setNumber('timeoutMs', event.target.value)} /></label>{!settings.connectionsOnly && <label>尾部等待 / 秒<input type="number" min="0" max="30" required disabled={locked} value={settings.drainSeconds} onChange={event => setNumber('drainSeconds', event.target.value)} /></label>}</div>
        <label className="ws-secret-label" htmlFor="ws-prefix">测试账号前缀</label><input id="ws-prefix" pattern="[A-Za-z0-9_]{1,16}" maxLength={16} required disabled={locked} value={settings.prefix} onChange={event => setSettings(current => ({ ...current, prefix: event.target.value }))} />
        <label htmlFor="ws-password">该批测试账号的统一密码</label><input id="ws-password" type="password" autoComplete="off" required disabled={locked} value={password} onChange={event => setPassword(event.target.value)} placeholder="重复使用这批账号时密码需相同" />
        {!settings.connectionsOnly && topology === 'hub' && <div className="ws-target-fields"><label>已有目标用户 ID<input type="number" min="1" required disabled={locked} value={settings.targetId || ''} onChange={event => setNumber('targetId', event.target.value)} /></label><label>目标用户登录账号<input required disabled={locked} value={targetPhone} onChange={event => setTargetPhone(event.target.value)} /></label><label>目标用户密码<input type="password" autoComplete="off" required disabled={locked} value={targetPassword} onChange={event => setTargetPassword(event.target.value)} /></label></div>}
        <p className="loadtest-scope">{settings.connectionsOnly ? <>预期 <strong>{settings.users} 条独立连接</strong>，登录并发{settings.loginConcurrency ?? 10}、握手并发{settings.connectConcurrency ?? 20}，仍受全局间隔限制。全部尝试结束后保持在线并响应心跳；不创建好友、不发送消息。已有清单选“只压测”，注册准备仍按原串行流程。</> : <>预期 <strong>{settings.users + (topology === 'hub' ? 1 : 0)} 条连接</strong>，目标 <strong>{format(settings.users * 1000 / Math.max(1, settings.intervalMs))} 消息/秒</strong>。每条发送连接最多等待一条确认，实际速率可能低于目标。</>}</p>
        <label className="ws-confirm"><input type="checkbox" checked={confirmData} disabled={locked} onChange={event => setConfirmData(event.target.checked)} />{settings.connectionsOnly ? '我确认占用真实服务器连接资源；准备模式会创建/复用账号，不建好友、不写聊天消息。' : '我确认在该站点写入测试数据；准备模式会创建/复用账号和好友，发送模式会保存真实消息，不自动清理。'}</label>
        {settings.connectionsOnly && connected && !setupSupported && <p className="loadtest-error" role="alert">当前旧引擎不支持并发登录/握手；请退出旧引擎，运行 go run ./tools/ws-loadtest -mode dashboard 后重新连接。</p>}
        <div className="loadtest-controls"><button className="loadtest-start" disabled={locked || !connected || !confirmData || (settings.connectionsOnly && !setupSupported)} type="submit">{running ? '● 正在执行' : '▶ 开始 WS 压测'}</button><button className="loadtest-stop" type="button" disabled={!running || busy} onClick={() => void stop()}>停止</button></div>
        <p className="loadtest-footnote">密码仅用于本轮内存登录，不写入清单或报告。相同前缀复用账号，不同服务器清单隔离。</p>
      </form><div className="loadtest-results">
        {(error || engineError || state?.error) && <p className="loadtest-error" role="alert">{error || engineError || state?.error}</p>}
        {connectionReport ? <div className="loadtest-metrics"><Card title={state?.running ? '当前在线' : '结束前在线'} value={shown(state?.running ? report?.activeConnections : report?.onlineAtEnd)} unit="连接" hint="结束后工具自动释放连接，不计作异常断线" primary /><Card title="握手成功率" value={report?.connectionAttempts ? format(handshakeRate, 2) : '—'} unit="%" hint="成功握手 / 实际握手尝试，登录失败另计" /><Card title="握手 P95" value={latency(report?.handshakeLatency, 'p95Ms')} unit="ms" hint="含成功和失败握手，不含账号登录耗时" /><Card title="在线峰值" value={shown(report?.peakConnections)} unit="连接" hint="同一时刻实际存活连接的最高值" /></div> : <div className="loadtest-metrics"><Card title="写入吞吐" value={shown(report?.actualWritesPerSecond)} unit="条/秒" hint="实际WS写入数 / 发送窗口" primary /><Card title="消息实收率" value={report?.written ? format(rate, 2) : '—'} unit="%" hint="工具接收端实收 / 写入，运行中未收齐不等于丢失" /><Card title="实收 P95" value={latency(report?.receiveLatency, 'p95Ms')} unit="ms" hint="发送至接收工具读取的端到端延迟" /><Card title="实收 P99" value={latency(report?.receiveLatency, 'p99Ms')} unit="ms" hint="包括网络、权限、保存和推送" /></div>}
        <section className="loadtest-card loadtest-chart-card"><header><div><h2>{connectionReport ? '在线连接趋势' : '累计平均消息吞吐'}</h2><p>{connectionReport ? 'Go 引擎每秒采样当前在线数，结束时主动清理为0' : 'Go 引擎每秒快照；连接准备时间不计入发送速率'}</p></div><button className="loadtest-export" disabled={!report || running} onClick={download}>导出 JSON ↗</button></header>
          <div className="loadtest-chart"><span className="loadtest-chart-max">{format(maximum)} {connectionReport ? '连接' : '条/秒'}</span><svg role="img" aria-label={connectionReport ? '当前在线连接数量趋势' : '累计平均消息写入吞吐趋势'} viewBox="0 0 760 180" preserveAspectRatio="none">{[24, 72, 120, 168].map(y => <line key={y} x1="10" x2="750" y1={y} y2={y} stroke="#edf1f6" strokeDasharray="4 5" />)}{series.length > 0 && <polyline points={points} fill="none" stroke="#339de5" strokeWidth="2.5" vectorEffect="non-scaling-stroke" />}</svg>{!series.length && <div className="loadtest-chart-empty">{connectionReport ? '建连后显示实时在线数量' : '全部建连并开始发消息后显示真实数据'}</div>}</div>
          <div className="loadtest-run-summary"><span>连接 <strong>{report?.connected || 0} / {expected}</strong></span><span>阶段 <strong>{stage}</strong></span><span>进度 <strong>{state?.done || 0} / {state?.total || 0}</strong></span><span>总耗时 <strong>{shown(report?.elapsedSeconds)}s</strong></span></div></section>
        {connectionReport ? <div className="loadtest-bottom-grid"><section className="loadtest-card"><h2>连接建立与保持</h2><dl className="loadtest-details"><Row title="登录并发 / 建连并发" value={`${setupValue(report?.loginConcurrency)} / ${setupValue(report?.connectConcurrency)}`} /><Row title="登录峰值 / 握手峰值" value={`${setupValue(report?.peakLoginInFlight)} / ${setupValue(report?.peakHandshakeInFlight)}`} /><Row title="登录尝试 / 成功 / 取消" value={`${setupValue(report?.loginAttempts)} / ${setupValue(report?.loginSucceeded)} / ${setupValue(report?.cancelledLogins)}`} /><Row title="登录耗时 / 建连耗时" value={`${setupValue(report?.loginSeconds)} / ${setupValue(report?.connectionSetupSeconds)} s`} /><Row title="握手尝试 / 成功" value={`${report?.connectionAttempts || 0} / ${report?.connected || 0}`} /><Row title="当前在线 / 结束前在线" value={`${report?.activeConnections || 0} / ${report?.onlineAtEnd || 0}`} /><Row title="保持时间 / 配置目标" value={`${shown(report?.holdSeconds)} / ${state?.settings?.durationSeconds || settings.durationSeconds} s`} /><Row title="主动发送的聊天消息" value="0" /></dl></section><section className="loadtest-card"><h2>握手延迟与异常</h2><dl className="loadtest-details"><Row title="握手 P50 / P99" value={`${latency(report?.handshakeLatency, 'p50Ms')} / ${latency(report?.handshakeLatency, 'p99Ms')} ms`} /><Row title="登录失败 / 握手失败" value={`${report?.loginFailures || 0} / ${report?.connectionFailures || 0}`} /><Row title="已取消的握手" value={`${report?.cancelledConnectionAttempts || 0}`} /><Row title="异常断线" value={`${report?.unexpectedDisconnects || 0}`} /><Row title="收到的外来业务帧" value={`${report?.incomingMessages || 0}`} /></dl></section></div> : <div className="loadtest-bottom-grid"><section className="loadtest-card"><h2>可靠性 · 核对每条消息</h2><dl className="loadtest-details"><Row title="尝试 / 写入" value={`${report?.attempted || 0} / ${report?.written || 0}`} /><Row title="Kafka受理（非保存）" value={shown(report?.accepted)} /><Row title="服务器保存确认 / 接收方实收" value={`${report?.acknowledged || 0} / ${report?.received || 0}`} /><Row title="待确认 / 待实收" value={`${report?.missingAck || 0} / ${report?.missingReceive || 0}`} /><Row title="重复确认 / 重复接收" value={`${report?.duplicateAck || 0} / ${report?.duplicateReceive || 0}`} /><Row title="消息ID不匹配" value={`${report?.idMismatches || 0}`} /></dl></section>
          <section className="loadtest-card"><h2>延迟与异常</h2><dl className="loadtest-details"><Row title="受理 P95 / P99" value={`${latency(report?.acceptanceLatency, 'p95Ms')} / ${latency(report?.acceptanceLatency, 'p99Ms')} ms`} /><Row title="保存确认 P95 / P99" value={`${latency(report?.ackLatency, 'p95Ms')} / ${latency(report?.ackLatency, 'p99Ms')} ms`} /><Row title="实收 P50 / 最大" value={`${latency(report?.receiveLatency, 'p50Ms')} / ${latency(report?.receiveLatency, 'maxMs')} ms`} /><Row title="写入失败 / 确认超时" value={`${report?.writeErrors || 0} / ${report?.ackTimeouts || 0}`} /><Row title="业务错误 / 协议异常" value={`${report?.businessErrors || 0} / ${report?.invalidFrames || 0}`} /><Row title="异常断线" value={`${report?.unexpectedDisconnects || 0}`} /></dl></section></div>}
        {connectionReport && <SetupDiagnostics report={report} supported={state?.setupDiagnosticsSupported} />}
        <section className="loadtest-card ws-disconnects"><header className="ws-diagnostic-heading"><div><span className="ws-diagnostic-eyebrow">DISCONNECTION EVENTS</span><h2>异常断线明细</h2></div><span className={`ws-diagnostic-badge${report?.unexpectedDisconnects ? ' has-errors' : ''}`}>{report ? `${report.unexpectedDisconnects || 0} 次断线` : '等待连接数据'}</span></header>
          <p className="ws-diagnostic-description">跟踪已建立连接的异常中断，正常结束释放连接不计入。</p>
          {report?.disconnectDetails?.length ? <div className="ws-disconnect-table"><table><thead><tr><th>时间</th><th>用户 ID</th><th>关闭码</th><th>错误分类 / 原因</th></tr></thead><tbody>{report.disconnectDetails.map((item, index) => <tr key={`${item.at}-${item.userId}-${index}`}><td>{new Date(item.at).toLocaleString()}</td><td>{item.userId}</td><td>{item.closeCode || '—'}</td><td><code>{item.category}</code><br />{item.error}</td></tr>)}</tbody></table></div>
            : <div className="ws-diagnostic-empty"><span className="ws-diagnostic-empty-icon" aria-hidden="true">◎</span><div><strong>{report?.unexpectedDisconnects ? '此报告未记录明细，请更新本机引擎后重新测试。' : '暂未记录异常断线。'}</strong><p>异常发生时，可在这里查看时间、用户和关闭码。</p></div></div>}
          {!!report?.disconnectDetailsOmitted && <p>另有 {report.disconnectDetailsOmitted} 条明细因达到上限而省略，异常断线总数仍完整统计。</p>}
          <details className="ws-diagnostic-notes"><summary>关闭码与记录说明</summary><p>最多记录100条，时间按本机时区显示；导出保留UTC时间。关闭码1006是本地观察值，0表示未取得WebSocket关闭码。错误摘要不包含服务端原始文本。</p></details>
        </section>
        <aside className="loadtest-method"><strong>这次测的是什么？</strong>{connectionReport ? <p>在线模式不访问好友接口，也不发送聊天消息；每账号一条连接并持续读取，以响应服务器Ping。所有建连尝试结束后开始保持计时，握手失败与异常断线会标记失败，正常结束释放连接不计断线。此结果不代表相同在线人数同时发消息的能力，也不是瞬时并发握手测试。</p> : <p>每个测试账号独立登录并建立一条连接；Go 引擎用同一台机器的时钟统计保存确认与接收延迟，Kafka受理不计保存确认，forwarded不代替实收；要观察受理后消费积压，请使用消息突发页。集中模式先建立目标接收连接，目标只接收；配对模式双方互发。不是10000条连接同时握手，也不是群广播或已读测试。报告的passed/failed是本轮核对结果，不能证明永久可靠投递；CPU、内存需另行监测。</p>}<p>该控制台仅供本地localhost:3000使用；不把19090控制端口发布到公网。浏览器关闭时尽力停止，控制服务有30分钟最终超时。</p></aside>
      </div></div></div>
  </main>;
}
function Row({ title, value }: { title: string; value: string }) { return <div><dt>{title}</dt><dd>{value}</dd></div>; }
function Card({ title, value, unit, hint, primary = false }: { title: string; value: string; unit: string; hint: string; primary?: boolean }) {
  return <section className={`loadtest-metric loadtest-card ${primary ? 'is-primary' : ''}`}><h2>{title}</h2><div>{value}<span>{unit}</span></div><p>{hint}</p></section>;
}
