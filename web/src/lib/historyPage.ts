import { ChatHistoryResponse } from '../types/im';

const objectID = /^[a-f0-9]{24}$/i;

// 私聊与群聊复用分页UI，但必须分别校验消息目标，不能按数值相同就混合。
export function isValidHistoryPage(value: ChatHistoryResponse, userId: number, peerId: number, cursor: string, groupId?: number): boolean {
  if (!value || !Array.isArray(value.list) || value.list.length > 20 || typeof value.hasMore !== 'boolean' ||
      typeof value.nextCursor !== 'string' || (value.hasMore && (!value.list.length || !objectID.test(value.nextCursor) ||
        value.nextCursor === cursor || value.nextCursor !== value.list[value.list.length - 1]?.id))) return false;
  let previous = cursor.toLowerCase();
  return value.list.every(item => {
    if (!item || typeof item.id !== 'string' || !objectID.test(item.id) ||
        typeof item.content !== 'string' || !Number.isSafeInteger(item.sentAt) || item.sentAt <= 0 ||
        !Number.isSafeInteger(item.fromUserId) || item.fromUserId <= 0 ||
        (previous && item.id.toLowerCase() >= previous)) return false;
    previous = item.id.toLowerCase();
    return groupId ? item.groupId === groupId && item.toUserId === 0 : !item.groupId &&
      ((item.fromUserId === userId && item.toUserId === peerId) ||
       (item.fromUserId === peerId && item.toUserId === userId));
  });
}
