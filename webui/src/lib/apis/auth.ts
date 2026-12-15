import { client } from './client';
import type {
	AuthLoginItem,
	AuthLoginsResponse,
	ChangePasswordRequest,
	ChangeUsernameRequest,
	ListLoginsParams,
	LoginRequest,
	LoginResponse,
	LogoutAllResponse,
	MeResponse,
	OKResponse,
	RefreshResponse
} from '$lib/types';

export const auth = {
	login: (payload: LoginRequest) =>
		client<LoginResponse>('/auth/login', { method: 'POST', body: payload }),
	refresh: () => client<RefreshResponse>('/auth/refresh', { method: 'POST' }),
	me: () => client<MeResponse>('/auth/me'),
	logout: () => client<void>('/auth/logout', { method: 'POST' }),
	changePassword: (payload: ChangePasswordRequest) =>
		client<OKResponse>('/auth/change-password', { method: 'POST', body: payload }),
	changeUsername: (payload: ChangeUsernameRequest) =>
		client<MeResponse>('/auth/username', { method: 'PUT', body: payload }),
	listLogins: (params?: ListLoginsParams) => {
		const query = new URLSearchParams();
		if (params?.status) query.set('status', params.status);
		if (params?.limit !== undefined) query.set('limit', String(params.limit));
		if (params?.cursor) query.set('cursor', params.cursor);
		const qs = query.toString();
		return client<AuthLoginsResponse>(`/auth/logins${qs ? `?${qs}` : ''}`);
	},
	getLogin: (id: string) => client<AuthLoginItem>(`/auth/logins/${encodeURIComponent(id)}`),
	revokeLogin: (id: string) =>
		client<void>(`/auth/logins/${encodeURIComponent(id)}`, { method: 'DELETE' }),
	logoutAll: () => client<LogoutAllResponse>('/auth/logout-all', { method: 'POST' })
};
