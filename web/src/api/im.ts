import { request } from './auth';
import { ChatHistoryResponse, ListConversationsResponse, MarkMessagesReadResponse } from '../types/im';

export function listGroupHistoryApi(groupId: number, beforeId = '', limit = 20, signal?: AbortSignal): Promise<ChatHistoryResponse> {
  const query = new URLSearchParams({ limit: String(limit) });
  if (beforeId) query.set('beforeId', beforeId);
  return request(`/groups/${groupId}/messages?${query}`, { method: 'GET', signal }, true, '/api/im');
}

export function markMessagesReadApi(
  friendUserId: number, messageIds: string[], signal?: AbortSignal,
): Promise<MarkMessagesReadResponse> {
  return request<MarkMessagesReadResponse>(`/messages/${friendUserId}/read`, {
    method: 'POST', body: JSON.stringify({ messageIds }), signal,
  }, true, '/api/im');
}

export function listConversationsApi(
  beforeId = '', limit = 20, signal?: AbortSignal,
): Promise<ListConversationsResponse> {
  const query = new URLSearchParams({ limit: String(limit) });
  if (beforeId) query.set('beforeId', beforeId);
  return request<ListConversationsResponse>(
    `/conversations?${query.toString()}`,
    { method: 'GET', signal }, true, '/api/im',
  );
}

export function listChatHistoryApi(
  friendUserId: number, beforeId = '', limit = 20, signal?: AbortSignal,
): Promise<ChatHistoryResponse> {
  const query = new URLSearchParams({ limit: String(limit) });
  if (beforeId) query.set('beforeId', beforeId);
  return request<ChatHistoryResponse>(
    `/messages/${friendUserId}?${query.toString()}`,
    { method: 'GET', signal }, true, '/api/im',
  );
}
