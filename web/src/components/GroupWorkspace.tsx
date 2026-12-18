import { useCallback, useEffect, useRef, useState } from 'react';
import { createGroupApi, dissolveGroupApi, GroupInfo, GroupMembers, inviteGroupMembersApi,
  leaveGroupApi, listGroupMembersApi, listGroupsApi } from '../api/groups';
import { listFriendsApi } from '../api/social';
import { FriendInfo } from '../types/social';
import { ChatEntry } from '../hooks/useChat';
import { ChatPanel } from './ChatPanel';


function GroupIcon({ small = false }: { small?: boolean }) {
  return (
    <svg width={small ? 18 : 22} height={small ? 18 : 22} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <circle cx="9" cy="8" r="3.2" />
      <path d="M2.5 20v-1.8a6.5 6.5 0 0 1 13 0V20" />
      <path d="M16.5 5.8a3.2 3.2 0 0 1 0 6.2" />
      <path d="M18.5 14.5a5.5 5.5 0 0 1 3 4.8V20" />
    </svg>
  );
}

function errorText(reason: unknown) {
  const message = reason && typeof reason === 'object' && 'message' in reason ? String(reason.message) : '请求失败，请重试';
  return message.includes('404 page not found') ? '群聊服务暂不可用（404），请确认服务已更新后重试。' : message;
}

function FriendPicker({ selected, onChange, excluded = [] }: {
  selected: number[]; onChange: (ids: number[]) => void; excluded?: number[];
}) {
  const [friends, setFriends] = useState<FriendInfo[]>([]);
  const [page, setPage] = useState(1);
  const [more, setMore] = useState(true);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [retry, setRetry] = useState(0);
  const [search, setSearch] = useState('');

  useEffect(() => {
    const controller = new AbortController(); setBusy(true); setError('');
    listFriendsApi(page, 20, controller.signal).then(result => {
      if (controller.signal.aborted) return;
      setFriends(previous => [...new Map([...(page === 1 ? [] : previous), ...result.friends].map(item => [item.friendUserId, item])).values()]);
      setMore(page * 20 < result.total);
    }).catch(reason => { if (!controller.signal.aborted) setError(errorText(reason)); })
      .finally(() => { if (!controller.signal.aborted) setBusy(false); });
    return () => controller.abort();
  }, [page, retry]);

  const available = friends.filter(item => !excluded.includes(item.friendUserId));
  const visible = available.filter(item => `${item.name} ${item.friendUserId}`.toLowerCase().includes(search.trim().toLowerCase()));

  return (
    <fieldset className="group-friend-picker">
      <legend>邀请好友 <span>已选 {selected.length} / 20</span></legend>
      <input className="group-search" aria-label="搜索已加载好友" placeholder="搜索已加载好友" value={search} onChange={event => setSearch(event.target.value)} />
      <div className="group-friend-grid">
        {visible.map(item => (
          <label className={selected.includes(item.friendUserId) ? 'is-picked' : ''} key={item.friendUserId}>
            <input
              type="checkbox"
              checked={selected.includes(item.friendUserId)}
              disabled={!selected.includes(item.friendUserId) && selected.length >= 20}
              onChange={event => onChange(event.target.checked ? [...selected, item.friendUserId] : selected.filter(id => id !== item.friendUserId))}
            />
            <span className="group-person-avatar" aria-hidden="true">{Array.from(item.name || '?')[0]}</span>
            <span className="group-person-text">
              <strong>{item.name}</strong>
              <small>用户 #{item.friendUserId}</small>
            </span>
          </label>
        ))}
      </div>
      {busy && <p role="status">正在加载好友…</p>}
      {error && <p role="alert">{error} <button type="button" onClick={() => setRetry(value => value + 1)}>重试</button></p>}
      {!busy && !error && !visible.length && <p>{search ? '已加载的好友中没有匹配结果。' : excluded.length ? '已加载的好友都已在群中。' : '暂无好友，也可以先创建只有自己的群。'}</p>}
      {more && !error && <button className="group-button group-button-subtle" type="button" disabled={busy} onClick={() => setPage(value => value + 1)}>加载更多好友</button>}
    </fieldset>
  );
}

