import { useCallback, useEffect, useState } from 'react';
import { UserSession } from '../types/auth';
import { FriendInfo } from '../types/social';
import { FriendsList } from './FriendsList';
import { FriendApplication } from './FriendApplication';
import { ReceivedFriendApplications } from './ReceivedFriendApplications';
import { UserProfile } from './UserProfile';
import { FriendDetails } from './FriendDetails';
import { ChatPanel } from './ChatPanel';
import { ConversationList } from './ConversationList';
import { GroupWorkspace } from './GroupWorkspace';

import { useChat } from '../hooks/useChat';
import { isPersistedChatState } from '../lib/chatState';
import { useRecentConversations } from '../hooks/useRecentConversations';

import { openOrders, watchOrders } from '../inquiry/orders';
import { InquiryProduct } from '../inquiry/panel';
import { InquiryWorkspace } from './InquiryWorkspace';
import { HeiyaoLogoSvg } from './SvgIcons';

type View = 'contacts' | 'requests' | 'add' | 'profile' | 'messages' | 'groups' | 'inquiries';

function Icon({ name }: { name: 'contacts' | 'groups' | 'messages' | 'search' | 'logout' | 'plus' }) {
  const paths = {
    contacts: <><circle cx="12" cy="8" r="3.8" /><path d="M4.5 20.5v-1.8a7.5 7.5 0 0 1 15 0v1.8" /></>,
    groups: <><circle cx="9" cy="8" r="3.3" /><path d="M2.5 20.5v-1.8a6.5 6.5 0 0 1 13 0v1.8M16.8 5.5a3.5 3.5 0 0 1 0 6.8m2.2 2.4a5.5 5.5 0 0 1 2.5 4.8" /></>,
    messages: <path d="M21 11.2a8.8 8.8 0 0 1-8.8 8.8H7.8L3.5 21.5l1.1-5.2A8.8 8.8 0 1 1 21 11.2Z" />,
    search: <><circle cx="10.5" cy="10.5" r="6" /><path d="m15.5 15.5 5 5" /></>,
    logout: <><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" /><polyline points="16 17 21 12 16 7" /><line x1="21" y1="12" x2="9" y2="12" /></>,
    plus: <><line x1="12" y1="5" x2="12" y2="19" /><line x1="5" y1="12" x2="19" y2="12" /></>,
  };
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {paths[name]}
    </svg>
  );
}

