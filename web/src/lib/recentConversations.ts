import type { HistoryMessage } from '../types/im';

export type RecentConversation = {
  id: number;
  name: string;
  openedAt: number;
  latest?: HistoryMessage;
};
export type RecentConversations = Record<number, RecentConversation>;

const CACHE_VERSION = 1;
const CACHE_LIMIT = 200;
const OBJECT_ID = /^[a-f0-9]{24}$/i;
const CLOCK_TOLERANCE_MS = 5 * 60 * 1000;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isUserId(value: unknown): value is number {
  return Number.isSafeInteger(value) && typeof value === 'number' && value > 0;
}

export function isHistoryMessageForUser(
  value: unknown, userId: number, peerId?: number,
): value is HistoryMessage {
  if (!isUserId(userId) || (peerId !== undefined && (!isUserId(peerId) || peerId === userId)) || !isRecord(value)) return false;
  const { id, fromUserId, toUserId, content, sentAt } = value;
  return typeof id === 'string' && OBJECT_ID.test(id) &&
    isUserId(fromUserId) && isUserId(toUserId) && fromUserId !== toUserId &&
    (fromUserId === userId || toUserId === userId) &&
    (peerId === undefined || fromUserId === peerId || toUserId === peerId) &&
    typeof content === 'string' && content.trim().length > 0 && Array.from(content).length <= 1000 &&
    typeof sentAt === 'number' && Number.isSafeInteger(sentAt) && sentAt > 0 &&
    sentAt * 1000 <= Date.now() + CLOCK_TOLERANCE_MS;
}

function messageFields(message: HistoryMessage): HistoryMessage {
  return {
    id: message.id.toLowerCase(), fromUserId: message.fromUserId,
    toUserId: message.toUserId, content: message.content, sentAt: message.sentAt,
  };
}

function displayName(value: unknown, id: number): string {
  return typeof value === 'string' && value.trim() && value.length <= 128
    ? value.trim() : `用户 ${id}`;
}

function isRealName(name: string, id: number): boolean {
  return !!name.trim() && ![
    `用户 ${id}`, `用户${id}`, `好友 ${id}`, `好友${id}`, '未知用户', '未知好友',
  ].includes(name.trim());
}

function activity(item: RecentConversation): number {
  return Math.max(item.openedAt, (item.latest?.sentAt ?? 0) * 1000);
}

function cacheKey(userId: number): string {
  return `baiyun_recent_conversations_v${CACHE_VERSION}_${userId}`;
}

// 只缓存会话摘要，不保存JWT；账号ID同时放在键和内容里，防止串号读取。
export function readRecentConversations(
  userId: number, storage?: Pick<Storage, 'getItem'>,
): RecentConversations {
  if (!isUserId(userId)) return {};
  try {
    const target = storage ?? (typeof window === 'undefined' ? undefined : window.localStorage);
    const raw = target?.getItem(cacheKey(userId));
    if (!raw || raw.length > 2_000_000) return {};
    const payload: unknown = JSON.parse(raw);
    if (!isRecord(payload) || payload.version !== CACHE_VERSION || payload.userId !== userId || !Array.isArray(payload.items)) return {};
    let result: RecentConversations = {};
    for (const value of payload.items.slice(0, CACHE_LIMIT)) {
      if (!isRecord(value) || !isUserId(value.id) || value.id === userId ||
        typeof value.openedAt !== 'number' || !Number.isSafeInteger(value.openedAt) ||
        value.openedAt < 0 || value.openedAt > Date.now() + CLOCK_TOLERANCE_MS) continue;
      if (value.latest !== undefined && !isHistoryMessageForUser(value.latest, userId, value.id)) continue;
      const entry: RecentConversation = {
        id: value.id, name: displayName(value.name, value.id), openedAt: value.openedAt,
        ...(value.latest === undefined ? {} : { latest: messageFields(value.latest as HistoryMessage) }),
      };
      result = mergeRecentConversation(result, entry);
    }
    return result;
  } catch {
    // 隐私模式、浏览器禁用存储或损坏缓存均不阻止进入聊天。
    return {};
  }
}

export function writeRecentConversations(
  userId: number, items: RecentConversations, storage?: Pick<Storage, 'setItem'>,
): void {
  if (!isUserId(userId)) return;
  try {
    const target = storage ?? (typeof window === 'undefined' ? undefined : window.localStorage);
    if (!target) return;
    const allowed = Object.values(items).filter(entry =>
      isUserId(entry.id) && entry.id !== userId && Number.isSafeInteger(entry.openedAt) &&
      entry.openedAt >= 0 && entry.openedAt <= Date.now() + CLOCK_TOLERANCE_MS &&
      (entry.latest === undefined || isHistoryMessageForUser(entry.latest, userId, entry.id)),
    ).sort((a, b) => activity(b) - activity(a)).slice(0, CACHE_LIMIT).map(entry => ({
      id: entry.id, name: displayName(entry.name, entry.id), openedAt: entry.openedAt,
      ...(entry.latest ? { latest: messageFields(entry.latest) } : {}),
    }));
    target.setItem(cacheKey(userId), JSON.stringify({ version: CACHE_VERSION, userId, items: allowed }));
  } catch {
    // 存储不可用或配额不足时，当前页面仍使用内存中的会话。
  }
}

export function mergeRecentConversation(
  previous: RecentConversations, incoming: RecentConversation,
): RecentConversations {
  const existing = previous[incoming.id];
  if (!existing) return { ...previous, [incoming.id]: incoming };
  const nextName = isRealName(incoming.name, incoming.id) || !isRealName(existing.name, existing.id)
    ? displayName(incoming.name, incoming.id) : existing.name;
  let latest = existing.latest;
  // 恢复HTTP历史时可能已有新的WS消息，旧结果不能倒退会话预览。
  if (incoming.latest && (!latest || incoming.latest.id.toLowerCase() > latest.id.toLowerCase())) {
    latest = incoming.latest;
  }
  if (nextName === existing.name && latest === existing.latest) return previous;
  return { ...previous, [incoming.id]: { ...existing, name: nextName, ...(latest ? { latest } : {}) } };
}

