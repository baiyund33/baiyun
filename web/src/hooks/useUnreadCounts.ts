import { useCallback, useEffect, useState } from 'react';
import { listConversationsApi } from '../api/im';
import { fetchUnreadCounts } from '../lib/unreadCounts';

// 本阶段没有WS已读通知：仅同步已加载页，5秒轮询及回到页面时校准。
// 不把本地WS缓存条数加到服务器基数上，以免重复计数。
export function useUnreadCounts(userId: number, pages: number) {
  const [counts, setCounts] = useState<Record<number, number>>({});
  const [error, setError] = useState('');
  const [version, setVersion] = useState(0);
  const refresh = useCallback(() => setVersion(value => value + 1), []);
  useEffect(() => {
    let disposed = false;
    let active: AbortController | undefined;
    async function sync() {
      if (disposed || active || document.visibilityState !== 'visible' || pages === 0) return;
      const controller = new AbortController();
      active = controller;
      const timeout = setTimeout(() => controller.abort(), 15000);
      try {
        const next = await fetchUnreadCounts(userId, pages, controller.signal, listConversationsApi);
        if (!disposed) { setCounts(next); setError(''); }
      } catch {
        if (!disposed) setError('未读数量同步失败，当前显示可能不是最新状态');
      } finally { clearTimeout(timeout); if (active === controller) active = undefined; }
    }
    const start = setTimeout(() => void sync(), 250);
    const interval = setInterval(() => void sync(), 5000);
    const resume = () => void sync();
    document.addEventListener('visibilitychange', resume);
    window.addEventListener('online', resume);
    return () => {
      disposed = true; clearTimeout(start); clearInterval(interval); active?.abort();
      document.removeEventListener('visibilitychange', resume); window.removeEventListener('online', resume);
    };
  }, [userId, pages, version]);
  return { counts, error, refresh };
}
