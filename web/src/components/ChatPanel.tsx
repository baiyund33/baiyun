import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ChatEntry } from '../hooks/useChat';
import { useChatHistory } from '../hooks/useChatHistory';
import { HistoryMessage } from '../types/im';
import { useVisibleMessageRead } from '../hooks/useVisibleMessageRead';
import { isPersistedChatState, mergeChatEntry } from '../lib/chatState';

function formatDayDivider(timestamp: number): string {
  const date = new Date(timestamp * 1000);
  if (Number.isNaN(date.getTime())) return '';
  const now = new Date();
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const target = new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
  const diffDays = Math.round((today - target) / 86400000);
  if (diffDays === 0) return '今天';
  if (diffDays === 1) return '昨天';
  if (date.getFullYear() === now.getFullYear()) {
    return `${date.getMonth() + 1}月${date.getDate()}日`;
  }
  return `${date.getFullYear()}年${date.getMonth() + 1}月${date.getDate()}日`;
}

function formatClock(timestamp: number): string {
  const date = new Date(timestamp * 1000);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false });
}

function sameCalendarDay(a: number, b: number): boolean {
  const da = new Date(a * 1000);
  const db = new Date(b * 1000);
  return (
    da.getFullYear() === db.getFullYear() &&
    da.getMonth() === db.getMonth() &&
    da.getDate() === db.getDate()
  );
}

function StatusGlyph({ kind }: { kind: 'clock' | 'check' | 'double' | 'alert' }) {
  if (kind === 'clock') {
    return (
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
        <circle cx="12" cy="12" r="9" />
        <path d="M12 7v5l3 2" />
      </svg>
    );
  }
  if (kind === 'check') {
    return (
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.1" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M5 13l4 4L19 7" />
      </svg>
    );
  }
  if (kind === 'double') {
    return (
      <svg width="15" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M2.5 13l4 4L16 7.5" />
        <path d="M8.5 13l4 4L22 7.5" />
      </svg>
    );
  }
  return (
    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.1" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <circle cx="12" cy="12" r="9.5" />
      <line x1="12" y1="8" x2="12" y2="12.5" />
      <line x1="12" y1="16" x2="12.01" y2="16" />
    </svg>
  );
}

