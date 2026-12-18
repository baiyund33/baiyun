import { useCallback, useEffect, useRef, useState } from 'react';
import { listConversationsApi } from '../api/im';
import { FriendInfo } from '../types/social';
import { HistoryMessage } from '../types/im';
import {
  isHistoryMessageForUser, mergeRecentConversation, readRecentConversations,
  writeRecentConversations,
} from '../lib/recentConversations';
import { createConversationPager, ConversationPageState } from '../lib/conversationPager';
import { useUnreadCounts } from './useUnreadCounts';

// Workspace 按账号挂载；会话缓存也按账号保存，退出时取消旧账号的恢复请求。
export function useRecentConversations(userId: number) {
  const [items, setItems] = useState(() => readRecentConversations(userId));
  const [page, setPage] = useState<ConversationPageState>({ loading: true, initialized: false, hasMore: true, error: '' });
  const [serverIds, setServerIds] = useState<Set<number> | null>(null);
  const [localIds, setLocalIds] = useState<Set<number>>(() => new Set());
  const pager = useRef<ReturnType<typeof createConversationPager>>();
  const knownNames = useRef<Record<number, string>>({});
  const [loadedPages, setLoadedPages] = useState(0);
  const unread = useUnreadCounts(userId, loadedPages);

  const rememberNames = useCallback((friends: FriendInfo[]) => {
    friends.forEach(friend => {
      if (friend.name) knownNames.current[friend.friendUserId] = friend.name;
    });
    setItems(previous => friends.reduce((next, friend) => {
      const current = next[friend.friendUserId];
      return current && friend.name
        ? mergeRecentConversation(next, { ...current, name: friend.name }) : next;
    }, previous));
  }, []);

  const rememberMessages = useCallback((messages: HistoryMessage[]) => {
    const valid = messages.filter(message => isHistoryMessageForUser(message, userId));
    setLocalIds(previous => {
      const ids = valid.map(message => message.fromUserId === userId ? message.toUserId : message.fromUserId);
      return ids.some(id => !previous.has(id)) ? new Set([...previous, ...ids]) : previous;
    });
    setItems(previous => valid.reduce((next, message) => {
      const id = message.fromUserId === userId ? message.toUserId : message.fromUserId;
      return mergeRecentConversation(next, {
        id, name: knownNames.current[id] || next[id]?.name || `用户 ${id}`, openedAt: 0, latest: message,
      });
    }, previous));
  }, [userId]);

  const rememberMessage = useCallback((message: HistoryMessage) => {
    rememberMessages([message]);
  }, [rememberMessages]);

  const openConversation = useCallback((id: number, name: string) => {
    if (!Number.isSafeInteger(id) || id <= 0 || id === userId) return;
    setLocalIds(previous => previous.has(id) ? previous : new Set(previous).add(id));
    setItems(previous => mergeRecentConversation(previous, {
      id, name, openedAt: Date.now(),
    }));
  }, [userId]);

  useEffect(() => {
    writeRecentConversations(userId, items);
  }, [userId, items]);

  useEffect(() => {
    const current = createConversationPager(userId, listConversationsApi, (list, replace) => {
      setLoadedPages(previous => replace ? 1 : previous + 1);
      setItems(previous => list.reduce((next, item) => mergeRecentConversation(next, {
        id: item.peerUserId, name: item.name, latest: item.lastMessage, openedAt: 0,
      }), previous));
      setServerIds(previous => {
        const next = new Set(replace ? [] : previous);
        list.forEach(item => next.add(item.peerUserId));
        return next;
      });
    }, setPage);
    pager.current = current;
    void current.loadMore();
    return () => { current.dispose(); if (pager.current === current) pager.current = undefined; };
  }, [userId]);

  const reload = useCallback(() => { void pager.current?.reload(); }, []);
  const loadMore = useCallback(() => { void pager.current?.loadMore(); }, []);
  // 首页同步成功后按服务端分页展示；未加载的旧缓存不会冒充已返回的会话。
  // 本次打开或收到消息的会话仍保留，不被分页/刷新期间的旧快照隐藏。
  const visibleItems = serverIds === null ? items : Object.fromEntries(Object.entries(items)
    .filter(([id]) => serverIds.has(Number(id)) || localIds.has(Number(id))));
  return { items: visibleItems, ...page, reload, loadMore, openConversation, rememberMessage, rememberMessages, rememberNames,
    unreadCounts: unread.counts, unreadError: unread.error, refreshUnread: unread.refresh };
}
