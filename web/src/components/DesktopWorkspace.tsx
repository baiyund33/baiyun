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
import './DesktopWorkspace.css';

type View = 'contacts' | 'requests' | 'add' | 'profile' | 'messages' | 'groups';
function Icon({ name }: { name: 'contacts' | 'groups' | 'messages' | 'settings' | 'search' | 'cloud' | 'logout' }) {
  const paths = {
    contacts: <><circle cx="12" cy="8" r="4" /><path d="M4 21v-2a8 8 0 0 1 16 0v2" /></>,
    groups: <><circle cx="9" cy="8" r="3.5" /><path d="M2 21v-2a7 7 0 0 1 14 0v2M17 5a4 4 0 0 1 0 8m2 3a6 6 0 0 1 3 5" /></>,
    messages: <path d="M21 11a9 9 0 0 1-9 9H8l-5 2 1-6A9 9 0 1 1 21 11Z" />,
    settings: <><circle cx="12" cy="12" r="4" /><path d="m12 2 2 3 4-1 1 4 3 2-2 4 1 4-4 1-3 3-3-2-4 1-1-4-3-2 2-4-1-4 4-1Z" /></>,
    search: <><circle cx="10" cy="10" r="6" /><path d="m15 15 6 6" /></>,
    cloud: <path d="M6 19a5 5 0 0 1-1-10 7 7 0 0 1 13-1 5.5 5.5 0 0 1 0 11Z" />,
    logout: <><path d="M10 4H4v16h6M13 12h9m-4-4 4 4-4 4" /></>,
  };
  return <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{paths[name]}</svg>;
}

