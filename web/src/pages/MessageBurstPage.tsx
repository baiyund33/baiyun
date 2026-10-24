import { useEffect, useRef, useState } from 'react';
import { wsControl } from '../api/wsLoadtest';
import { burstPresets, burstProblem, defaultBurst, type BurstConfig, type BurstReport, type BurstState } from '../lib/burstLoadTest';
import './MessageBurstPage.css';

function download(name: string, value: unknown) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(value, null, 2)], { type: 'application/json' }));
  const a = document.createElement('a'); a.href = url; a.download = name; a.click(); setTimeout(() => URL.revokeObjectURL(url), 1000);
}
const count = (n?: number) => n === undefined ? '—' : n.toLocaleString();
const ms = (n?: number) => n === undefined ? '—' : n.toFixed(1);

export function BurstResults({ report: r }: { report?: BurstReport }) {
  const m = r?.messages;
  const stages = r?.stages || [];
  const drops = stages.reduce((s, p) => s + p.busy + p.generatorLate + (p.inFlightLimited || 0), 0);
  const points = r?.points || [];
  const generator = r?.generator || [];
  const cpu = generator.flatMap(p => p.cpuPercent === undefined ? [] : [p.cpuPercent]);
  const latestGenerator = generator[generator.length - 1];
  const ceiling = Math.max(1, ...points.map(p => Math.max(p.pendingAck, p.pendingReceive)));
  const line = (key: 'pendingAck' | 'pendingReceive') => points.map((p, i) => `${i / Math.max(1, points.length - 1) * 1000},${160 - p[key] / ceiling * 140}`).join(' ');
  return <>
    <section className="burst-metrics" aria-label="消息压测指标">
      {[
        ['实际写入', count(m?.written), 'WS写成功，不等于数据库保存'],
        ['保存确认', count(m?.acknowledged), '当前服务在保存、推送后返回'],
        ['接收方实收', count(m?.received), '独立读取接收连接并校验内容'],
        ['未发出（忙 / 调度 / 上限）', r ? count(drops) : '—', '不能计入服务器失败或丢消息'],
      ].map(([label, value, note]) => <article key={label}><span>{label}</span><strong>{value}</strong><small>{note}</small></article>)}
    </section>
    <section className="burst-card"><div className="burst-section-title"><div><span className="burst-eyebrow">DELIVERY & RECOVERY</span><h2>在途缺口与恢复</h2></div><span className="burst-badge">{r?.phase || '等待执行'}</span></div>
      <div className="burst-mini-metrics"><span>待保存确认 <b>{count(m?.missingAck)}</b></span><span>待接收 <b>{count(m?.missingReceive)}</b></span><span>等待超时 <b>{count(m?.ackTimeouts)}</b></span><span>结束后收齐 <b>{r ? r.recoverySeconds < 0 ? '未在排空期收齐' : `${r.recoverySeconds.toFixed(2)}s` : '—'}</b></span></div>
      {points.length ? <svg className="burst-chart" viewBox="0 0 1000 180" role="img" aria-label="待确认与待接收数量趋势"><path d="M0 160H1000 M0 90H1000 M0 20H1000" stroke="#e6edf6" strokeDasharray="5 5" /><polyline points={line('pendingAck')} fill="none" stroke="#238eea" strokeWidth="2.5" /><polyline points={line('pendingReceive')} fill="none" stroke="#ec9e4e" strokeWidth="2.5" /></svg> : <div className="burst-empty">开始后显示真实采样，暂停发送阶段可以观察缺口是否回落。</div>}
      <p className="burst-note">蓝色：待保存确认 · 橙色：待接收 · 这些是客户端观察到的缺口，不是数据库队列长度。未收齐不能直接认定永久丢失。</p>
    </section>
    <section className="burst-card"><span className="burst-eyebrow">KAFKA ADMISSION</span><h2>受理与保存分开观察</h2>
      <div className="burst-mini-metrics"><span>Kafka已受理 <b>{count(m?.accepted)}</b></span><span>已受理待保存确认 <b>{count(m?.acceptedPendingSave)}</b></span><span>曾出现受理未知 / 尚未解决 <b>{m ? `${count(m.publishUnknown)} / ${count(m.unresolvedPublish)}` : '—'}</b></span><span>重复受理通知 <b>{count(m?.duplicatePublish)}</b></span><span>受理 P95 / P99 <b>{m?.acceptanceLatency?.samples ? `${ms(m.acceptanceLatency.p95Ms)} / ${ms(m.acceptanceLatency.p99Ms)}ms` : '—'}</b></span><span>峰值在途 / 因上限未发 <b>{r ? `${count(r.peakInFlight)} / ${stages.reduce((n, s) => n + (s.inFlightLimited || 0), 0)}` : '—'}</b></span></div>
      <p className="burst-note">受理只表示Kafka确认，不是Mongo保存。保存确认仍要求发送方收到最终chat，实收仍由接收方独立读取；已受理待保存是客户端观察缺口，不是Kafka消费组Lag。未知结果不自动重发，后续保存/实收可消除未解决状态。旧报告不提供受理指标时显示“—”。等待模式：{r?.config?.waitFor === 'accepted' ? '受理后继续（同步服务则等待最终确认）' : '保存确认后继续'}。</p>
    </section>
    <section className="burst-card"><div className="burst-section-title"><div><span className="burst-eyebrow">PHASE COMPARISON</span><h2>阶段对照</h2></div><button disabled={!r} onClick={() => r && download(`baiyun-message-burst-${r.runId}.json`, r)}>导出完整报告 ↗</button></div>
      <div className="burst-table"><table><thead><tr>{['阶段 / 目标', '计划 / 已调度', '写入 / 受理 / 保存确认 / 实收', '忙未发 / 调度落后 / 在途上限', '等待超时 / 晚确认（保存）', '受理 P95 / P99', '保存确认 P95 / P99', '接收 P95 / P99'].map(t => <th key={t}>{t}</th>)}</tr></thead><tbody>{stages.map((s, i) => <tr key={i}><td>{s.name}<small>{s.rate} 条/秒 · {s.elapsed.toFixed(1)} / {s.seconds}s</small></td><td>{s.planned} / {s.offered}</td><td>{s.written} / {count(s.accepted)} / {s.ack} / {s.received}<small>实际写入 {s.elapsed > 0 ? (s.written / s.elapsed).toFixed(1) : "—"} 条/秒</small></td><td>{s.busy} / {s.generatorLate} / {s.inFlightLimited || 0}</td><td>{s.ackTimeouts} / {s.lateAck}</td><td>{s.acceptanceLatency?.samples ? `${ms(s.acceptanceLatency.p95Ms)} / ${ms(s.acceptanceLatency.p99Ms)}ms` : '—'}</td><td>{s.ackLatency.samples ? `${ms(s.ackLatency.p95Ms)} / ${ms(s.ackLatency.p99Ms)}ms` : '—'}</td><td>{s.receiveLatency.samples ? `${ms(s.receiveLatency.p95Ms)} / ${ms(s.receiveLatency.p99Ms)}ms` : '—'}</td></tr>)}</tbody></table></div>
      {!stages.length && <div className="burst-empty">先运行小流量核验，再选择突发或逐档负载。</div>}
      <p className="burst-note">{(r?.statisticsVersion || 0) >= 2 && !r?.percentilesFinal ? "运行中仅更新计数，P95/P99在结束后精确计算，避免统计干扰发压。" : "最终百分位按已完成样本精确计算。"}结果归属消息发起阶段，晚到结果会回填。百分位仅统计已完成样本，需同时看超时和缺口；目标速率不等于实际吞吐。</p>
    </section>
    {!!latestGenerator && <section className="burst-card"><span className="burst-eyebrow">GENERATOR OVERHEAD</span><h2>发压进程开销</h2><div className="burst-mini-metrics">
      <span>采样CPU峰值 <b>{cpu.length ? `${Math.max(...cpu).toFixed(1)}%` : '未提供'}</b></span>
      <span>计数快照最大耗时 <b>{Math.max(...generator.map(p => p.snapshotMs)).toFixed(2)}ms</b></span>
      <span>当前堆内存 <b>{(latestGenerator.heapBytes / 1048576).toFixed(1)}MiB</b></span>
      <span>GC次数 / goroutine <b>{latestGenerator.gcCycles} / {latestGenerator.goroutines}</b></span>
      <span>最大调度滞后 <b>{Math.max(0,...stages.map(s => s.maxScheduleLagMs || 0)).toFixed(1)}ms</b></span>
    </div><p className="burst-note">CPU为独立Go发压进程，100%代表1个核；堆内存不等于进程RSS。GC指标是累计值，暂停CPU秒不是单次停顿时长。快照耗时只含计数采集，不含最终排序；每秒采样不能覆盖全部瞬时峰值，按阶段查看导出报告。</p></section>}
    <section className="burst-card"><span className="burst-eyebrow">INTEGRITY CHECK</span><h2>错误与历史核验</h2><div className="burst-mini-metrics"><span>业务错误 <b>{count(m?.businessErrors)}</b></span><span>写失败 <b>{count(m?.writeErrors)}</b></span><span>重复保存通知 / 接收 <b>{m ? `${m.duplicateAck} / ${m.duplicateReceive}` : '—'}</b></span><span>ID不一致 / 断线 <b>{m ? `${m.idMismatches} / ${m.unexpectedDisconnects}` : '—'}</b></span></div>
      {r?.audit.enabled ? <><p>已查会话 {r.audit.conversations} · {r.audit.scope === 'after-preflight-id' ? '本轮范围完成' : '完整扫描'} {r.audit.complete} · 截断 {r.audit.truncated} · 查询失败 {r.audit.errors}</p><p>历史匹配 {r.audit.matched} · 重复记录 {r.audit.duplicates} · {r.audit.scope === 'after-preflight-id' ? '本轮范围未找到' : '完整扫描未找到'} {r.audit.notFound} · 尚未核实 {r.audit.unresolved}</p><p>有确认但历史未找到 {r.audit.ackNotFound} · 无确认但已保存 {r.audit.unackedPersisted}</p>{r.audit.scope === 'after-preflight-id' && <p className="burst-note">仅核验发压前会话边界之后的本轮消息；已查 {r.audit.pagesScanned} 页，遇到旧边界 {r.audit.boundaryReached} 个会话，不代表全会话历史审计。</p>}</> : <p className="burst-note">发送结束后按本批次内容分页查询历史；关闭核验或尚未完成时，不展示虚构的持久化成功率。</p>}
      {!!r?.failures?.length && <ul>{r.failures.map((f, i) => <li key={i}>账号 #{f.accountIndex} · {f.stage} · {f.category} · {f.message}</li>)}</ul>}
      {!!r && <p className="burst-note">服务端报告保存失败：{r.businessFailureCounts?.server_reported_save_failure || 0}；其他业务拒绝：{r.businessFailureCounts?.other_business_error || 0}；接收逆序：{r.outOfOrder || 0}；历史ID不一致：{r.audit.idMismatches || 0}。保存失败类别仍需服务日志区分超时、连接和写入错误。Kafka模式的同ID重放保留计数但不单独判失败；历史重复记录、ID冲突、缺口仍判失败。</p>}
      <p className="burst-note">客户端指标不能单独定位Mongo写入瓶颈。请结合服务器资源、Mongo写延迟和连接池、权限RPC、WS写耗时判断；本工具不会自动关闭数据库或修改服务器配置。</p>
    </section>
  </>;
}

export function MessageBurstPage() {
  const [config, setConfig] = useState<BurstConfig>(() => structuredClone(defaultBurst));
  const [password, setPassword] = useState(''); const [confirm, setConfirm] = useState(false);
  const [key, setKey] = useState(''); const [state, setState] = useState<BurstState>();
  const [error, setError] = useState(''); const [submitting, setSubmitting] = useState(false);
  const running = state?.running || submitting;
  const latest = useRef({ key, state }); latest.current = { key, state };
  const connect = async () => { try { setError(''); const s = await wsControl<{ key: string }>('session'); const next = await wsControl<BurstState>('burst/status', s.key); setKey(s.key); setState(next); } catch (e) { setError((e as Error).message); setKey(''); } };
  useEffect(() => { void connect(); }, []);
  useEffect(() => {
    if (!key) return; let disposed = false; let timer: ReturnType<typeof setTimeout>;
    const poll = async () => { try { const next = await wsControl<BurstState>('burst/status', key); if (!disposed) setState(next); } catch (e) { if (!disposed) setError((e as Error).message); } finally { if (!disposed) timer = setTimeout(poll, 1000); } };
    timer = setTimeout(poll, 1000); return () => { disposed = true; clearTimeout(timer); };
  }, [key]);
  useEffect(() => { const stop = () => { const x = latest.current; if (x.state?.running && x.key) void fetch('/ws-loadtest-control/burst/stop', { method: 'POST', keepalive: true, headers: { 'Content-Type': 'application/json', 'X-Loadtest-Key': x.key }, body: JSON.stringify({ runId: x.state.runId }) }); }; window.addEventListener('pagehide', stop); return () => window.removeEventListener('pagehide', stop); }, []);
  const update = <K extends keyof BurstConfig>(name: K, value: BurstConfig[K]) => setConfig(c => ({ ...c, [name]: value }));
  const problem = burstProblem(config);
  const start = async () => { setSubmitting(true); setError(''); try { const { waitFor: _wait, maxInFlight: _limit, ...legacyConfig } = config; const settings = state?.kafkaSupported ? config : legacyConfig; const id = await wsControl<{ runId: string }>('burst/start', key, { ...settings, password, confirmData: confirm }); setPassword(''); setState({ running: true, supported: true, kafkaSupported: state?.kafkaSupported, runId: id.runId }); } catch (e) { setError((e as Error).message); } finally { setSubmitting(false); } };
  return <main className="burst-page"><header className="burst-header"><a href="/loadtest">☁ 白云 <span>性能实验室</span></a><nav><a href="/loadtest">HTTP</a><a href="/loadtest/ws">在线连接</a><a href="/">返回聊天 ↗</a></nav></header><div className="burst-shell"><section className="burst-hero"><div><span className="burst-eyebrow">MESSAGE BURST LAB</span><h1>让突发压力，有迹可循。</h1><p>独立 Go 引擎 · 真实消息写入 · 双端接收核验 · 停发恢复观察</p></div><span className="burst-badge">{state?.running ? '任务执行中' : state?.report?.status || '尚未开始'}</span></section>
      <div className="burst-engine"><div><strong>{key ? '● 本机引擎已连接' : '○ 等待本机引擎'}</strong><p>在项目根目录执行 <code>go run ./tools/ws-loadtest -mode dashboard</code>，更新代码后需重启引擎。</p></div><button onClick={() => void connect()}>重新连接</button></div>
      <div className="burst-layout"><aside className="burst-card burst-config"><span className="burst-eyebrow">CONFIGURE TEST</span><h2>配置消息负载</h2><fieldset disabled={running}><label>场景预设<select defaultValue="小流量核验" onChange={e => update('phases', burstPresets[e.target.value].map(p => ({ ...p })))}>{Object.keys(burstPresets).map(s => <option key={s}>{s}</option>)}</select></label>
        <details><summary>连接地址（可本机直连对照）</summary>{(['userApi', 'socialApi', 'historyApi', 'ws', 'origin'] as const).map(n => <label key={n}>{n}<input value={config[n]} onChange={e => update(n, e.target.value)} /></label>)}</details>
        <div className="burst-fields">{([
          ['users', '独立用户数'], ['start', '账号起始编号'], ['setupConcurrency', '准备并发'], ['timeoutMs', '确认 / 写入超时 ms'], ['drainSeconds', '最终排空 秒'], ['payloadBytes', '消息正文 字节'], ['auditPages', '每会话历史核验页数'],
        ] as const).map(([n, label]) => <label key={n}>{label}<input type="number" value={config[n]} onChange={e => update(n, Number(e.target.value))} /></label>)}</div>
        <label>发压等待模式<select value={config.waitFor || 'stored'} onChange={e => update('waitFor', e.target.value as 'stored' | 'accepted')}><option value="stored">等待保存确认（默认对照）</option><option value="accepted">等待Kafka受理（观察消费积压）</option></select></label>
        <label>全局在途上限（0沿用账号数）<input type="number" min="0" max="20000" value={config.maxInFlight || 0} onChange={e => update('maxInFlight', Number(e.target.value))} /></label>
        {(config.waitFor === 'accepted' || !!config.maxInFlight) && !state?.kafkaSupported && <p className="burst-error">请更新并重启支持Kafka统计V3的Go引擎，再使用受理模式或自定义在途上限。</p>}
        <label>账号前缀<input value={config.prefix} onChange={e => update('prefix', e.target.value)} /></label><p className="burst-note">相邻账号两两互为好友并双向发送；100账号即50个会话。只登录已有账号，不自动注册。</p>
        <label>统一密码<input type="password" autoComplete="new-password" value={password} onChange={e => setPassword(e.target.value)} /></label>
        <label className="burst-check"><input type="checkbox" checked={config.ensureFriends} onChange={e => update('ensureFriends', e.target.checked)} />检查并建立缺少的双向好友（会写社交数据）</label>
        <label className="burst-check"><input type="checkbox" checked={confirm} onChange={e => setConfirm(e.target.checked)} />我确认此次测试会真实占用服务器资源并保存聊天消息。</label>
      </fieldset><p className="burst-note">{problem || `计划 ${count(config.phases.reduce((s, p) => s + p.rate * p.seconds, 0))} 条；每连接最多1条等待${config.waitFor === 'accepted' ? '受理' : '保存确认'}；全局在途上限${config.maxInFlight || config.users}，忙或达到上限则记录未发出。`}</p>
      {error && <p role="alert" className="burst-error">{error}</p>}<div className="burst-actions"><button className="burst-primary" disabled={!key || !state?.supported || running || !!problem || !confirm || !password || ((config.waitFor === 'accepted' || !!config.maxInFlight) && !state?.kafkaSupported)} onClick={() => void start()}>▶ 开始消息压测</button><button disabled={!state?.running} onClick={() => void wsControl('burst/stop', key, { runId: state?.runId }).catch(e => setError(e.message))}>停止</button></div>
      {!key && <p className="burst-note">开始前请先连接最新本机引擎。</p>}<button className="burst-config-export" onClick={() => download('burst.config.json', config)}>导出服务器脚本配置（不含密码）</button></aside>
      <div className="burst-results"><section className="burst-card"><div className="burst-section-title"><div><span className="burst-eyebrow">LOAD PROFILE</span><h2>流量阶段</h2></div><button disabled={running || config.phases.length >= 12} onClick={() => update('phases', [...config.phases, { name: 'next', rate: 100, seconds: 10 }])}>＋ 添加阶段</button></div><div className="burst-stage-labels"><span>阶段名称</span><span>目标 条/秒</span><span>时长 秒</span><span /></div>{config.phases.map((p, i) => <div className="burst-stage-editor" key={i}>{(['name', 'rate', 'seconds'] as const).map(n => <input key={n} aria-label={`${i + 1} ${n}`} disabled={running} type={n === 'name' ? 'text' : 'number'} value={p[n]} onChange={e => update('phases', config.phases.map((x, j) => j === i ? { ...x, [n]: n === 'name' ? e.target.value : Number(e.target.value) } : x))} />)}<button disabled={running || config.phases.length === 1} onClick={() => update('phases', config.phases.filter((_, j) => i !== j))}>×</button></div>)}<p className="burst-note">速率是所有账号合计。0表示停止新发送但保持接收，用于观察恢复；阶段从全量连接成功后开始计时。</p></section>
      {state?.report?.error && <div className="burst-error" role="alert">{state.report.error}</div>}<BurstResults report={state?.report} />
      <section className="burst-card burst-boundary"><h2>怎样验证“数据库写入跟不上”</h2><p>先小流量核验 → 逐档增加速率 → 短时突发 → 停发恢复 → 持续负载。每轮保留参数、报告和同时间段资源记录，比较公网与服务器本机直连结果。</p><p>出现大量“忙未发出”说明目标流量没有全部到达服务器，需增加独立发送账号或降低目标速率。超时连接停止再发，不自动重试；晚确认仍单独记录。</p><p>历史核验在停止发送后执行，不混入发送吞吐；扫描达到页数上限时记为尚未核实。此测试不证明断电持久性、离线补投或Kafka收益。</p></section></div></div></div></main>;
}
