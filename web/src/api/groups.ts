import { request } from './auth';

export interface GroupInfo { id: number; name: string; ownerUserId: number; createdAt: number }
export interface GroupMember { userId: number; name: string; role: number; joinedAt: number }
export interface GroupsPage { list: GroupInfo[]; nextCursor: number; hasMore: boolean }
export interface GroupMembers { group: GroupInfo; list: GroupMember[] }
export const listGroupsApi = (beforeId = 0, signal?: AbortSignal): Promise<GroupsPage> =>
  request(`/groups?beforeId=${beforeId}&limit=20`, { method: 'GET', signal }, true, '/api/social');
export const createGroupApi = (name: string, memberIds: number[]): Promise<{ group: GroupInfo }> =>
  request('/groups', { method: 'POST', body: JSON.stringify({ name, memberIds }) }, true, '/api/social');
export const listGroupMembersApi = (id: number, signal?: AbortSignal): Promise<GroupMembers> =>
  request(`/groups/${id}/members`, { method: 'GET', signal }, true, '/api/social');
export const inviteGroupMembersApi = (id: number, memberIds: number[]): Promise<{ groupId: number }> =>
  request(`/groups/${id}/members`, { method: 'POST', body: JSON.stringify({ memberIds }) }, true, '/api/social');
export const leaveGroupApi = (id: number): Promise<{ groupId: number }> =>
  request(`/groups/${id}/membership`, { method: 'DELETE' }, true, '/api/social');
export const dissolveGroupApi = (id: number): Promise<{ groupId: number }> =>
  request(`/groups/${id}`, { method: 'DELETE' }, true, '/api/social');
