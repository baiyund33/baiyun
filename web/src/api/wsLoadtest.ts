export interface WsSettings {
  connectionsOnly: boolean;
  server: string; mode: 'all' | 'prepare' | 'run'; users: number; targetId: number; prefix: string;
  durationSeconds: number; intervalMs: number; rampMs: number; timeoutMs: number; drainSeconds: number;
  loginConcurrency?: number; connectConcurrency?: number;
}
export interface WsStart extends WsSettings {
  password: string; targetPhone: string; targetPassword: string; confirmData: boolean;
}
export interface WsLatency { samples: number; p50Ms: number; p95Ms: number; p99Ms: number; maxMs: number }
export interface WsSetupFailure {
  at: string; stage: string; accountIndex: number; userId?: number; category: string; phase: string;
  httpStatus?: number; socketCode?: number; durationMs: number; message: string;
}
export interface WsReport {
  messageStatisticsVersion?: number; kafkaObserved?: boolean; replayTolerant?: boolean;
  accepted?: number; publishUnknown?: number; unresolvedPublish?: number;
  acceptedPendingSave?: number; duplicatePublish?: number; acceptanceLatency?: WsLatency;

  setupDiagnosticsVersion?: number; setupFailures?: WsSetupFailure[]; setupFailureCounts?: Record<string, number>; setupFailuresOmitted?: number;
  disconnectDetails?: { at: string; userId: number; closeCode: number; category: string; error: string }[];
  disconnectDetailsOmitted?: number;
  connectionAttempts: number; connectionFailures: number; cancelledConnectionAttempts: number; loginFailures: number;
  activeConnections: number; peakConnections: number; onlineAtEnd: number;
  handshakeLatency: WsLatency; holdSeconds: number; requestedHoldSeconds: number; incomingMessages: number;
  loginAttempts?: number; loginSucceeded?: number; cancelledLogins?: number;
  loginConcurrency?: number; connectConcurrency?: number; peakLoginInFlight?: number; peakHandshakeInFlight?: number;
  loginSeconds?: number; connectionSetupSeconds?: number; rampMs?: number;
  runId: string; status: string; users: number; connected: number; expectedConnections: number;
  topology: string; targetUserId?: number; attempted: number; written: number; acknowledged: number; received: number;
  missingAck: number; missingReceive: number; targetMessagesPerSecond: number; actualWritesPerSecond: number;
  elapsedSeconds: number; sendWindowSeconds: number; plannedMaxMessages: number;
  writeErrors: number; ackTimeouts: number; businessErrors: number; invalidFrames: number;
  duplicateAck: number; duplicateReceive: number; idMismatches: number; unexpectedDisconnects: number;
  ackLatency: WsLatency; receiveLatency: WsLatency;
}
export interface WsState {
  running: boolean; runId: string; stage: string; done: number; total: number; error: string;
  settings?: WsSettings; report?: WsReport;
  setupConcurrencySupported?: boolean; setupDiagnosticsSupported?: boolean;
}
export async function wsControl<T>(path: 'session' | 'status' | 'start' | 'stop' | 'http/status' | 'http/start' | 'http/stop' | 'burst/status' | 'burst/start' | 'burst/stop', key = '', body?: unknown): Promise<T> {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 5000);
  try {
    const response = await fetch(`/ws-loadtest-control/${path}`, { method: body === undefined ? 'GET' : 'POST',
      cache: 'no-store', redirect: 'error', signal: controller.signal,
      headers: { 'Content-Type': 'application/json', 'X-Loadtest-Key': key },
      body: body === undefined ? undefined : JSON.stringify(body) });
    if (!response.headers.get('content-type')?.includes('application/json')) throw Error('请在本地启动Go压测引擎，并通过localhost:3000打开页面');
    const data = await response.json();
    if (response.status === 404 && path.startsWith('http/')) throw Error('请更新并重启本机Go压测引擎，当前版本没有HTTP直连功能');
    if (response.status === 404 && path.startsWith('burst/')) throw Error('请更新并重启本机Go压测引擎，当前版本没有突发消息压测功能');
    if (!response.ok) throw Error(data.message || `控制服务 HTTP ${response.status}`);
    return data;
  } catch (error) {
    if (error instanceof Error && error.name !== 'AbortError' && !(error instanceof TypeError)) throw error;
    throw Error('无法连接本机19090压测引擎，请先执行下方启动命令');
  } finally { clearTimeout(timeout); }
}
