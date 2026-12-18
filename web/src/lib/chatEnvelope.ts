// WS报文只携带一种目标：双人聊天的toUserId，或群聊的groupId。
export function isChatEnvelope(data: Record<string, unknown>, userId: number): boolean {
  const common = typeof data.id === 'string' && /^[a-f0-9]{24}$/i.test(data.id) &&
    Number.isSafeInteger(data.fromUserId) && (data.fromUserId as number) > 0 &&
    typeof data.content === 'string' && data.content.trim().length > 0 && Array.from(data.content).length <= 1000 &&
    Number.isSafeInteger(data.sentAt) && (data.sentAt as number) > 0;
  if (!common) return false;
  if (data.type === 'group_chat') return Number.isSafeInteger(data.groupId) && (data.groupId as number) > 0 && data.toUserId === 0;
  return data.type === 'chat' && !data.groupId && Number.isSafeInteger(data.toUserId) &&
    (data.toUserId as number) > 0 && data.fromUserId !== data.toUserId &&
    (data.fromUserId === userId || data.toUserId === userId);
}