export function GroupWorkspace({ userId, messages, connected, sending, onSend }: {
  userId: number; messages: ChatEntry[]; connected: boolean; sending: boolean;
  onSend: (groupId: number, content: string) => boolean;
}) {
  const [groups, setGroups] = useState<GroupInfo[]>([]);
  const [cursor, setCursor] = useState(0);
  const [more, setMore] = useState(false);
  const [loading, setLoading] = useState(false);
  const [listError, setListError] = useState('');
  const active = useRef<AbortController>();
  const requestedCursor = useRef(0);
  const [selected, setSelected] = useState<GroupInfo | null>(null);
  const [detail, setDetail] = useState<GroupMembers | null>(null);
  const [detailError, setDetailError] = useState('');
  const [detailVersion, setDetailVersion] = useState(0);
  const [creating, setCreating] = useState(false);
  const [inviting, setInviting] = useState(false);
  const [name, setName] = useState('');
  const [ids, setIds] = useState<number[]>([]);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState('');
  const [search, setSearch] = useState('');
  const [ownedOnly, setOwnedOnly] = useState(false);
  const [membersOpen, setMembersOpen] = useState(false);

  const load = useCallback(async (beforeId = 0) => {
    requestedCursor.current = beforeId;
    active.current?.abort();
    const controller = new AbortController(); active.current = controller;
    setLoading(true); setListError('');
    try {
      const result = await listGroupsApi(beforeId, controller.signal);
      if (controller.signal.aborted) return;
      if (!result || !Array.isArray(result.list) || result.list.some(group => !Number.isSafeInteger(group.id) || group.id <= 0) ||
          (result.hasMore && (!result.list.length || result.nextCursor !== result.list[result.list.length - 1].id || (beforeId > 0 && result.nextCursor >= beforeId)))) throw Error('群列表格式异常');
      setGroups(previous => [...new Map([...(beforeId ? previous : []), ...result.list].map(group => [group.id, group])).values()]);
      setCursor(result.nextCursor); setMore(result.hasMore);
    } catch (reason) { if (!controller.signal.aborted) setListError(errorText(reason)); }
    finally { if (!controller.signal.aborted) setLoading(false); }
  }, []);

  useEffect(() => { void load(); return () => active.current?.abort(); }, [load, userId]);

  useEffect(() => {
    if (!selected) return;
    let disposed = false; let controller: AbortController | undefined;
    setDetail(null); setDetailError('');
    async function sync() {
      if (disposed || document.visibilityState !== 'visible' || controller) return;
      controller = new AbortController();
      try {
        const result = await listGroupMembersApi(selected!.id, controller.signal);
        if (!disposed) {
          if (result.group?.id !== selected!.id || !Array.isArray(result.list) || !result.list.some(item => item.userId === userId)) throw Error('群成员数据异常');
          setDetail(result); setDetailError('');
        }
      } catch (reason) {
        if (!disposed) {
          if (reason && typeof reason === 'object' && 'code' in reason && [401, 403, 404].includes(Number(reason.code))) setDetail(null);
          setDetailError(errorText(reason));
        }
      } finally { controller = undefined; }
    }
    void sync(); const timer = setInterval(() => void sync(), 10000);
    const resume = () => void sync(); document.addEventListener('visibilitychange', resume);
    return () => { disposed = true; clearInterval(timer); controller?.abort(); document.removeEventListener('visibilitychange', resume); };
  }, [selected, userId, detailVersion]);

  function choose(group: GroupInfo) { setSelected(group); setCreating(false); setInviting(false); setMembersOpen(false); setIds([]); setActionError(''); }

  async function submit() {
    if (busy) return; setBusy(true); setActionError('');
    try {
      if (creating) {
        const result = await createGroupApi(name.trim(), ids); choose(result.group); setName(''); await load();
      } else if (selected) {
        await inviteGroupMembersApi(selected.id, ids); setInviting(false); setIds([]); setDetailVersion(value => value + 1);
      }
    } catch (reason) { setActionError(errorText(reason)); }
    finally { setBusy(false); }
  }

  async function leave() {
    if (!selected || busy) return;
    const dissolve = selected.ownerUserId === userId;
    if (!window.confirm(dissolve ? '解散群后所有成员都无法继续发送或查询群历史，确定解散？' : '确定退出该群？退出后不能继续发送或查询群历史。')) return;
    setBusy(true); setActionError('');
    try {
      await (dissolve ? dissolveGroupApi(selected.id) : leaveGroupApi(selected.id));
      setSelected(null); setDetail(null); await load();
    } catch (reason) { setActionError(errorText(reason)); }
    finally { setBusy(false); }
  }

  const startCreate = () => { setCreating(true); setInviting(false); setIds([]); setActionError(''); };
  const visibleGroups = groups.filter(group => (!ownedOnly || group.ownerUserId === userId) &&
    `${group.name} ${group.id}`.toLowerCase().includes(search.trim().toLowerCase()));

  return (
    <section className="group-workspace" aria-label="群聊工作区">
      <aside className="group-list" aria-label="我的群聊">
        <header className="group-list-heading">
          <div>
            <h1>群聊 <span>{groups.length}{more ? '+' : ''}</span></h1>
          </div>
          <button className="group-icon-button" aria-label="创建群" title="创建群" disabled={busy} onClick={startCreate}>+</button>
        </header>

        <div className="group-search-row">
          <label>
            <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
              <circle cx="10.5" cy="10.5" r="6" /><path d="m15.5 15.5 5 5" />
            </svg>
            <input aria-label="搜索已加载群聊" placeholder="搜索群聊" value={search} onChange={event => setSearch(event.target.value)} />
          </label>
          <button className="group-icon-button" aria-label="同步群列表" title="同步群列表" disabled={loading} onClick={() => void load()}>↻</button>
        </div>

        <div className="group-filters" role="group" aria-label="筛选群聊">
          <button aria-pressed={!ownedOnly} onClick={() => setOwnedOnly(false)}>全部群聊</button>
          <button aria-pressed={ownedOnly} onClick={() => setOwnedOnly(true)}>我创建的</button>
        </div>

        <div className="group-list-scroll">
          {listError && (
            <div className="group-list-error" role="alert">
              <strong>暂时无法加载群聊</strong>
              <p>{listError}</p>
              <button className="group-button" onClick={() => void load(requestedCursor.current)}>重新加载</button>
            </div>
          )}
          {visibleGroups.map(group => (
            <button
              disabled={busy}
              aria-pressed={selected?.id === group.id && !creating}
              className={`group-list-item ${selected?.id === group.id && !creating ? 'active' : ''}`}
              key={group.id}
              onClick={() => choose(group)}
            >
              <span className={`group-avatar group-avatar-${group.id % 4}`}><GroupIcon /></span>
              <span className="group-list-copy">
                <strong>{group.name}</strong>
                <small>{group.ownerUserId === userId ? '我创建的群' : '我加入的群'} #{group.id}</small>
              </span>
              {group.ownerUserId === userId && <span className="group-owner-mark">群主</span>}
            </button>
          ))}
          {loading && <div className="group-loading" role="status"><i /><i /><i /><span>正在加载群聊…</span></div>}
          {!loading && !listError && !visibleGroups.length && (
            <div className="group-list-empty">
              <GroupIcon />
              <strong>{search || ownedOnly ? '没有匹配的群聊' : '还没有加入群聊'}</strong>
              <p>{search ? '试试其他名称，或加载更多群聊。' : '创建一个群，邀请好友一起聊。'}</p>
            </div>
          )}
          {more && !listError && (
            <button className="group-button group-load-more" disabled={loading} onClick={() => void load(cursor)}>加载更多群聊</button>
          )}
        </div>
      </aside>

      <div className="group-main">
        {actionError && <p className="group-error" role="alert">{actionError}</p>}
        {creating ? (
          <div className="group-editor-scroll">
            <form className="group-editor" onSubmit={event => { event.preventDefault(); void submit(); }}>
              <header className="group-editor-heading">
                <span className="group-avatar group-avatar-1"><GroupIcon /></span>
                <div>
                  <h2>创建新群聊</h2>
                  <p>为共同话题建立讨论空间，创建后可随时邀请成员。</p>
                </div>
              </header>
              <label className="group-name-label" htmlFor="new-group-name">
                群名称 <span>{Array.from(name.trim()).length} / 64</span>
              </label>
              <input
                id="new-group-name"
                className="group-name-input"
                placeholder="例如：周末一起出发"
                value={name}
                aria-invalid={Array.from(name.trim()).length > 64}
                onChange={event => setName(event.target.value)}
              />
              <p className="group-field-hint">最多 64 个字符，你将自动成为群主。</p>
              <FriendPicker selected={ids} onChange={setIds} />
              <footer className="group-editor-footer">
                <span>{ids.length ? `将邀请 ${ids.length} 位好友` : '也可以先创建，稍后再邀请好友'}</span>
                <button className="group-button" type="button" disabled={busy} onClick={() => setCreating(false)}>取消</button>
                <button className="group-button group-button-primary" disabled={busy || !name.trim() || Array.from(name.trim()).length > 64}>
                  {busy ? '正在创建…' : '创建群聊'}
                </button>
              </footer>
            </form>
          </div>
        ) : selected ? (
          <>
            <header className="group-toolbar">
              <div className="group-toolbar-title">
                <span className={`group-avatar group-avatar-${selected.id % 4}`}><GroupIcon small /></span>
                <div>
                  <h2>{detail?.group.name || selected.name}</h2>
                  <p>群 #{selected.id}，{detail ? `${detail.list.length} 位成员` : '正在同步成员…'}</p>
                </div>
              </div>
              <div className="group-toolbar-actions">
                {selected.ownerUserId === userId && (
                  <button className="group-button" type="button" disabled={!detail || busy} onClick={() => { setInviting(value => !value); setIds([]); setActionError(''); }}>
                    邀请好友
                  </button>
                )}
                <button className="group-button" type="button" aria-expanded={membersOpen} disabled={!detail} onClick={() => setMembersOpen(value => !value)}>
                  群成员
                </button>
                <button className="group-button group-button-danger" type="button" disabled={busy} onClick={() => void leave()}>
                  {selected.ownerUserId === userId ? '解散群' : '退出群'}
                </button>
              </div>
            </header>

            {detailError && (
              <p className="group-error" role="alert">
                {detailError} <button className="group-button" onClick={() => setDetailVersion(value => value + 1)}>重试</button>
              </p>
            )}

            {inviting && (
              <form className="group-invite" onSubmit={event => { event.preventDefault(); void submit(); }}>
                <header>
                  <h3>邀请好友加入群聊</h3>
                  <button className="group-button" type="button" disabled={busy} onClick={() => setInviting(false)}>取消</button>
                </header>
                <FriendPicker selected={ids} onChange={setIds} excluded={detail?.list.map(item => item.userId)} />
                <button className="group-button group-button-primary" disabled={busy || !ids.length}>
                  {busy ? '正在邀请…' : `邀请所选好友${ids.length ? `（${ids.length}）` : ''}`}
                </button>
              </form>
            )}

            <div className={`group-conversation ${membersOpen ? 'with-members' : ''}`}>
              {detail ? (
                <ChatPanel
                  key={selected.id}
                  userId={userId}
                  peer={{ id: selected.id, name: detail.group.name }}
                  groupId={selected.id}
                  memberNames={Object.fromEntries(detail.list.map(member => [member.userId, member.name]))}
                  messages={messages}
                  connected={connected && !detailError}
                  sending={sending}
                  onSend={onSend}
                />
              ) : !detailError && <p className="group-detail-loading" role="status">正在准备群聊…</p>}

              {membersOpen && detail && (
                <aside className="group-members" aria-label="群成员">
                  <header>
                    <h3>群成员 <span>{detail.list.length}</span></h3>
                    <button className="group-icon-button" aria-label="收起群成员" onClick={() => setMembersOpen(false)}>×</button>
                  </header>
                  <ul>
                    {detail.list.map(member => (
                      <li key={member.userId}>
                        <span className="group-person-avatar">{Array.from(member.name || '?')[0]}</span>
                        <span className="group-person-text">
                          <strong>{member.name}{member.userId === userId ? '（我）' : ''}</strong>
                          <small>#{member.userId}</small>
                        </span>
                        {member.role === 1 && <span className="group-owner-mark">群主</span>}
                      </li>
                    ))}
                  </ul>
                  <p className="group-members-note">群成员上限 100 人</p>
                </aside>
              )}
            </div>
          </>
        ) : (
          <div className="group-welcome">
            <div className="group-welcome-mark" aria-hidden="true">
              <span className="mark-node node-jade" />
              <span className="mark-node node-blue" />
              <span className="mark-node node-ochre" />
            </div>
            <h2>把熟悉的人聚在一个群里</h2>
            <p>从左侧选择一个已有群聊，或者新建群聊并邀请好友加入。</p>
            <button className="group-button group-button-primary" disabled={busy} onClick={startCreate}>
              创建群聊
            </button>
          </div>
        )}
      </div>
    </section>
  );
}
