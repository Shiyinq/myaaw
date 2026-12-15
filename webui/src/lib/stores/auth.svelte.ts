import { auth as authApi } from '$lib/apis/auth';
import {
	broadcastAuthToken,
	clearLocalAuthState,
	isUnauthorizedError,
	onAuthCleared,
	refreshAccessToken,
	scheduleProactiveRefresh
} from '$lib/apis/client';
import { accessToken } from '$lib/stores/accessToken.svelte';
import { authStatus, isAuthenticated } from '$lib/stores/authStatus.svelte';
import { isInitialDataLoaded } from '$lib/stores/global.svelte';
import { settingsStore } from '$lib/stores/settings.svelte';
import { getErrorMessage } from '$lib/utils/api';
import { logger } from '$lib/utils/logger';
import type {
	AuthLoginItem,
	AuthLoginsResponse,
	ChangePasswordRequest,
	ChangeUsernameRequest,
	ListLoginsParams,
	LoginRequest,
	LogoutAllResponse,
	MeResponse
} from '$lib/types';

let isLoading = $state(false);
let error = $state('');
let profile = $state<MeResponse | null>(null);
let profileError = $state('');

onAuthCleared(() => {
	profile = null;
	profileError = '';
	isInitialDataLoaded.value = false;
	settingsStore.reset();
});

export const authStore = {
	get isLoading() {
		return isLoading;
	},
	get error() {
		return error;
	},
	get profile() {
		return profile;
	},
	get profileError() {
		return profileError;
	},
	get mustChangePassword() {
		return profile?.must_change_password === true;
	},

	async bootstrapSession(): Promise<'authenticated' | 'unauthenticated' | 'error'> {
		if (accessToken.value && !accessToken.isExpired) {
			isAuthenticated.set(true);
			scheduleProactiveRefresh();
			authStatus.setBootError('');
			authStatus.setReady(true);
			return 'authenticated';
		}

		authStatus.setBootError('');
		try {
			await refreshAccessToken({
				redirectOnUnauthorized: false,
				broadcastLogoutOnUnauthorized: false
			});
			authStatus.setBootError('');
			authStatus.setReady(true);
			return 'authenticated';
		} catch (err) {
			if (isUnauthorizedError(err)) {
				authStatus.setBootError('');
				authStatus.setReady(true);
				return 'unauthenticated';
			}
			authStatus.setBootError(getErrorMessage(err));
			authStatus.setReady(false);
			logger.warn('Session bootstrap failed (transient error)', err, { context: 'authStore' });
			return 'error';
		}
	},

	async login(credentials: LoginRequest) {
		isLoading = true;
		error = '';
		try {
			const response = await authApi.login(credentials);
			accessToken.set(response.token, response.expires_at);
			try {
				await Promise.all([authStore.loadProfile(), settingsStore.loadOnce(true)]);
			} catch (err) {
				accessToken.clear();
				throw err;
			}
			isInitialDataLoaded.value = true;
			isAuthenticated.set(true);
			authStatus.setBootError('');
			authStatus.setReady(true);
			scheduleProactiveRefresh();
			broadcastAuthToken(response.token, response.expires_at);
			return response;
		} catch (err) {
			error = getErrorMessage(err);
			logger.error('Login failed', err, { context: 'authStore' });
			throw err;
		} finally {
			isLoading = false;
		}
	},

	async logout() {
		try {
			await authApi.logout();
		} catch (err) {
			logger.warn('Logout request failed', err, { context: 'authStore' });
		} finally {
			clearLocalAuthState({ broadcast: true, redirect: false });
		}
	},

	async loadProfile() {
		profileError = '';
		try {
			profile = await authApi.me();
			return profile;
		} catch (err) {
			profileError = getErrorMessage(err);
			logger.error('Failed to load profile', err, { context: 'authStore' });
			throw err;
		}
	},

	async changePassword(payload: ChangePasswordRequest) {
		await authApi.changePassword(payload);
		clearLocalAuthState({ broadcast: true, redirect: false });
	},

	async changeUsername(payload: ChangeUsernameRequest) {
		profile = await authApi.changeUsername(payload);
		return profile;
	},

	listLogins(params?: ListLoginsParams): Promise<AuthLoginsResponse> {
		return authApi.listLogins(params);
	},

	getLogin(id: string): Promise<AuthLoginItem> {
		return authApi.getLogin(id);
	},

	async revokeLogin(id: string, isCurrent = false): Promise<void> {
		await authApi.revokeLogin(id);
		if (isCurrent) {
			clearLocalAuthState({ broadcast: true, redirect: true });
		}
	},

	async logoutAll(): Promise<LogoutAllResponse> {
		const res = await authApi.logoutAll();
		clearLocalAuthState({ broadcast: true, redirect: true });
		return res;
	},

	clearLocalSession(options: { redirect?: boolean } = {}) {
		clearLocalAuthState({ broadcast: true, redirect: options.redirect ?? true });
	},

	clearSession(options: { redirect?: boolean } = {}) {
		clearLocalAuthState({ broadcast: true, redirect: options.redirect ?? true });
	},

	clearError() {
		error = '';
	}
};