export function ChatPanel({
  userId,
  peer,
  messages,
  connected,
  sending,
  onSend,
  onLatestMessage,
  onRead,
  groupId,
  memberNames,
  connectionStatus,
  onReconnect,
}: {
  userId: number;
  peer: { id: number; name: string };
  messages: ChatEntry[];
  connected: boolean;
  sending: boolean;
  onSend: (id: number, content: string) => boolean;
  onLatestMessage?: (message: HistoryMessage) => void;
  onRead?: () => void;
  groupId?: number;
  memberNames?: Record<number, string>;
  connectionStatus?: 'connecting' | 'connected' | 'disconnected';
  onReconnect?: () => void;
}) {
  const [draft, setDraft] = useState('');
  const [infoOpen, setInfoOpen] = useState(false);
  const history = useChatHistory(userId, peer.id, groupId);
  const viewport = useRef<HTMLDivElement>(null);
  const top = useRef<HTMLDivElement>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const stickToBottom = useRef(true);
  const anchor = useRef<{ key: string; offset: number } | null>(null);
  const lastLiveKey = useRef(0);
  const [awayFromBottom, setAwayFromBottom] = useState(false);
  const [newCount, setNewCount] = useState(0);

  const list = useMemo(() => {
    const merged = new Map<string, ChatEntry>();
    history.records.forEach((record, index) =>
      merged.set(record.id.toLowerCase(), {
        ...record,
        key: -(index + 1),
        state: record.fromUserId === userId ? 'history' : 'received',
      })
    );
    messages
      .filter(item =>
        groupId
          ? item.groupId === groupId
          : !item.groupId &&
            ((item.fromUserId === userId && item.toUserId === peer.id) ||
              (item.fromUserId === peer.id && item.toUserId === userId))
      )
      .forEach(item => {
        const old = item.id ? merged.get(item.id.toLowerCase()) : undefined;
        merged.set(item.id?.toLowerCase() || `local-${item.key}`, old ? mergeChatEntry(old, item) : item);
      });
    return [...merged.values()].sort(
      (a, b) => a.sentAt - b.sentAt || (a.id && b.id ? a.id.localeCompare(b.id) : a.key - b.key)
    );
  }, [history.records, messages, userId, peer.id, groupId]);

  const read = useVisibleMessageRead(userId, peer.id, list, viewport, onRead, !groupId);

  useEffect(() => {
    const latest = history.records.reduce<HistoryMessage | undefined>(
      (current, record) =>
        !current ||
        record.sentAt > current.sentAt ||
        (record.sentAt === current.sentAt && record.id > current.id)
          ? record
          : current,
      undefined
    );
    if (latest) onLatestMessage?.(latest);
  }, [history.records, onLatestMessage]);

  // 输入框随行数自适应平滑增高
  useEffect(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${Math.min(160, Math.max(44, el.scrollHeight))}px`;
  }, [draft]);

  const captureAnchor = useCallback(() => {
    const node = viewport.current;
    if (!node) return;
    const edge = node.getBoundingClientRect().top;
    const visible = Array.from(node.querySelectorAll<HTMLElement>('[data-message-key]')).find(
      item => item.getBoundingClientRect().bottom > edge
    );
    anchor.current = visible
      ? { key: visible.dataset.messageKey!, offset: visible.getBoundingClientRect().top - edge }
      : null;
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
    if (atBottom) {
      anchor.current = null;
      setNewCount(0);
    } else {
      captureAnchor();
    }
  }

  const loadOlder = useCallback(() => {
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
      const target = Array.from(node.querySelectorAll<HTMLElement>('[data-message-key]')).find(
        item => item.dataset.messageKey === saved.key
      );
      if (target) {
        node.scrollTop +=
          target.getBoundingClientRect().top - node.getBoundingClientRect().top - saved.offset;
      }
    }
  }, [list, history.loading, history.error, history.initialized]);

  useEffect(() => {
    history.rememberMessages(
      messages
        .filter(
          item =>
            !!item.id &&
            isPersistedChatState(item.state) &&
            (groupId
              ? item.groupId === groupId
              : !item.groupId &&
                ((item.fromUserId === userId && item.toUserId === peer.id) ||
                  (item.fromUserId === peer.id && item.toUserId === userId)))
        )
        .map(item => ({
          id: item.id!,
          fromUserId: item.fromUserId,
          toUserId: item.toUserId,
          content: item.content,
          sentAt: item.sentAt,
          groupId: item.groupId,
        }))
    );
  }, [messages, userId, peer.id, groupId, history.rememberMessages]);

  useEffect(() => {
    const incoming = messages.filter(
      item =>
        item.key > lastLiveKey.current &&
        (groupId
          ? item.groupId === groupId && item.fromUserId !== userId
          : item.fromUserId === peer.id && item.toUserId === userId && !item.groupId)
    );
    if (!stickToBottom.current && incoming.length) setNewCount(value => value + incoming.length);
    lastLiveKey.current = Math.max(lastLiveKey.current, ...messages.map(item => item.key));
  }, [messages, peer.id, userId, groupId]);

  useEffect(() => {
    if (
      !history.initialized ||
      history.loading ||
      history.error ||
      !history.hasMore ||
      !top.current ||
      !viewport.current ||
      typeof IntersectionObserver === 'undefined'
    ) {
      return;
    }
    const observer = new IntersectionObserver(
      entries => {
        if (entries.some(entry => entry.isIntersecting)) loadOlder();
      },
      { root: viewport.current, rootMargin: '60px 0px 0px 0px' }
    );
    observer.observe(top.current);
    return () => observer.disconnect();
  }, [history.initialized, history.loading, history.error, history.hasMore, loadOlder]);

  function send() {
    if (onSend(peer.id, draft)) {
      setDraft('');
      scrollBottom();
    }
  }

  const charCount = Array.from(draft).length;
  const canSend = connected && !sending && Boolean(draft.trim()) && charCount <= 1000;
  const stateDescriptions: Record<ChatEntry['state'], string> = {
    pending: '等待服务器返回',
    accepted: '消息已受理，等待服务器保存',
    stored: '服务器已保存，尚未确认在线推送',
    forwarded: groupId ? '已保存并向在线成员推送' : '已送达，等待对方查看',
    received: '已接收',
    history: '历史消息 · 服务器已保存',
    failed: '发送失败',
    unknown: '发送结果未确认，请先核对历史记录',
  };

  return (
    <section className="chat-panel" aria-label={`与${peer.name}聊天`}>
      {/* 1. 单一清爽会话顶栏（仅私聊显示；群聊由 GroupWorkspace 统一工具栏承载） */}
      {!groupId && (
        <header className="chat-peer">
          <div className="chat-peer-main">
            <span className={`chat-peer-avatar avatar-tone-${peer.id % 6}`} aria-hidden="true">
              {Array.from(peer.name)[0]?.toUpperCase() || '友'}
            </span>
            <div className="chat-peer-identity">
              <strong>{peer.name}</strong>
              <span className="chat-peer-sub">用户 #{peer.id}</span>
            </div>
          </div>

          <div className="chat-peer-actions">
            {connectionStatus && (
              connectionStatus === 'disconnected' && onReconnect ? (
                <button
                  type="button"
                  className="chat-conn-pill is-disconnected"
                  onClick={onReconnect}
                  title="点击重新建立聊天连接"
                >
                  <i />已断开 · 重连
                </button>
              ) : (
                <span className={`chat-conn-pill is-${connectionStatus}`} role="status">
                  <i />
                  {connectionStatus === 'connected' ? '在线通道正常' : '连接中…'}
                </span>
              )
            )}
            <button
              type="button"
              className={`chat-info-toggle ${infoOpen ? 'active' : ''}`}
              aria-expanded={infoOpen}
              aria-label="会话信息"
              title="会话信息"
              onClick={() => setInfoOpen(open => !open)}
            >
              <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <circle cx="12" cy="12" r="9.5" />
                <line x1="12" y1="16" x2="12" y2="11.5" />
                <line x1="12" y1="8.2" x2="12.01" y2="8.2" />
              </svg>
            </button>
          </div>
        </header>
      )}

      <div className="chat-body-layout">
        <div className="chat-stream-shell">
          {read.error && (
            <div className="chat-connection-banner" role="status">
              <span>{read.error}</span>
              <button type="button" onClick={read.retry}>重试同步已读</button>
            </div>
          )}

          {/* 2. 居中易读消息流 */}
          <div
            ref={viewport}
            onScroll={trackScroll}
            className="chat-history"
            role="log"
            aria-label="聊天消息"
            aria-live="polite"
            aria-busy={history.loading}
          >
            <div className="chat-history-inner">
              <div ref={top} className="chat-history-status">
                {history.loading && (
                  <span role="status">
                    {history.initialized ? '正在加载更早消息…' : '正在加载聊天历史…'}
                  </span>
                )}
                {history.error && (
                  <div role="alert">
                    <span>{history.error}</span>
                    <button type="button" onClick={loadOlder}>重试</button>
                  </div>
                )}
                {!history.loading && !history.error && history.initialized && (
                  history.hasMore ? (
                    <button type="button" onClick={loadOlder}>加载更早消息</button>
                  ) : (
                    <span>{list.length ? '已显示全部聊天记录' : ''}</span>
                  )
                )}
              </div>

              {!list.length && !history.loading && !history.error && (
                <div className="chat-empty">
                  <span className={`chat-empty-avatar avatar-tone-${peer.id % 6}`} aria-hidden="true">
                    {Array.from(peer.name)[0]?.toUpperCase() || '友'}
                  </span>
                  <strong>与 {peer.name} 开始对话</strong>
                  <p>发一句问候，消息会实时送达并安全存档。</p>
                </div>
              )}

              {list.map((item, idx) => {
                const prev = list[idx - 1];
                const next = list[idx + 1];
                const mine = item.fromUserId === userId;
                const showDayDivider = !prev || !sameCalendarDay(prev.sentAt, item.sentAt);
                const samePrev =
                  !showDayDivider &&
                  prev &&
                  prev.fromUserId === item.fromUserId &&
                  item.sentAt - prev.sentAt <= 180;
                const sameNext =
                  next &&
                  sameCalendarDay(item.sentAt, next.sentAt) &&
                  next.fromUserId === item.fromUserId &&
                  next.sentAt - item.sentAt <= 180;

                const clusterClass =
                  !samePrev && !sameNext
                    ? 'cluster-solo'
                    : !samePrev && sameNext
                      ? 'cluster-first'
                      : samePrev && sameNext
                        ? 'cluster-middle'
                        : 'cluster-last';

                const senderName = mine
                  ? '我'
                  : groupId
                    ? memberNames?.[item.fromUserId] || `用户 ${item.fromUserId}`
                    : peer.name;

                const isReadByPeer = !groupId && mine && Boolean(item.readAt && item.readAt > 0);
                const isReadSynced =
                  !groupId &&
                  !mine &&
                  item.id &&
                  Boolean((item.readAt && item.readAt > 0) || read.confirmed.has(item.id.toLowerCase()));
                const isErrorState = item.state === 'failed' || item.state === 'unknown';
                const showFooter = !sameNext || isErrorState || item.state === 'pending';

                const tooltipParts = [
                  `${senderName} · ${new Date(item.sentAt * 1000).toLocaleString('zh-CN')}`,
                  stateDescriptions[item.state],
                  isReadByPeer ? '对方已读' : isReadSynced ? '已同步阅读状态' : '',
                  item.id ? `ID: ${item.id}` : '',
                ].filter(Boolean);

                return (
                  <div key={item.id || `local-${item.key}`} className="chat-row-wrap">
                    {showDayDivider && (
                      <div className="chat-day-divider" role="separator">
                        <span>{formatDayDivider(item.sentAt)}</span>
                      </div>
                    )}

                    <article
                      data-message-key={item.id || `local-${item.key}`}
                      className={`chat-message ${mine ? 'mine' : 'theirs'} ${clusterClass}`}
                    >
                      {!mine && (
                        <div className="chat-msg-gutter" aria-hidden="true">
                          {!samePrev && (
                            <span className={`chat-msg-avatar avatar-tone-${item.fromUserId % 6}`}>
                              {Array.from(senderName)[0]?.toUpperCase() || '友'}
                            </span>
                          )}
                        </div>
                      )}

                      <div className="chat-msg-stack">
                        {groupId && !mine && !samePrev && (
                          <div className={`chat-sender-name sender-tone-${item.fromUserId % 6}`}>
                            {senderName}
                          </div>
                        )}

                        <div
                          className={`chat-bubble ${isErrorState ? 'is-error' : ''}`}
                          data-read-id={item.id?.toLowerCase()}
                          title={tooltipParts.join('\n')}
                        >
                          {item.content}
                        </div>

                        {isErrorState && (
                          <div className="chat-msg-error" role="status">
                            <StatusGlyph kind="alert" />
                            <span>{item.error || stateDescriptions[item.state]}</span>
                          </div>
                        )}

                        <div className={`chat-msg-foot ${showFooter ? 'is-visible' : ''}`}>
                          <time dateTime={new Date(item.sentAt * 1000).toISOString()}>
                            {formatClock(item.sentAt)}
                          </time>

                          {mine && !isErrorState && (
                            <span
                              className={`chat-msg-status ${isReadByPeer ? 'is-read' : ''}`}
                              title={tooltipParts.join('\n')}
                            >
                              {item.state === 'pending' && (
                                <>
                                  <StatusGlyph kind="clock" />
                                  <span>发送中</span>
                                </>
                              )}
                              {item.state === 'accepted' && <StatusGlyph kind="check" />}
                              {(item.state === 'stored' ||
                                item.state === 'forwarded' ||
                                item.state === 'history') && (
                                <>
                                  <StatusGlyph kind={isReadByPeer || item.state === 'forwarded' ? 'double' : 'check'} />
                                  {isReadByPeer && <span>已读</span>}
                                </>
                              )}
                            </span>
                          )}
                        </div>
                      </div>
                    </article>
                  </div>
                );
              })}
            </div>
          </div>

          {/* 3. 悬浮回到底部胶囊 */}
          {awayFromBottom && (
            <button className="chat-jump-bottom" type="button" onClick={scrollBottom}>
              {newCount > 0 && <span className="chat-jump-badge">{newCount}</span>}
              <span>{newCount > 0 ? '条新消息' : '回到底部'}</span>
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="m6 9 6 6 6-6" />
              </svg>
            </button>
          )}

          {/* 4. 居中悬浮输入舱 */}
          <div className="chat-composer-dock">
            <form
              className="chat-composer"
              onSubmit={event => {
                event.preventDefault();
                send();
              }}
            >
              <textarea
                ref={textareaRef}
                rows={1}
                aria-label="消息内容"
                placeholder={`给 ${peer.name} 发消息…`}
                value={draft}
                onChange={event => setDraft(event.target.value)}
                onKeyDown={event => {
                  if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
                    event.preventDefault();
                    if (connected && !sending) send();
                  }
                }}
              />
              <div className="chat-composer-footer">
                <span className="chat-composer-hint">Enter 发送 · Shift+Enter 换行</span>
                <div className="chat-composer-right">
                  {charCount > 0 && (
                    <span
                      className={`chat-char-count ${
                        charCount > 1000 ? 'is-over' : charCount > 850 ? 'is-warn' : ''
                      }`}
                    >
                      {charCount} / 1000
                    </span>
                  )}
                  <button
                    type="submit"
                    className={`chat-send-btn ${canSend ? 'is-ready' : ''}`}
                    disabled={!canSend}
                    aria-label={sending ? '等待返回' : '发送消息'}
                  >
                    <span>{sending ? '发送中' : '发送'}</span>
                    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <path d="M12 19V5" />
                      <path d="m5 12 7-7 7 7" />
                    </svg>
                  </button>
                </div>
              </div>
            </form>
          </div>
        </div>

        {/* 5. 可选右侧会话信息抽屉（收纳历史与已读说明，保持主聊天面纯净） */}
        {!groupId && infoOpen && (
          <aside className="chat-info-drawer" aria-label="会话信息">
            <div className="chat-info-card">
              <span className={`chat-info-avatar avatar-tone-${peer.id % 6}`} aria-hidden="true">
                {Array.from(peer.name)[0]?.toUpperCase() || '友'}
              </span>
              <h3>{peer.name}</h3>
              <p>用户 ID · #{peer.id}</p>
            </div>
            <dl className="chat-info-facts">
              <div>
                <dt>已加载消息</dt>
                <dd>{list.length} 条</dd>
              </div>
              <div>
                <dt>通道状态</dt>
                <dd>{connected ? '实时连接中' : '未连接'}</dd>
              </div>
            </dl>
            <div className="chat-info-tips">
              <h4>说明</h4>
              <p>向上滚动至顶部可继续加载历史消息；悬停任意消息气泡可查看精确时间与服务器投递编号。</p>
            </div>
          </aside>
        )}
      </div>
    </section>
  );
}