export function DesktopWorkspace({ session, onUpdateSession, onLogout, notice, onUnread, inquiryTarget, active = true }: {
  session: UserSession;
  onUpdateSession: (session: UserSession) => void;
  onLogout: () => void;
  notice: string | null;
  onUnread?: (count:number,orders:boolean)=>void;
  inquiryTarget?: { product?: InquiryProduct };
  active?: boolean;
}) {
  const [view, setView] = useState<View>('messages');
  const [inquiryProduct, setInquiryProduct] = useState<InquiryProduct>();
  const [search, setSearch] = useState('');
  const [conversationSearch, setConversationSearch] = useState('');
  const [selected, setSelected] = useState<FriendInfo | null>(null);
  const [refreshVersion, setRefreshVersion] = useState(0);
  const [requestsVersion, setRequestsVersion] = useState(0);
  const [actionNotice, setActionNotice] = useState<string | null>(null);
  const chat = useChat(session);
  const [orderNotice, setOrderNotice] = useState(false);
  useEffect(() => watchOrders(session.id, setOrderNotice), [session.id]);
  const [inquiryNotice, setInquiryNotice] = useState(false);
  useEffect(() => {
    const notify = () => { if (!active || view !== 'inquiries') setInquiryNotice(true); };
    window.addEventListener('baiyun-inquiry', notify);
    return () => window.removeEventListener('baiyun-inquiry', notify);
    if (active && view === 'inquiries') setInquiryNotice(false);
  }, [view, active]);
  useEffect(() => {
    if (!inquiryTarget) return;
    setInquiryProduct(inquiryTarget.product);
    setInquiryNotice(false);
    setView('inquiries');
  }, [inquiryTarget]);

  const showInquiries = () => {
    setInquiryNotice(false);
    setInquiryProduct(undefined);
    setView('inquiries');
  };
  const recent = useRecentConversations(session.id);
  const [peer, setPeer] = useState<{ id: number; name: string } | null>(null);
  const [names, setNames] = useState<Record<number, string>>({});
  const { rememberMessages, rememberNames } = recent;

  useEffect(() => {
    rememberMessages(
      chat.messages
        .filter(message => !message.groupId && message.id && isPersistedChatState(message.state))
        .map(message => ({
          id: message.id!,
          fromUserId: message.fromUserId,
          toUserId: message.toUserId,
          content: message.content,
          sentAt: message.sentAt,
        }))
    );
  }, [chat.messages, rememberMessages]);

  const latest = new Map<number, (typeof chat.messages)[number]>();
  chat.messages.forEach(message => {
    if (message.groupId) return;
    const id = message.fromUserId === session.id ? message.toUserId : message.fromUserId;
    latest.set(id, message);
  });

  const query = conversationSearch.trim().toLocaleLowerCase();
  const allConversations = [...new Set([...latest.keys(), ...Object.keys(recent.items).map(Number)])]
    .map(id => {
      const live = latest.get(id);
      const stored = recent.items[id]?.latest;
      const historyProvesSaved = live && stored && live.id?.toLowerCase() === stored.id.toLowerCase() &&
        !isPersistedChatState(live.state);
      const message = live && !historyProvesSaved && (!stored || (live.id ? live.id.toLowerCase() >= stored.id.toLowerCase()
        : live.sentAt >= stored.sentAt)) ? live : stored;
      const state = message && 'state' in message ? message.state : undefined;
      const own = message?.fromUserId === session.id;
      const prefix = !own ? '' : state === 'pending' ? '[发送中] '
        : state === 'accepted' ? '[已受理] ' : state === 'failed' ? '[发送失败] ' : state === 'unknown' ? '[未确认] ' : '我：';
      return {
        id,
        name: recent.items[id]?.name || names[id] || `用户 ${id}`,
        preview: message ? `${prefix}${message.content.replace(/\s+/g, ' ')}` : '暂无消息',
        sentAt: message?.sentAt,
        unread: recent.unreadCounts[id] || 0,
        activity: message ? message.sentAt * 1000 : recent.items[id]?.openedAt || 0,
        messageId: message?.id?.toLowerCase(),
        key: message && 'key' in message ? message.key : 0,
      };
    })
    .sort((a, b) => (a.messageId && b.messageId ? b.messageId.localeCompare(a.messageId) : b.activity - a.activity)
      || b.key - a.key || a.id - b.id);

  const conversations = allConversations.filter(conversation => !query ||
    `${conversation.name} ${conversation.id} ${conversation.preview}`.toLocaleLowerCase().includes(query));

  function openChat(id: number, name: string) {
    setPeer({ id, name });
    setNames(previous => ({ ...previous, [id]: name }));
    recent.openConversation(id, name);
    setView('messages');
  }

  const rememberFriendNames = useCallback((friends: FriendInfo[]) => {
    rememberNames(friends);
    setNames(previous => {
      let changed = false;
      const next = { ...previous };
      friends.forEach(friend => {
        if (friend.name && next[friend.friendUserId] !== friend.name) {
          next[friend.friendUserId] = friend.name;
          changed = true;
        }
      });
      return changed ? next : previous;
    });
  }, [rememberNames]);

  const unread = allConversations.reduce((sum, item) => sum + item.unread, 0);
  useEffect(()=>{onUnread?.(unread + Number(inquiryNotice) + Number(orderNotice),orderNotice)}, [unread,inquiryNotice,orderNotice,onUnread]);
  const showConversations = view === 'messages' || view === 'profile';

  const openContacts = () => {
    setView('contacts');
    setSelected(null);
    setRefreshVersion(value => value + 1);
  };

  useEffect(() => {
    if (!actionNotice) return;
    const timer = setTimeout(() => setActionNotice(null), 4000);
    return () => clearTimeout(timer);
  }, [actionNotice]);

  const openRequests = () => {
    setView('requests');
    setRequestsVersion(value => value + 1);
  };

  useEffect(() => {
    const check = () => { if (Date.now() >= session.accessExpire * 1000) onLogout(); };
    check();
    const timer = setInterval(check, 1000);
    return () => clearInterval(timer);
  }, [session.accessExpire, onLogout]);

  const titles = {
    contacts: selected?.name || '联系人',
    requests: '好友通知',
    add: '添加好友',
    profile: '个人资料',
    messages: peer?.name || '消息',
    groups: '群聊',
    inquiries: '商品咨询',
  };

  const showContentHeading = view !== 'groups' && !(view === 'messages' && peer);
  const statusLabel =
    chat.status === 'connected' ? '聊天已连接' : chat.status === 'connecting' ? '正在连接…' : '连接已断开（点击重连）';

  return (
    <div className="desktop-workspace">
      {(actionNotice || notice) && (
        <div className="desktop-notice" role="status">{actionNotice || notice}</div>
      )}

      <div className={`desktop-body ${view === 'groups' ? 'desktop-body-groups' : ''}`}>
        {/* 1. 全高深墨导航轨：整合品牌云标、功能切换、在线状态与个人头像 */}
        <nav className="desktop-rail" aria-label="消息导航">
          <button
            type="button"
            className="rail-brand-btn"
            aria-label="会话首页"
            title="黑曜消息"
            onClick={() => { setView('messages'); recent.reload(); }}
          >
            <HeiyaoLogoSvg size={26} />
          </button>

          <div className="rail-nav-group">
            <button
              type="button"
              aria-label={`消息${unread ? `，${unread}条未读` : ''}`}
              title="消息"
              className={`rail-btn-messages ${view === 'messages' ? 'active' : ''}`}
              onClick={() => { setView('messages'); recent.reload(); }}
            >
              <Icon name="messages" />
              {unread > 0 && <span className="chat-unread">{unread > 99 ? '99+' : unread}</span>}
            </button>
            <button
              type="button"
              aria-label="联系人"
              title="联系人"
              className={`rail-btn-contacts ${['contacts', 'requests', 'add'].includes(view) ? 'active' : ''}`}
              onClick={openContacts}
            >
              <Icon name="contacts" />
            </button>
            <button
              type="button"
              aria-label="群聊"
              title="群聊"
              className={`rail-btn-groups ${view === 'groups' ? 'active' : ''}`}
              onClick={() => setView('groups')}
            >
              <Icon name="groups" />
            </button>
            <button type="button" aria-label="订单通知" title="订单通知" style={{position:'relative'}}
              onClick={() => openOrders('notices')}>
              <svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true">
                <path d="M5 3h14v18l-3-2-4 2-4-2-3 2V3Zm3 5h8m-8 4h8m-8 4h5"/>
              </svg>
              {orderNotice && <span className="chat-unread">新</span>}
            </button>
            <button type="button" aria-label="商品咨询" title="商品咨询" style={{position:'relative'}}
              className={view === 'inquiries' ? 'active' : ''} onClick={showInquiries}>
              <svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true">
                <path d="M5 7h14l2 14H3L5 7Z M9 10V6a3 3 0 0 1 6 0v4"/>
              </svg>
              {inquiryNotice && <span className="chat-unread">新</span>}
            </button>
          </div>

          <div className="desktop-rail-spacer" />

          <div className="rail-utility-group">
            <button
              type="button"
              className={`rail-status-btn status-${chat.status}`}
              aria-label={statusLabel}
              title={statusLabel}
              onClick={() => { if (chat.status !== 'connected') chat.reconnect(); }}
            >
              <i />
            </button>

            <button
              type="button"
              aria-label={`个人资料（${session.name}）`}
              title={`${session.name} · 个人资料`}
              className={`rail-avatar-btn ${view === 'profile' ? 'active' : ''}`}
              onClick={() => setView('profile')}
            >
              <span>{Array.from(session.name)[0]?.toUpperCase() || '云'}</span>
            </button>

            <button
              type="button"
              aria-label="退出登录"
              title="退出登录"
              className="rail-btn-logout"
              onClick={onLogout}
            >
              <Icon name="logout" />
            </button>
          </div>
        </nav>

        {/* 2. 中栏列表：64px 视觉对齐顶头 + 搜索 + 会话/好友 */}
        {view !== 'groups' && view !== 'inquiries' && (
          <aside
            className={`desktop-sidebar ${showConversations ? 'desktop-sidebar-messages' : 'desktop-sidebar-contacts'}`}
            aria-label={showConversations ? '会话列表' : '好友管理'}
          >
            <header className="desktop-sidebar-header">
              <div className="sidebar-title-group">
                <h2>{showConversations ? '消息' : '联系人'}</h2>
                {showConversations && allConversations.length > 0 && (
                  <span className="sidebar-count">{allConversations.length}</span>
                )}
              </div>
              <button
                type="button"
                className="desktop-add"
                aria-label="添加好友"
                title="添加好友"
                onClick={() => setView('add')}
              >
                <Icon name="plus" />
              </button>
            </header>

            <div className="desktop-search-row">
              <label className="desktop-search">
                <Icon name="search" />
                <input
                  aria-label={showConversations ? '搜索会话' : '搜索已加载好友'}
                  placeholder={showConversations ? '搜索会话或消息…' : '搜索好友…'}
                  value={showConversations ? conversationSearch : search}
                  onChange={e => showConversations ? setConversationSearch(e.target.value) : setSearch(e.target.value)}
                />
                {(showConversations ? conversationSearch : search) && (
                  <button
                    type="button"
                    className="search-clear-btn"
                    aria-label="清空搜索"
                    onClick={() => showConversations ? setConversationSearch('') : setSearch('')}
                  >
                    ×
                  </button>
                )}
              </label>
            </div>

            {showConversations && (
              <ConversationList
                conversations={conversations}
                selectedId={view === 'messages' ? peer?.id : undefined}
                searching={Boolean(query)}
                loading={recent.loading}
                initialized={recent.initialized}
                hasMore={recent.hasMore}
                error={recent.error}
                onRetry={recent.loadMore}
                onLoadMore={recent.loadMore}
                onSelect={openChat}
                onShowContacts={openContacts}
              />
            )}

            <div className="desktop-contact-pane" hidden={showConversations}>
              <button
                type="button"
                className={`desktop-notification-link ${view === 'requests' ? 'active' : ''}`}
                onClick={openRequests}
              >
                <span>好友通知</span>
                <span aria-hidden="true">›</span>
              </button>
              <div className="desktop-contact-label">我的好友</div>
              <FriendsList
                userId={session.id}
                refreshVersion={refreshVersion}
                search={search}
                selectedId={selected?.id}
                onLoaded={rememberFriendNames}
                onSelect={friend => {
                  setSelected(friend);
                  setNames(previous => ({ ...previous, [friend.friendUserId]: friend.name }));
                  setView('contacts');
                }}
              />
            </div>
          </aside>
        )}

        {/* 3. 右栏主舞台：单一 64px 顶栏 + 纯净聊天流 / 内容视图 */}
        {view === 'inquiries' ? <InquiryWorkspace product={inquiryProduct} /> : <main className="desktop-content">
          {showContentHeading && (
            <header className="desktop-content-heading">
              <h1>{titles[view]}</h1>
              <span className={`heading-status status-${chat.status}`} role="status">
                <i />
                {chat.status === 'connected' ? '已连接' : chat.status === 'connecting' ? '连接中' : '已断开'}
              </span>
            </header>
          )}

          {recent.unreadError && (
            <div className="chat-connection-banner" role="status">
              <span>{recent.unreadError}</span>
              <button type="button" onClick={recent.refreshUnread}>重试同步未读</button>
            </div>
          )}

          {(chat.error || (chat.status === 'disconnected' && !peer)) && (
            <div className="chat-connection-banner" role="status">
              <span>{chat.error || '聊天连接已断开，重新连接后可继续发送'}</span>
              <button type="button" onClick={chat.reconnect}>重新连接</button>
            </div>
          )}

          <div className={`desktop-content-scroll ${view === 'messages' && peer ? 'chat-content' : ''}`}>
            {view === 'groups' && (
              <GroupWorkspace
                userId={session.id}
                messages={chat.messages}
                connected={chat.status === 'connected'}
                sending={chat.sending}
                onSend={chat.sendGroup}
              />
            )}
            {view === 'contacts' && !selected && (
              <div className="desktop-empty">
                <span className="desktop-empty-mark" aria-hidden="true">
                  <Icon name="contacts" />
                </span>
                <h2>选择一位好友</h2>
                <p>从左侧列表查看资料、发起对话，或通过用户 ID 添加新联系人。</p>
                <button type="button" onClick={() => setView('add')}>添加好友</button>
              </div>
            )}
            {view === 'contacts' && selected && (
              <FriendDetails
                key={selected.id}
                friend={selected}
                onChat={() => openChat(selected.friendUserId, selected.name)}
                onDeleted={friend => {
                  setSelected(current => current?.id === friend.id ? null : current);
                  setRefreshVersion(value => value + 1);
                  setActionNotice('已从你的好友列表移除，可重新发送申请');
                }}
              />
            )}
            {view === 'requests' && (
              <div className="desktop-panel">
                <ReceivedFriendApplications
                  userId={session.id}
                  refreshVersion={requestsVersion}
                  onHandled={() => setRefreshVersion(v => v + 1)}
                />
              </div>
            )}
            {view === 'add' && (
              <div className="desktop-panel">
                <FriendApplication userId={session.id} />
              </div>
            )}
            {view === 'profile' && (
              <div className="desktop-panel">
                <UserProfile
                  profileOnly
                  session={session}
                  onUpdateSession={onUpdateSession}
                  onLogout={onLogout}
                />
              </div>
            )}
            {view === 'messages' && peer && (
              <ChatPanel
                key={peer.id}
                userId={session.id}
                peer={peer}
                messages={chat.messages}
                connected={chat.status === 'connected'}
                sending={chat.sending}
                onSend={chat.send}
                onLatestMessage={recent.rememberMessage}
                onRead={recent.refreshUnread}
                connectionStatus={chat.status}
                onReconnect={chat.reconnect}
              />
            )}
            {view === 'messages' && !peer && (
              <div className="desktop-empty">
                <span className="desktop-empty-mark" aria-hidden="true">
                  <Icon name="messages" />
                </span>
                <h2>黑曜消息</h2>
                <p>选择好友开始聊天，或查看商品咨询和交易进度。</p>
                <div className="trade-shortcuts">
                  <button type="button" onClick={showInquiries}>查看商品咨询{inquiryNotice?' · 新':''}</button>
                  <button type="button" onClick={() => openOrders('notices')}>查看订单通知{orderNotice?' · 新':''}</button>
                </div>
                <button type="button" onClick={openContacts}>查看联系人</button>
              </div>
            )}
          </div>
        </main>}
      </div>
    </div>
  );
}
