import { ListConversationsResponse } from '../types/im';
import { validateConversationPage } from './conversationPager';

export async function fetchUnreadCounts(
  userId: number, pages: number, signal: AbortSignal,
  fetchPage: (cursor: string, limit: number, signal: AbortSignal) => Promise<ListConversationsResponse>,
): Promise<Record<number, number>> {
  const counts: Record<number, number> = {};
  let cursor = '';
  for (let pageIndex = 0; pageIndex < pages; pageIndex++) {
    if (signal.aborted) throw Error('已取消');
    const page = await fetchPage(cursor, 20, signal);
    if (signal.aborted) throw Error('已取消');
    validateConversationPage(page, userId, cursor);
    for (const item of page.list) {
      if (!Number.isSafeInteger(item.unreadCount) || item.unreadCount < 0) throw Error('未读数据异常');
      counts[item.peerUserId] = item.unreadCount;
    }
    if (!page.hasMore) break;
    cursor = page.nextCursor;
  }
  return counts;
}
