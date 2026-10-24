import type { WsLatency, WsReport, WsSetupFailure } from '../api/wsLoadtest';
export interface BurstPhase { name: string; rate: number; seconds: number }
export interface BurstConfig {
  waitFor?: 'stored' | 'accepted'; maxInFlight?: number;
  userApi: string; socialApi: string; historyApi: string; ws: string; origin: string;
  prefix: string; start: number; users: number; setupConcurrency: number; timeoutMs: number;
  drainSeconds: number; payloadBytes: number; auditPages: number; ensureFriends: boolean; phases: BurstPhase[];
}
export interface BurstStage extends BurstPhase {
  maxScheduleLagMs?: number;
  accepted?: number; publishUnknown?: number; inFlightLimited?: number; acceptanceLatency?: WsLatency;
  planned: number; offered: number; busy: number; generatorLate: number; written: number; ack: number; received: number;
  ackTimeouts: number; lateAck: number; writeErrors: number; businessErrors: number; elapsed: number; startedAt: string;
  ackLatency: WsLatency; receiveLatency: WsLatency;
}
export interface BurstPoint { accepted?: number; acceptedPendingSave?: number; seconds: number; phase: string; written: number; ack: number; received: number; pendingAck: number; pendingReceive: number }
export interface GeneratorPoint {
  at: string; phase: string; cpuPercent?: number; cpuSeconds?: number; rssBytes?: number;
  heapBytes: number; totalAllocatedBytes: number; goroutines: number; gcCycles: number;
  gcCpuSeconds: number; gcPauseCpuSeconds: number; snapshotMs: number;
}
export interface BurstReport {
  peakInFlight?: number; statisticsVersion?: number; percentilesFinal?: boolean; generator?: GeneratorPoint[];
  runId: string; status: string; error: string; outOfOrder: number; phase: string; connected: number; recoverySeconds: number; startedAt: string;
  businessFailureCounts: Record<string, number>; config: BurstConfig; stages: BurstStage[]; points: BurstPoint[]; messages: WsReport; failures: WsSetupFailure[];
  audit: { scope?: 'full-history' | 'after-preflight-id'; pagesScanned?: number; recordsScanned?: number; boundaryReached?: number;
    ranges?: { userId: number; peerId: number; afterId?: string; capturedAt: string }[];
    enabled: boolean; conversations: number; complete: number; truncated: number; errors: number; matched: number;
    duplicates: number; notFound: number; unresolved: number; ackNotFound: number; unackedPersisted: number; idMismatches: number };
}
export interface BurstState { running: boolean; runId: string; supported: boolean; kafkaSupported?: boolean; report?: BurstReport }
export const burstPresets: Record<string, BurstPhase[]> = {
  '小流量核验': [{ name: 'smoke', rate: 2, seconds: 5 }, { name: 'recovery', rate: 0, seconds: 5 }],
  '突发与恢复': [{ name: 'baseline', rate: 20, seconds: 15 }, { name: 'burst', rate: 500, seconds: 10 }, { name: 'recovery', rate: 0, seconds: 15 }, { name: 'sustained', rate: 100, seconds: 30 }],
  '逐档递增': [{ name: 'rate-50', rate: 50, seconds: 20 }, { name: 'rate-200', rate: 200, seconds: 20 }, { name: 'rate-500', rate: 500, seconds: 20 }, { name: 'rate-1000', rate: 1000, seconds: 20 }, { name: 'recovery', rate: 0, seconds: 20 }],
  '持续负载': [{ name: 'soak', rate: 100, seconds: 600 }, { name: 'recovery', rate: 0, seconds: 30 }],
};
export const defaultBurst: BurstConfig = {
  userApi: 'https://im.heiyao.icu', socialApi: 'https://im.heiyao.icu', historyApi: 'https://im.heiyao.icu',
  ws: 'wss://im.heiyao.icu/ws', origin: 'https://im.heiyao.icu', prefix: 'wsbench', start: 1, users: 100,
  waitFor: 'stored', maxInFlight: 0, setupConcurrency: 10, timeoutMs: 10000, drainSeconds: 30, payloadBytes: 128, auditPages: 100, ensureFriends: false,
  phases: burstPresets['小流量核验'].map(p => ({ ...p })),
};
export function burstProblem(c: BurstConfig): string {
  if (c.waitFor !== undefined && c.waitFor !== 'stored' && c.waitFor !== 'accepted') return '等待模式需为stored或accepted';
  if (c.maxInFlight !== undefined && (!Number.isInteger(c.maxInFlight) || c.maxInFlight < 0 || c.maxInFlight > 20000)) return '全局在途上限需0～20000，0沿用账号数';
  const integers = [c.start, c.users, c.setupConcurrency, c.timeoutMs, c.drainSeconds, c.payloadBytes, c.auditPages];
  if (integers.some(n => !Number.isInteger(n))) return '参数必须为整数';
  if (c.users < 2 || c.users > 2000 || c.users % 2) return '用户数需为2～2000之间的偶数';
  if (!/^[a-zA-Z0-9_]{1,12}$/.test(c.prefix) || c.start < 1 || c.start + c.users > 1000000) return '账号范围或前缀无效';
  if (c.setupConcurrency < 1 || c.setupConcurrency > 100 || c.timeoutMs < 100 || c.timeoutMs > 30000 || c.drainSeconds < 1 || c.drainSeconds > 120 || c.payloadBytes < 96 || c.payloadBytes > 1000 || c.auditPages < 0 || c.auditPages > 100) return '准备并发、超时、排空、正文或核验页数超出范围';
  for (const [address, ws] of [[c.userApi, false], [c.socialApi, false], [c.historyApi, false], [c.ws, true], [c.origin, false]] as const) {
    try { const u = new URL(address); if (!(ws ? ['ws:', 'wss:'] : ['http:', 'https:']).includes(u.protocol) || u.username || u.password || u.search || u.hash || (!ws && u.pathname !== '/')) return '服务URL格式无效'; } catch { return '请填写完整服务URL'; }
  }
  if (!c.phases.length || c.phases.length > 12 || c.phases.some(p => !p.name || new TextEncoder().encode(p.name).length > 40 || !Number.isInteger(p.rate) || !Number.isInteger(p.seconds) || p.rate < 0 || p.rate > 10000 || p.seconds < 1 || p.seconds > 600)) return '阶段速率0～10000条/秒，时长1～600秒，最多12段';
  const total = c.phases.reduce((s, p) => s + p.rate * p.seconds, 0);
  if (total < 1 || total > 300000 || c.phases.reduce((s, p) => s + p.seconds, 0) > 1200) return '计划1～300000条消息，总窗口不超过1200秒';
  return '';
}
