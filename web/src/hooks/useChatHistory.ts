import { useCallback, useEffect, useRef, useState } from 'react';
import { listChatHistoryApi, listGroupHistoryApi } from '../api/im';
import { HistoryMessage } from '../types/im';
import { isValidHistoryPage } from '../lib/historyPage';

const PAGE_SIZE = 20;

export function useChatHistory(userId: number, peerId: number, groupId?: number) {
  const [records, setRecords] = useState<HistoryMessage[]>([]);
  const [loading, setLoading] = useState(true);
  const [initialized, setInitialized] = useState(false);
  const [hasMore, setHasMore] = useState(true);
  const [error, setError] = useState('');
  const cursor = useRef('');
  const more = useRef(true);
  const busy = useRef(false);
  const active = useRef<AbortController | null>(null);

  const rememberMessages = useCallback((items: HistoryMessage[]) => {
    if (!items.length) return;
    setRecords(previous => {
      const merged = new Map(previous.map(item => [item.id, item]));
      let changed = false;
      items.forEach(item => {
        const existing = merged.get(item.id);
        if (!existing || existing.sentAt !== item.sentAt || existing.content !== item.content) {
          merged.set(item.id, item);
          changed = true;
        }
      });
      return changed ? [...merged.values()].sort((a, b) => a.id.localeCompare(b.id)) : previous;
    });
  }, []);

  const loadMore = useCallback(async () => {
    if (busy.current || !more.current) return;
    const controller = new AbortController();
    active.current = controller;
    busy.current = true;
    setLoading(true);
    setError('');
    const beforeId = cursor.current;
    try {
      const page = await (groupId ? listGroupHistoryApi(groupId, beforeId, PAGE_SIZE, controller.signal)
        : listChatHistoryApi(peerId, beforeId, PAGE_SIZE, controller.signal));
      if (controller.signal.aborted) return;
      if (!isValidHistoryPage(page, userId, peerId, beforeId, groupId)) throw new Error('聊天历史格式异常，请检查历史查询服务');
      // HTTP分页和WebSocket可能包含同一消息，以服务器ID识别记录。
      setRecords(previous => {
        const merged = new Map(previous.map(item => [item.id, item]));
        page.list.forEach(item => merged.set(item.id, item));
        return [...merged.values()].sort((a, b) => a.id.localeCompare(b.id));
      });
      cursor.current = page.nextCursor;
      more.current = page.hasMore;
      setHasMore(page.hasMore);
      setInitialized(true);
    } catch (reason: unknown) {
      if (controller.signal.aborted) return;
      setError(typeof reason === 'object' && reason !== null && 'message' in reason
        ? String(reason.message) : '聊天历史加载失败，请稍后重试');
    } finally {
      if (active.current === controller && !controller.signal.aborted) {
        busy.current = false;
        setLoading(false);
      }
    }
  }, [userId, peerId, groupId]);

  useEffect(() => {
    active.current?.abort();
    busy.current = false;
    more.current = true;
    cursor.current = '';
    setRecords([]);
    setInitialized(false);
    setHasMore(true);
    setError('');
    void loadMore();
    return () => active.current?.abort();
  }, [loadMore]);

  return { records, loading, initialized, hasMore, error, loadMore, rememberMessages };
}
