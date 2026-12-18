import { isChatEnvelope } from './chatEnvelope';

// 受理结果只发给发送人，不能将它当作已保存的聊天消息。
export function isChatPublishResult(data: Record<string, unknown>, userId: number): boolean {
  return data.type === 'chat_publish_result' &&
    (data.status === 'accepted' || data.status === 'unknown') &&
    data.fromUserId === userId &&
    (data.message === undefined || typeof data.message === 'string') &&
    isChatEnvelope({ ...data, type: 'chat' }, userId);
}
