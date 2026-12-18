export interface HistoryMessage {
  id: string;
  fromUserId: number;
  toUserId: number;
  content: string;
  sentAt: number;
  readAt?: number; // 旧缓存和WS消息可能未携带；正数表示接收方已读。
  groupId?: number;
}

export interface ChatHistoryResponse {
  list: HistoryMessage[];
  nextCursor: string;
  hasMore: boolean;
}

export interface Conversation {
  conversationId: string;
  peerUserId: number;
  name: string;
  lastMessage: HistoryMessage;
  unreadCount: number;
}

export interface MarkMessagesReadResponse {
  updatedCount: number;
}

export interface ListConversationsResponse {
  list: Conversation[];
  nextCursor: string;
  hasMore: boolean;
}
