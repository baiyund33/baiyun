import { useEffect, useRef } from 'react';

export interface ConversationSummary {
  id: number;
  name: string;
  preview: string;
  sentAt?: number;
  unread: number;
}

function formatConversationTime(timestamp?: number) {
  if (typeof timestamp !== 'number' || !Number.isFinite(timestamp) || timestamp <= 0) return;
  const date = new Date(timestamp * 1000);
  if (Number.isNaN(date.getTime())) return;
  const now = new Date();
  const time = date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false });
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  let label = date.toLocaleDateString('zh-CN', {
    ...(date.getFullYear() !== now.getFullYear() ? { year: 'numeric' as const } : {}),
    month: '2-digit', day: '2-digit',
  });
  if (date.toDateString() === now.toDateString()) label = time;
  else if (date.toDateString() === yesterday.toDateString()) label = `昨天 ${time}`;
  return { label, dateTime: date.toISOString(), title: date.toLocaleString('zh-CN') };
}

export function ConversationList({ conversations, selectedId, searching, loading = false, initialized = false,
  hasMore = false, error = '', onRetry, onLoadMore, onSelect, onShowContacts }: {
  conversations: ConversationSummary[];
  selectedId?: number;
  searching: boolean;
  loading?: boolean;
  initialized?: boolean;
  hasMore?: boolean;
  error?: string;
  onRetry?: () => void;
  onLoadMore?: () => void;
  onSelect: (id: number, name: string) => void;
  onShowContacts: () => void;
}) {
  const scrollRoot = useRef<HTMLDivElement>(null);
  const sentinel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!hasMore || loading || error || searching || !initialized || !onLoadMore ||
      !scrollRoot.current || !sentinel.current || typeof IntersectionObserver === 'undefined') return;
    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) onLoadMore();
    }, { root: scrollRoot.current, rootMargin: '0px 0px 100px 0px' });
    observer.observe(sentinel.current);
    return () => observer.disconnect();
  }, [hasMore, loading, error, searching, initialized, onLoadMore, conversations.length]);
  return <div ref={scrollRoot} className="chat-conversations" aria-label="最近会话" aria-busy={loading}>
    {loading && !initialized && <div className="chat-conversations-status" role="status">正在同步最近会话…</div>}
    {error && <div className="chat-conversations-status chat-conversations-error" role="status">
      <span>{error}</span><button type="button" onClick={onRetry} disabled={loading}>重试</button>
    </div>}
    {conversations.length > 0 ? <ul className="chat-conversation-list">
      {conversations.map(conversation => {
        const time = formatConversationTime(conversation.sentAt);
        return <li key={conversation.id}>
        <button type="button" className={`chat-conversation ${selectedId === conversation.id ? 'active' : ''}`}
          aria-current={selectedId === conversation.id ? 'true' : undefined}
          aria-label={`${conversation.name}${conversation.unread > 0 ? `，${conversation.unread}条未读` : ''}`}
          onClick={() => onSelect(conversation.id, conversation.name)}>
          <span className={`chat-conversation-avatar avatar-tone-${conversation.id % 6}`} aria-hidden="true">
            {Array.from(conversation.name)[0]?.toUpperCase() || '友'}
          </span>
          <span className="chat-conversation-body">
            <span className="chat-conversation-top">
              <strong className="chat-conversation-name" title={conversation.name}>{conversation.name}</strong>
              {time && <time className="chat-conversation-time" dateTime={time.dateTime} title={time.title}>
                {time.label}
              </time>}
            </span>
            <span className="chat-conversation-bottom">
              <span className="chat-conversation-preview" title={conversation.preview}>{conversation.preview}</span>
              {conversation.unread > 0 && <span className="chat-conversation-unread" aria-hidden="true">
                {conversation.unread > 99 ? '99+' : conversation.unread}
              </span>}
            </span>
          </span>
        </button>
      </li>;
      })}
    </ul> : !loading && !error ? <div className="chat-conversations-empty" role="status">
      <p>{searching ? '没有找到相关会话' : '暂无会话'}</p>
      <span>{searching ? '试试昵称、用户ID或消息内容' : '从联系人中选择好友，开始聊天'}</span>
      {!searching && <button type="button" className="chat-conversations-contacts" onClick={onShowContacts}>查看联系人</button>}
    </div> : null}
    {searching && <div className="chat-conversations-status">仅搜索已加载的会话</div>}
    <div ref={sentinel} className="chat-conversations-page" role="status">
      {loading && initialized ? '正在加载会话…' : !error && initialized && hasMore ?
        <button type="button" onClick={onLoadMore}>加载更多会话</button> :
        !error && initialized && conversations.length > 0 && !hasMore ? '已到会话列表底部' : null}
    </div>
  </div>;
}
