import type { ChatEntry } from '../hooks/useChat';

type ChatState = ChatEntry['state'];
const rank: Record<ChatState, number> = {
  pending: 0, failed: 1, unknown: 1, accepted: 2,
  stored: 3, received: 3, history: 3, forwarded: 4,
};

export function mergeChatState(current: ChatState, incoming: ChatState): ChatState {
  return rank[incoming] > rank[current] ? incoming : current;
}

export function isPersistedChatState(state: ChatState): boolean {
  return state === 'stored' || state === 'forwarded' || state === 'received' || state === 'history';
}

export function isSameChatMessage(a: ChatEntry, b: ChatEntry): boolean {
  return a.id?.toLowerCase() === b.id?.toLowerCase() && a.fromUserId === b.fromUserId &&
    a.toUserId === b.toUserId && (a.groupId || 0) === (b.groupId || 0) &&
    a.content === b.content && a.sentAt === b.sentAt;
}

// 调用方负责确认属于同一消息；历史证据和最终通知都不能被受理结果降级。
export function mergeChatEntry(current: ChatEntry, incoming: ChatEntry): ChatEntry {
  const state = mergeChatState(current.state, incoming.state);
  return {
    ...current, ...incoming, key: current.key, state,
    readAt: Math.max(current.readAt || 0, incoming.readAt || 0),
    error: isPersistedChatState(state) ? undefined
      : state === incoming.state ? incoming.error : current.error,
  };
}
