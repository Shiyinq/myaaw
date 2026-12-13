export interface LoginRequest {
	username: string;
	password: string;
}

export interface LoginResponse {
	token: string;
	expires_at: string;
	user_id: number;
	role?: string;
	must_change_password?: boolean;
}

export interface RefreshResponse {
	token: string;
	expires_at: string;
}

export interface MeResponse {
	username: string;
	user_id: number;
	role?: string;
	must_change_password?: boolean;
}

export interface ChangePasswordRequest {
	current_password: string;
	new_password: string;
}

export interface ChangeUsernameRequest {
	password: string;
	new_username: string;
}

export type LoginStatus = 'active' | 'expired' | 'revoked';

export interface AuthLoginItem {
	id: string;
	client: string;
	browser: string;
	os: string;
	device_name: string | null;
	last_ip: string;
	is_local?: boolean;
	created_at: string;
	last_seen_at: string;
	expires_at?: string;
	absolute_expires_at?: string;
	revoked_at?: string | null;
	revoked_reason?: string | null;
	status: LoginStatus;
	current: boolean;
	created_ip?: string;
	user_agent?: string;
}

export interface AuthLoginsResponse {
	logins: AuthLoginItem[];
	next_cursor?: string;
}

export interface ListLoginsParams {
	status?: 'active' | 'history' | 'all';
	limit?: number;
	cursor?: string;
}

export interface LogoutAllResponse {
	revoked: number;
}
