import { WsReport } from '../api/wsLoadtest';

const categories: Record<string, string> = { http: 'HTTP响应', dns: 'DNS解析', tcp: 'TCP连接', tls: 'TLS校验', timeout: '超时', socket: 'Socket错误', eof: '连接提前结束', protocol: '升级协议', response: '响应格式/读取', identity: '身份校验', credentials: '凭据配置', cancelled: '已取消', unknown: '未分类' };
const phases: Record<string, string> = { dns: 'DNS解析', tcp_connect: 'TCP建连', tls: 'TLS握手', http_response: '等待HTTP响应', http_upgrade: 'HTTP升级', tls_or_http_upgrade: 'TLS或HTTP升级（未细分）', http_body: '读取响应', validation: '校验登录结果', local: '本机校验', connection_acquire: '获取HTTP连接' };
function summaryLabel(key: string) {
  const [stage, phase, category, status] = key.split('/');
  return [stage === 'login' ? '登录' : 'WS握手', phases[phase] || phase, categories[category] || category, status?.replace('_', ' ')].filter(Boolean).join(' / ');
}
export function SetupDiagnostics({ report, supported }: { report?: WsReport; supported?: boolean }) {
  const total = Object.values(report?.setupFailureCounts || {}).reduce((sum, value) => sum + value, 0);
  return <section className="loadtest-card ws-disconnects"><header className="ws-diagnostic-heading"><div><span className="ws-diagnostic-eyebrow">CONNECTION DIAGNOSTICS</span><h2>登录与握手失败诊断</h2></div><span className={`ws-diagnostic-badge${total ? ' has-errors' : ''}`}>{report?.setupDiagnosticsVersion ? `${total} 次失败` : '等待诊断数据'}</span></header>
    {!report?.setupDiagnosticsVersion ? <p>{supported ? '新任务将记录失败分类；旧报告无法补回已丢弃的错误。' : '当前引擎或报告不支持失败诊断，请更新本机Go引擎后重新测试。'}</p> : <>
      <p className="ws-diagnostic-description">按阶段归类连接问题，保留最多50条脱敏样本。</p>
      {Object.keys(report.setupFailureCounts || {}).length ? <dl className="loadtest-details">{Object.entries(report.setupFailureCounts || {}).sort(([a], [b]) => a.localeCompare(b)).map(([key, count]) => <div key={key}><dt>{summaryLabel(key)}</dt><dd>{count} 次</dd></div>)}</dl> : <div className="ws-diagnostic-empty"><span className="ws-diagnostic-empty-icon" aria-hidden="true">◎</span><div><strong>暂未记录登录或握手失败。</strong><p>任务执行后，失败分类与样本会显示在这里。</p></div></div>}
      {!!report.setupFailures?.length && <div className="ws-disconnect-table"><table><thead><tr><th>时间 / 账号序号</th><th>请求 / 阶段</th><th>分类 / HTTP / 系统码</th><th>耗时 / 说明</th></tr></thead><tbody>{report.setupFailures.map((item, index) => <tr key={`${item.at}-${index}`}>
        <td>{new Date(item.at).toLocaleString()}<br />#{item.accountIndex}{item.userId ? ` · 用户 ${item.userId}` : ''}</td>
        <td>{item.stage === 'login' ? '登录' : 'WS握手'}<br />{phases[item.phase] || item.phase}</td>
        <td>{categories[item.category] || item.category}<br />HTTP {item.httpStatus || '—'} · 系统码 {item.socketCode || '—'}</td>
        <td>{item.durationMs.toLocaleString('zh-CN', { maximumFractionDigits: 1 })} ms<br />{item.message}</td>
      </tr>)}</tbody></table></div>}
      {!!report.setupFailuresOmitted && <p>另有 {report.setupFailuresOmitted} 条样本因达到上限省略，分类总数仍完整。</p>}
      <details className="ws-diagnostic-notes"><summary>统计口径与隐私说明</summary><p>总数完整统计，最多保存50条样本；序号从1开始，对应所用账号清单。阶段为最后观察位置，不能单独认定故障层；不记录原始URL、响应正文、密码或令牌。</p></details>
    </>}
  </section>;
}