export function DesktopWorkspace({ session, onUpdateSession, onLogout, notice }: {
  session: UserSession; onUpdateSession: (session: UserSession) => void;
  onLogout: () => void; notice: string | null;
}) {
  const [view, setView] = useState<View>('messages');
  const [search, setSearch] = useState('');
  const [conversationSearch, setConversationSearch] = useState('');
  const [selected, setSelected] = useState<FriendInfo | null>(null);
  const [refreshVersion, setRefreshVersion] = useState(0);
  const [requestsVersion, setRequestsVersion] = useState(0);
  const [actionNotice, setActionNotice] = useState<string | null>(null);
  const chat = useChat(session);
  const recent = useRecentConversations(session.id);
  const [peer, setPeer] = useState<{ id: number; name: string } | null>(null);
  const [names, setNames] = useState<Record<number, string>>({});
  const { rememberMessages, rememberNames } = recent;
  useEffect(() => {
    // 只缓存服务器已确认的消息；发送中或失败的草稿仍由当前页面展示。
    rememberMessages(chat.messages.filter(message => !message.groupId && message.id &&
      isPersistedChatState(message.state))
      .map(message => ({ id: message.id!, fromUserId: message.fromUserId,
        toUserId: message.toUserId, content: message.content, sentAt: message.sentAt })));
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
  const titles = { contacts: selected?.name || '联系人', requests: '好友通知', add: '添加好友', profile: '个人资料', messages: peer?.name || '消息', groups: '群聊' };
  return <div className="desktop-workspace">
    <header className="desktop-titlebar">
      <span className="desktop-brand"><Icon name="cloud" /> 白云</span>
      <button className="desktop-account" onClick={() => setView('profile')} title="查看个人资料">
        <span className="desktop-avatar">{Array.from(session.name)[0] || '云'}</span>
        <strong>{session.name}</strong><span className="desktop-account-hint">查看个人资料</span>
      </button>
      <span className={`desktop-status chat-status-${chat.status}`} role="status"><i />{chat.status === 'connected' ? '聊天已连接' : chat.status === 'connecting' ? '聊天连接中' : '聊天已断开'}</span>
    </header>
    {(actionNotice || notice) && <div className="desktop-notice" role="status">{actionNotice || notice}</div>}
    <div className={`desktop-body ${view === 'groups' ? 'desktop-body-groups' : ''}`}>
      <nav className="desktop-rail" aria-label="主导航">
        <button aria-label={`消息${unread ? `，${unread}条未读` : ''}`} title="消息" className={view === 'messages' ? 'active' : ''} onClick={() => { setView('messages'); recent.reload(); }}><Icon name="messages" />{unread > 0 && <span className="chat-unread">{unread > 99 ? '99+' : unread}</span>}</button>
        <button aria-label="联系人" title="联系人" className={['contacts', 'requests', 'add'].includes(view) ? 'active' : ''} onClick={openContacts}><Icon name="contacts" /></button>
        <button aria-label="群聊" title="群聊" className={view === 'groups' ? 'active' : ''} onClick={() => setView('groups')}><Icon name="groups" /></button>
        <div className="desktop-rail-spacer" />
        <button aria-label="HTTP压测工具（新窗口）" title="HTTP压测工具" onClick={() => window.open('/loadtest', '_blank', 'noopener,noreferrer')}><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true"><path d="M4 19V13m8 6V5m8 14V9M2 21h20" /></svg></button>
        <button aria-label="个人资料" title="个人资料" className={view === 'profile' ? 'active' : ''} onClick={() => setView('profile')}><Icon name="settings" /></button>
        <button aria-label="退出登录" title="退出登录" onClick={onLogout}><Icon name="logout" /></button>
      </nav>
      {view !== 'groups' && <aside className={`desktop-sidebar ${showConversations ? 'desktop-sidebar-messages' : 'desktop-sidebar-contacts'}`} aria-label={showConversations ? '会话列表' : '好友管理'}>
        <div className="desktop-search-row"><label className="desktop-search"><Icon name="search" /><input
          aria-label={showConversations ? '搜索会话' : '搜索已加载好友'} placeholder="搜索"
          value={showConversations ? conversationSearch : search}
          onChange={e => showConversations ? setConversationSearch(e.target.value) : setSearch(e.target.value)} /></label>
          <button className="desktop-add" aria-label="添加好友" title="添加好友" onClick={() => setView('add')}>+</button></div>
        {showConversations && <ConversationList conversations={conversations}
          selectedId={view === 'messages' ? peer?.id : undefined} searching={Boolean(query)}
          loading={recent.loading} initialized={recent.initialized} hasMore={recent.hasMore}
          error={recent.error} onRetry={recent.loadMore} onLoadMore={recent.loadMore}
          onSelect={openChat} onShowContacts={openContacts} />}
        <div className="desktop-contact-pane" hidden={showConversations}>
          <button className={`desktop-notification-link ${view === 'requests' ? 'active' : ''}`} onClick={openRequests}><span>好友通知</span><span>›</span></button>
          <div className="desktop-contact-label">好友 <span>CONTACTS</span></div>
          <FriendsList userId={session.id} refreshVersion={refreshVersion} search={search} selectedId={selected?.id}
            onLoaded={rememberFriendNames}
            onSelect={friend => { setSelected(friend); setNames(previous => ({ ...previous, [friend.friendUserId]: friend.name })); setView('contacts'); }} />
        </div>
        {!showConversations && <div className="desktop-sidebar-footer">连接彼此，从一声问候开始</div>}
      </aside>}
      <main className="desktop-content">
        {view !== 'groups' && <header className="desktop-content-heading"><h1>{titles[view]}</h1><span>BAIYUN</span></header>}
        {recent.unreadError && <div className="chat-connection-banner" role="status">
          <span>{recent.unreadError}</span><button type="button" onClick={recent.refreshUnread}>重试同步未读</button>
        </div>}
        {(chat.error || chat.status !== 'connected') && <div className="chat-connection-banner" role="status">
          <span>{chat.error || (chat.status === 'connecting' ? '正在连接聊天服务…' : '聊天连接已断开，重新连接后可继续发送')}</span>
          <button type="button" onClick={chat.reconnect}>重新连接</button>
        </div>}
        <div className={`desktop-content-scroll ${view === 'messages' && peer ? 'chat-content' : ''}`}>
          {view === 'groups' && <GroupWorkspace userId={session.id} messages={chat.messages} connected={chat.status === 'connected'} sending={chat.sending} onSend={chat.sendGroup} />}
          {view === 'contacts' && !selected && <div className="desktop-empty"><Icon name="cloud" /><h2>让连接，像云一样轻盈</h2><p>选择一位好友查看资料，或开启一段新的连接。</p><button onClick={() => setView('add')}>添加好友</button></div>}
          {view === 'contacts' && selected && <FriendDetails key={selected.id} friend={selected} onChat={() => openChat(selected.friendUserId, selected.name)} onDeleted={friend => {
            setSelected(current => current?.id === friend.id ? null : current);
            setRefreshVersion(value => value + 1);
            setActionNotice('已从你的好友列表移除，可重新发送申请');
          }} />}
          {view === 'requests' && <div className="desktop-panel"><ReceivedFriendApplications userId={session.id} refreshVersion={requestsVersion} onHandled={() => setRefreshVersion(v => v + 1)} /></div>}
          {view === 'add' && <div className="desktop-panel"><FriendApplication userId={session.id} /></div>}
          {view === 'profile' && <div className="desktop-panel"><UserProfile profileOnly session={session} onUpdateSession={onUpdateSession} onLogout={onLogout} /></div>}
          {view === 'messages' && peer && <ChatPanel key={peer.id} userId={session.id} peer={peer} messages={chat.messages}
            connected={chat.status === 'connected'} sending={chat.sending} onSend={chat.send} onLatestMessage={recent.rememberMessage}
            onRead={recent.refreshUnread} />}
          {view === 'messages' && !peer && <div className="desktop-empty"><Icon name="messages" /><h2>消息，从这里开始</h2><p>选择一位好友，点击“发送消息”，或打开左侧最近会话。</p></div>}
        </div>
      </main>
    </div>
  </div>;
}

