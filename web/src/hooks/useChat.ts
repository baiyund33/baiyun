import { useEffect, useRef, useState } from 'react';
import { UserSession } from '../types/auth';
import { isChatEnvelope } from '../lib/chatEnvelope';
import { isChatPublishResult } from '../lib/chatPublishResult';
import { isSameChatMessage, mergeChatEntry } from '../lib/chatState';

export interface ChatEntry {
  key: number;
  id?: string;
  fromUserId: number;
  toUserId: number;
  content: string;
  sentAt: number;
  readAt?: number;
  groupId?: number;
  state: 'pending' | 'accepted' | 'stored' | 'forwarded' | 'received' | 'history' | 'failed' | 'unknown';
  error?: string;
}

// 当前协议没有请求ID，所以每条连接只允许一条消息等待服务器返回。
export function useChat(session: UserSession) {
  const [status, setStatus] = useState<'connecting' | 'connected' | 'disconnected'>('connecting');
  const [error, setError] = useState('');
  const [messages, setMessages] = useState<ChatEntry[]>([]);
  const [sending, setSending] = useState(false);
  const [generation, setGeneration] = useState(0);
  const socketRef = useRef<WebSocket | null>(null);
  const sequence = useRef(0);
  // 保留近期ID及状态；同ID后续通知应更新，不再直接忽略。
  const knownMessages = useRef(new Map<string, ChatEntry>());
  const owner = useRef(session.id);
  const pending = useRef<ChatEntry | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const add = (entry: ChatEntry) => setMessages(previous => [...previous, entry].slice(-500));

  function settle(state: ChatEntry['state'], reason?: string, sentAt?: number, id?: string) {
    const entry = pending.current;
    if (!entry) return;
    pending.current = null;
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    setSending(false);
    setMessages(previous => previous.map(item => item.key === entry.key
      ? mergeChatEntry(item, { ...item, state, error: reason,
        sentAt: sentAt ?? item.sentAt, id: id ?? item.id }) : item));
  }

  useEffect(() => {
    let disposed = false;
    if (owner.current !== session.id) {
      owner.current = session.id;
      knownMessages.current.clear();
      setMessages([]);
    }
    setStatus('connecting');
    setError('');
    // 同源 /ws 由开发代理或生产反向代理转发，HTTPS 页面自动使用 wss。
    const url = new URL('/ws', window.location.href);
    url.protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    let socket: WebSocket;
    try { socket = new WebSocket(url, ['baiyun', session.accessToken]); }
    catch {
      setStatus('disconnected');
      setError('无法创建聊天连接，请重新登录后重试');
      return;
    }
    socketRef.current = socket;
    socket.onopen = () => {
      if (!disposed) {
        setStatus('connected');
        window.dispatchEvent(new Event('baiyun-connected'));
      }
    };
    socket.onmessage = event => {
      if (disposed) return;
      let value: unknown;
      try { value = JSON.parse(event.data); } catch { setError('收到无法识别的消息'); return; }
      if (typeof value !== 'object' || value === null) { setError('消息格式异常'); return; }
      const data = value as Record<string, unknown>;
      if (data.type === 'order') {
        window.dispatchEvent(new CustomEvent('baiyun-order', { detail: data }));
        return;
      }
      if (data.type === 'inquiry') {
        window.dispatchEvent(new CustomEvent('baiyun-inquiry', { detail: data }));
        return;
      }
      if (data.type === 'error' && typeof data.message === 'string') {
        setError(data.message);
        settle('failed', data.message);
        return;
      }
      const publishResult = data.type === 'chat_publish_result';
      if (publishResult ? !isChatPublishResult(data, session.id) : !isChatEnvelope(data, session.id)) {
        setError('消息格式异常，请确认聊天服务已重启并使用最新代码'); return;
      }
      const from = data.fromUserId as number;
      const to = data.toUserId as number;
      const groupId = data.type === 'group_chat' ? data.groupId as number : 0;
      const id = (data.id as string).toLowerCase();
      const content = data.content as string;
      const sentAt = data.sentAt as number;
      if (!publishResult && from === session.id && data.delivery !== 'stored' && data.delivery !== 'forwarded') {
        setError('发送结果缺少保存状态，请重启最新聊天服务'); return;
      }
      const state: ChatEntry['state'] = publishResult
        ? data.status === 'accepted' ? 'accepted' : 'unknown'
        : from !== session.id ? 'received' : data.delivery === 'forwarded' ? 'forwarded' : 'stored';
      const incoming: ChatEntry = { key: 0, id, fromUserId: from, toUserId: to, groupId,
        content, sentAt, state,
        error: publishResult && state === 'unknown'
          ? '受理结果未确认，请先核对历史记录，不要直接重复发送' : undefined };
      // 先处理已知ID，迟到的旧通知不能结束下一条同正文消息的等待。
      const known = knownMessages.current.get(id);
      if (known) {
        if (!isSameChatMessage(known, incoming)) {
          setError('同一消息ID的内容不一致，请核对服务端记录'); return;
        }
        knownMessages.current.set(id, mergeChatEntry(known, incoming));
        setMessages(previous => previous.map(item => item.id?.toLowerCase() === id
          ? mergeChatEntry(item, incoming) : item));
        return;
      }
      if (from === session.id && pending.current?.toUserId === to &&
          (pending.current.groupId || 0) === groupId && pending.current.content === content) {
        incoming.key = pending.current.key;
        knownMessages.current.set(id, incoming);
        settle(state, incoming.error, sentAt, id);
        setError('');
      } else {
        incoming.key = ++sequence.current;
        knownMessages.current.set(id, incoming);
        add(incoming);
      }
      // UI保留500条，额外保留近期ID防止重复通知绑定到新的pending。
      if (knownMessages.current.size > 5000) {
        const oldest = knownMessages.current.keys().next().value;
        if (oldest !== undefined) knownMessages.current.delete(oldest);
      }
    };
    socket.onerror = () => {
      if (!disposed) setError('聊天连接失败，请检查服务是否启动、登录是否有效');
    };
    socket.onclose = () => {
      if (disposed) return;
      socketRef.current = null;
      setStatus('disconnected');
      settle('unknown', '连接已断开，发送结果未确认，请先与对方核实');
      setMessages(previous => previous.map(item => item.state === 'accepted'
        ? { ...item, error: 'Kafka已受理，连接已断开；保存结果待核实，请刷新历史记录' } : item));
    };
    return () => {
      disposed = true;
      socketRef.current = null;
      settle('unknown', '连接已切换，发送结果未确认');
      socket.close(1000, '离开或重新连接');
    };
  }, [session.id, session.accessToken, generation]);

  function sendTarget(toUserId: number, groupId: number, content: string): boolean {
    if (groupId ? (!Number.isSafeInteger(groupId) || groupId <= 0) :
        (!Number.isSafeInteger(toUserId) || toUserId <= 0 || toUserId === session.id)) {
      setError('请选择有效的好友'); return false;
    }
    if (!content.trim() || Array.from(content).length > 1000) {
      setError('请输入1至1000个字符的消息'); return false;
    }
    const socket = socketRef.current;
    if (!socket || socket.readyState !== WebSocket.OPEN) { setError('聊天连接尚未建立，请重新连接'); return false; }
    if (pending.current) { setError('上一条消息正在等待返回'); return false; }
    const entry: ChatEntry = { key: ++sequence.current, fromUserId: session.id, toUserId,
      groupId, content, sentAt: Math.floor(Date.now() / 1000), state: 'pending' };
    pending.current = entry;
    add(entry);
    setSending(true);
    setError('');
    try { socket.send(JSON.stringify(groupId ? { groupId, content } : { toUserId, content })); }
    catch { settle('unknown', '发送中断，结果未确认'); socket.close(); return false; }
    timer.current = setTimeout(() => {
      settle('unknown', '等待返回超时，结果未确认，请先与对方核实');
      setError('等待发送结果超时，请重新连接');
      // 关闭旧连接，避免迟到的返回被误认为下一条消息的结果。
      socket.close();
    }, 30000);
    return true;
  }

  return { status, error, messages, sending,
    send: (id: number, content: string) => sendTarget(id, 0, content),
    sendGroup: (id: number, content: string) => sendTarget(0, id, content),
    reconnect: () => setGeneration(value => value + 1) };
}
