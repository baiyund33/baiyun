import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ChatEntry } from '../hooks/useChat';
import { useChatHistory } from '../hooks/useChatHistory';
import { HistoryMessage } from '../types/im';
import { useVisibleMessageRead } from '../hooks/useVisibleMessageRead';
import { isPersistedChatState, mergeChatEntry } from '../lib/chatState';

export function ChatPanel({ userId, peer, messages, connected, sending, onSend, onLatestMessage, onRead, groupId, memberNames }: {
  userId: number; peer: { id: number; name: string }; messages: ChatEntry[];
  connected: boolean; sending: boolean; onSend: (id: number, content: string) => boolean;
  onLatestMessage?: (message: HistoryMessage) => void;
  onRead?: () => void;
  groupId?: number;
  memberNames?: Record<number, string>;
}) {
  const [draft, setDraft] = useState('');
  const history = useChatHistory(userId, peer.id, groupId);
  const viewport = useRef<HTMLDivElement>(null);
  const top = useRef<HTMLDivElement>(null);
  const stickToBottom = useRef(true);
  const anchor = useRef<{ key: string; offset: number } | null>(null);
  const lastLiveKey = useRef(0);
  const [awayFromBottom, setAwayFromBottom] = useState(false);
  const [newCount, setNewCount] = useState(0);
  const list = useMemo(() => {
    const merged = new Map<string, ChatEntry>();
    history.records.forEach((record, index) => merged.set(record.id.toLowerCase(), {
      ...record, key: -(index + 1), state: record.fromUserId === userId ? 'history' : 'received',
    }));
    // 历史证明已经保存；实时通知可以补充推送状态，受理结果不能降级它。
    messages.filter(item => groupId ? item.groupId === groupId : !item.groupId &&
      ((item.fromUserId === userId && item.toUserId === peer.id) ||
      (item.fromUserId === peer.id && item.toUserId === userId)))
      .forEach(item => {
        const old = item.id ? merged.get(item.id.toLowerCase()) : undefined;
        merged.set(item.id?.toLowerCase() || `local-${item.key}`, old ? mergeChatEntry(old, item) : item);
      });
    return [...merged.values()].sort((a, b) => a.sentAt - b.sentAt ||
      (a.id && b.id ? a.id.localeCompare(b.id) : a.key - b.key));
  }, [history.records, messages, userId, peer.id, groupId]);
  const read = useVisibleMessageRead(userId, peer.id, list, viewport, onRead, !groupId);

  useEffect(() => {
    const latest = history.records.reduce<HistoryMessage | undefined>((current, record) =>
      !current || record.sentAt > current.sentAt ||
      (record.sentAt === current.sentAt && record.id > current.id) ? record : current, undefined);
    if (latest) onLatestMessage?.(latest);
  }, [history.records, onLatestMessage]);

  const captureAnchor = useCallback(() => {
    const node = viewport.current;
    if (!node) return;
    const edge = node.getBoundingClientRect().top;
    const visible = Array.from(node.querySelectorAll<HTMLElement>('[data-message-key]'))
      .find(item => item.getBoundingClientRect().bottom > edge);
    anchor.current = visible ? { key: visible.dataset.messageKey!, offset: visible.getBoundingClientRect().top - edge } : null;
  }, []);

  function scrollBottom() {
    stickToBottom.current = true;
    anchor.current = null;
    setAwayFromBottom(false);
    setNewCount(0);
    const node = viewport.current;
    if (node) node.scrollTop = node.scrollHeight;
  }

  function trackScroll() {
    const node = viewport.current;
    if (!node) return;
    const atBottom = node.scrollHeight - node.scrollTop - node.clientHeight < 48;
    stickToBottom.current = atBottom;
    setAwayFromBottom(!atBottom);
    if (atBottom) { anchor.current = null; setNewCount(0); }
    else captureAnchor();
  }

  const loadOlder = useCallback(() => {
    // 保持首个可见消息的位置，不使用新增内容总高度，避免并发新消息影响定位。
    captureAnchor();
    if (anchor.current) stickToBottom.current = false;
    void history.loadMore();
  }, [captureAnchor, history.loadMore]);

  useLayoutEffect(() => {
    const node = viewport.current;
    if (!node) return;
    if (stickToBottom.current) node.scrollTop = node.scrollHeight;
    else if (anchor.current) {
      const saved = anchor.current;
      const target = Array.from(node.querySelectorAll<HTMLElement>('[data-message-key]'))
        .find(item => item.dataset.messageKey === saved.key);
      if (target) node.scrollTop += target.getBoundingClientRect().top - node.getBoundingClientRect().top - saved.offset;
    }
  }, [list, history.loading, history.error, history.initialized]);

  useEffect(() => {
    // 当前会话保留已确认的实时消息，避免WS全局500条窗口淘汰正在阅读的记录。
    history.rememberMessages(messages.filter(item => !!item.id && isPersistedChatState(item.state) &&
      (groupId ? item.groupId === groupId : !item.groupId &&
        ((item.fromUserId === userId && item.toUserId === peer.id) ||
        (item.fromUserId === peer.id && item.toUserId === userId))))
      .map(item => ({ id: item.id!, fromUserId: item.fromUserId, toUserId: item.toUserId,
        content: item.content, sentAt: item.sentAt, groupId: item.groupId })));
  }, [messages, userId, peer.id, groupId, history.rememberMessages]);

  useEffect(() => {
    const incoming = messages.filter(item => item.key > lastLiveKey.current && (groupId
      ? item.groupId === groupId && item.fromUserId !== userId
      : item.fromUserId === peer.id && item.toUserId === userId && !item.groupId));
    if (!stickToBottom.current && incoming.length) setNewCount(value => value + incoming.length);
    lastLiveKey.current = Math.max(lastLiveKey.current, ...messages.map(item => item.key));
  }, [messages, peer.id, userId, groupId]);

  useEffect(() => {
    if (!history.initialized || history.loading || history.error || !history.hasMore ||
        !top.current || !viewport.current || typeof IntersectionObserver === 'undefined') return;
    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) loadOlder();
    }, { root: viewport.current, rootMargin: '60px 0px 0px 0px' });
    observer.observe(top.current);
    return () => observer.disconnect();
  }, [history.initialized, history.loading, history.error, history.hasMore, loadOlder]);

  function send() {
    if (onSend(peer.id, draft)) { setDraft(''); scrollBottom(); }
  }
  const labels = { pending: '等待服务器返回', accepted: '消息已受理，等待服务器保存', stored: '服务器已保存，尚未确认在线推送',
    forwarded: groupId ? '已保存，已向至少一条成员连接推送，未确认全员收到' : '服务器已保存并在线推送，未确认已读', received: '', history: '历史消息 · 服务器已保存', failed: '发送失败', unknown: '结果未确认' };
  return <section className="chat-panel" aria-label={`与${peer.name}聊天`}>
    <div className="chat-peer"><strong>{peer.name}</strong><span>{groupId ? '群 ID' : '用户 ID'} · {peer.id}</span></div>
    <p className="chat-storage-note">向上滚动查看更早消息 · {groupId ? '当前成员可查看群历史，群消息暂不提供逐成员已读状态' : '在线推送不代表对方已读'}</p>
    {read.error && <div className="chat-connection-banner" role="status"><span>{read.error}</span>
      <button type="button" onClick={read.retry}>重试同步已读</button></div>}
    <div ref={viewport} onScroll={trackScroll} className="chat-history" role="log" aria-label="聊天消息" aria-live="polite" aria-busy={history.loading}>
      <div ref={top} className="chat-history-status">
        {history.loading && <span role="status">{history.initialized ? '正在加载更早消息…' : '正在加载聊天历史…'}</span>}
        {history.error && <div role="alert"><span>{history.error}</span><button type="button" onClick={loadOlder}>重试</button></div>}
        {!history.loading && !history.error && history.initialized && (history.hasMore
          ? <button type="button" onClick={loadOlder}>加载更早消息</button>
          : <span>{list.length ? '没有更早的消息了' : '暂无聊天记录'}</span>)}
      </div>
      {!list.length && !history.loading && !history.error && <div className="chat-empty">发送一声问候吧</div>}
      {list.map(item => <article key={item.id || `local-${item.key}`} data-message-key={item.id || `local-${item.key}`} className={`chat-message ${item.fromUserId === userId ? 'mine' : ''}`}>
        <div className="chat-message-meta">{item.fromUserId === userId ? '我' : groupId ? memberNames?.[item.fromUserId] || `用户 ${item.fromUserId}` : peer.name} · {new Date(item.sentAt * 1000).toLocaleTimeString('zh-CN')}</div>
        <div className="chat-bubble" data-read-id={item.id?.toLowerCase()}>{item.content}</div>
        {item.id && <small className="chat-message-id" title={item.id}>消息 ID · {item.id}</small>}
        {!groupId && item.id && isPersistedChatState(item.state) && <small>{item.fromUserId === userId
          ? (item.readAt && item.readAt > 0 ? '对方已读' : '尚未确认对方已读')
          : ((item.readAt && item.readAt > 0) || read.confirmed.has(item.id.toLowerCase()) ? '已同步阅读状态' : '尚未同步阅读状态')}</small>}
        {labels[item.state] && <small className={item.state === 'failed' || item.state === 'unknown' ? 'chat-failure' : ''}>{item.error || labels[item.state]}</small>}
      </article>)}
    </div>
    {awayFromBottom && <button className="chat-jump-bottom" type="button" onClick={scrollBottom}>{newCount ? `${newCount}条新消息 · ` : ''}回到底部</button>}
    <form className="chat-composer" onSubmit={event => { event.preventDefault(); send(); }}>
      <textarea aria-label="消息内容" placeholder="输入消息，Enter发送，Shift+Enter换行" value={draft}
        onChange={event => setDraft(event.target.value)} onKeyDown={event => {
          if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
            event.preventDefault(); if (connected && !sending) send();
          }
        }} />
      <div className="chat-composer-footer"><span>Enter发送 · Shift+Enter换行 · {Array.from(draft).length}/1000</span>
        <button type="submit" disabled={!connected || sending || !draft.trim() || Array.from(draft).length > 1000}>{sending ? '等待返回…' : '发送'}</button></div>
    </form>
  </section>;
}
