import { RefObject, useEffect, useRef, useState } from 'react';
import { markMessagesReadApi } from '../api/im';
import { ChatEntry } from './useChat';
import { createReadReporter } from '../lib/readReporter';

export function useVisibleMessageRead(
  userId: number, peerId: number, list: ChatEntry[], viewport: RefObject<HTMLDivElement>,
  onRead?: () => void,
  enabled = true,
) {
  const [error, setError] = useState('');
  const [confirmed, setConfirmed] = useState<Set<string>>(() => new Set());
  const reporter = useRef<ReturnType<typeof createReadReporter>>();
  const onReadRef = useRef(onRead);
  onReadRef.current = onRead;
  useEffect(() => {
    const current = createReadReporter(
      (ids, signal) => markMessagesReadApi(peerId, ids, signal),
      ids => {
        setConfirmed(previous => new Set([...previous, ...ids]));
        onReadRef.current?.();
      }, setError,
    );
    reporter.current = current;
    setConfirmed(new Set());
    setError('');
    return () => { current.dispose(); reporter.current = undefined; };
  }, [userId, peerId]);

  useEffect(() => {
    const root = viewport.current;
    if (!root || !enabled) return;
    const candidates = new Set(list.filter(item => item.id && item.fromUserId === peerId &&
      item.toUserId === userId && !(item.readAt && item.readAt > 0)).map(item => item.id!.toLowerCase()));
    const scan = () => {
      if (document.visibilityState !== 'visible') { reporter.current?.setVisible([]); return; }
      const edge = root.getBoundingClientRect();
      const ids = Array.from(root.querySelectorAll<HTMLElement>('[data-read-id]')).filter(node => {
        const rect = node.getBoundingClientRect();
        return candidates.has(node.dataset.readId!) && rect.height > 0 && rect.width > 0 &&
          rect.bottom > Math.max(edge.top, 0) && rect.top < Math.min(edge.bottom, window.innerHeight) &&
          rect.right > Math.max(edge.left, 0) && rect.left < Math.min(edge.right, window.innerWidth);
      }).map(node => node.dataset.readId!);
      reporter.current?.setVisible(ids);
    };
    const resume = () => { scan(); if (document.visibilityState === 'visible') reporter.current?.retry(); };
    const observer = typeof IntersectionObserver !== 'undefined' ? new IntersectionObserver(scan, { root }) : undefined;
    root.querySelectorAll('[data-read-id]').forEach(node => observer?.observe(node));
    const resize = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(scan) : undefined;
    resize?.observe(root);
    root.addEventListener('scroll', scan);
    document.addEventListener('visibilitychange', resume);
    window.addEventListener('resize', scan);
    window.addEventListener('online', resume);
    scan();
    return () => {
      observer?.disconnect(); resize?.disconnect(); root.removeEventListener('scroll', scan);
      document.removeEventListener('visibilitychange', resume);
      window.removeEventListener('resize', scan); window.removeEventListener('online', resume);
      reporter.current?.setVisible([]);
    };
  }, [list, userId, peerId, viewport, enabled]);
  return { error, confirmed, retry: () => reporter.current?.retry() };
}
