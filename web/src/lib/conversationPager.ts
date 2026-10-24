import type { Conversation, ListConversationsResponse } from '../types/im';
import { isHistoryMessageForUser } from './recentConversations';

export const CONVERSATION_PAGE_SIZE = 20;
export interface ConversationPageState {
  loading: boolean;
  initialized: boolean;
  hasMore: boolean;
  error: string;
}
type FetchPage = (beforeId: string, limit: number, signal: AbortSignal) => Promise<ListConversationsResponse>;

// 同时核对消息归属和游标推进，防止异常响应造成串号展示或无限请求同一页。
export function validateConversationPage(value: ListConversationsResponse, userId: number, beforeId: string): void {
  if (!value || !Array.isArray(value.list) || value.list.length > CONVERSATION_PAGE_SIZE ||
    typeof value.hasMore !== 'boolean' || typeof value.nextCursor !== 'string') throw Error('会话列表格式异常');
  let previousId = beforeId.toLowerCase();
  const peers = new Set<number>();
  for (const item of value.list) {
    if (!item || !Number.isSafeInteger(item.peerUserId) || item.peerUserId <= 0 || item.peerUserId === userId ||
      typeof item.name !== 'string' || item.name.length > 128 ||
      item.conversationId !== [userId, item.peerUserId].sort((a, b) => a - b).join('_') ||
      !isHistoryMessageForUser(item.lastMessage, userId, item.peerUserId) || peers.has(item.peerUserId)) {
      throw Error('会话列表数据异常');
    }
    const id = item.lastMessage.id.toLowerCase();
    if (previousId && id >= previousId) throw Error('会话分页顺序异常');
    previousId = id;
    peers.add(item.peerUserId);
  }
  if (value.hasMore ? (!value.list.length || value.nextCursor.toLowerCase() !== previousId) : value.nextCursor !== '') {
    throw Error('会话分页游标异常');
  }
}

// 每次仅取一页；刷新/退出取消旧请求，即使旧请求忽略 abort，也不能回写新列表。
export function createConversationPager(
  userId: number, fetchPage: FetchPage,
  onPage: (list: Conversation[], replace: boolean) => void,
  onState: (state: ConversationPageState) => void,
) {
  let cursor = '';
  let disposed = false;
  let active: AbortController | undefined;
  let state: ConversationPageState = { loading: false, initialized: false, hasMore: true, error: '' };
  const publish = (change: Partial<ConversationPageState>) => {
    state = { ...state, ...change };
    onState(state);
  };
  async function loadMore() {
    if (disposed || active || !state.hasMore) return;
    const request = new AbortController();
    active = request;
    const first = cursor === '';
    publish({ loading: true, error: '' });
    try {
      const page = await fetchPage(cursor, CONVERSATION_PAGE_SIZE, request.signal);
      if (disposed || active !== request) return;
      validateConversationPage(page, userId, cursor);
      onPage(page.list, first);
      cursor = page.nextCursor.toLowerCase();
      publish({ initialized: true, hasMore: page.hasMore });
    } catch (reason) {
      if (disposed || active !== request) return;
      const detail = reason && typeof reason === 'object' && 'message' in reason && typeof reason.message === 'string'
        ? reason.message : '请检查登录状态和 IM 服务连接';
      publish({ error: `会话加载失败：${detail}` });
    } finally {
      if (!disposed && active === request) {
        active = undefined;
        publish({ loading: false });
      }
    }
  }
  function reload() {
    if (disposed) return;
    active?.abort();
    active = undefined;
    cursor = '';
    // 保留旧列表展示到新首页成功，刷新失败也不清空已有会话。
    publish({ loading: false, hasMore: true, error: '' });
    return loadMore();
  }
  return {
    loadMore, reload,
    dispose() { disposed = true; active?.abort(); active = undefined; },
  };
}
