import { browser } from '$app/environment';
import { goto } from '$app/navigation';
import { getRequestBase, isDesktopApp } from '$lib/constants';
import { accessToken } from '$lib/stores/accessToken.svelte';
import { authStatus, isAuthenticated } from '$lib/stores/authStatus.svelte';
import type { ApiError, RefreshResponse } from '$lib/types';

export interface ClientOptions extends Omit<RequestInit, 'body'> {
	body?: unknown;
	responseType?: 'json' | 'text';
}

export interface RefreshOptions {
	staleToken?: string;
	redirectOnUnauthorized?: boolean;
	broadcastLogoutOnUnauthorized?: boolean;
}

type AuthChannelMessage =
	| { type: 'token'; token: string; expiresAt: string; apiBase: string }
	| { type: 'logout'; apiBase: string };

const AUTH_CHANNEL_NAME = 'myaaw-auth';
const AUTH_LOCK_NAME = 'myaaw-auth-refresh';
const PROACTIVE_REFRESH_LEAD_MS = 60_000;
const PROACTIVE_REFRESH_MIN_DELAY_MS = 5_000;
const GRACE_WAIT_MS = 300;
const MAX_GRACE_RETRIES = 1;

let refreshPromise: Promise<string> | null = null;
let proactiveTimer: ReturnType<typeof setTimeout> | null = null;
let visibilityBound = false;
let authChannel: BroadcastChannel | null = null;

const authClearedListeners = new Set<() => void>();
const tokenWaiters = new Set<(token: string) => void>();

export function isUnauthorizedError(error: unknown): boolean {
	return (error as ApiError | undefined)?.status === 401;
}

export function onAuthCleared(listener: () => void): () => void {
	authClearedListeners.add(listener);
	return () => {
		authClearedListeners.delete(listener);
	};
}

function notifyAuthCleared() {
	for (const listener of authClearedListeners) {
		try {
			listener();
		} catch {
			// Isolate listener failures so auth cleanup always completes.
		}
	}
}

function shouldRedirectToLogin(): boolean {
	if (!browser) return false;
	const pathname = location.pathname;
	if (pathname === '/login' || pathname.startsWith('/offline') || pathname.startsWith('/setup')) {
		return false;
	}
	if (pathname === '/' && !isDesktopApp()) {
		return false;
	}
	return true;
}

function ensureAuthChannel(): BroadcastChannel | null {
	if (!browser || typeof BroadcastChannel === 'undefined') return null;
	if (authChannel) return authChannel;
	try {
		authChannel = new BroadcastChannel(AUTH_CHANNEL_NAME);
		authChannel.addEventListener('message', (event: MessageEvent<AuthChannelMessage>) => {
			const msg = event.data;
			if (!msg || typeof msg !== 'object') return;
			if (msg.apiBase !== getRequestBase()) return;

			if (msg.type === 'token' && typeof msg.token === 'string' && msg.token !== '') {
				accessToken.set(msg.token, msg.expiresAt ?? '');
				isAuthenticated.set(true);
				authStatus.setBootError('');
				authStatus.setReady(true);
				scheduleProactiveRefresh();
				for (const waiter of tokenWaiters) {
					waiter(msg.token);
				}
				return;
			}

			if (msg.type === 'logout') {
				authStatus.setBootError('');
				authStatus.setReady(true);
				clearLocalAuthState({ broadcast: false, redirect: true });
			}
		});
	} catch {
		authChannel = null;
	}
	return authChannel;
}

export function broadcastAuthToken(token: string, expiresAt: string): void {
	const channel = ensureAuthChannel();
	if (!channel || !token) return;
	try {
		const message: AuthChannelMessage = {
			type: 'token',
			token,
			expiresAt,
			apiBase: getRequestBase()
		};
		channel.postMessage(message);
	} catch {
		// Ignore channel errors (e.g. closed channel during unload).
	}
}

export function broadcastAuthLogout(): void {
	const channel = ensureAuthChannel();
	if (!channel) return;
	try {
		const message: AuthChannelMessage = {
			type: 'logout',
			apiBase: getRequestBase()
		};
		channel.postMessage(message);
	} catch {
		// Ignore channel errors.
	}
}

export function clearProactiveRefresh(): void {
	if (proactiveTimer !== null) {
		clearTimeout(proactiveTimer);
		proactiveTimer = null;
	}
}

function bindVisibilityRefresh() {
	if (!browser || visibilityBound || typeof document === 'undefined') return;
	visibilityBound = true;
	document.addEventListener('visibilitychange', () => {
		if (document.visibilityState !== 'visible') return;
		if (!isAuthenticated.value) return;

		const expiresMs = Date.parse(accessToken.expiresAt);
		if (
			!accessToken.value ||
			Number.isNaN(expiresMs) ||
			expiresMs - Date.now() <= PROACTIVE_REFRESH_LEAD_MS
		) {
			void refreshAccessToken({ redirectOnUnauthorized: true }).catch(() => {
				// 401 already cleared auth state; transient 5xx/network errors stay logged in.
			});
			return;
		}
		scheduleProactiveRefresh();
	});
}

export function scheduleProactiveRefresh(): void {
	clearProactiveRefresh();
	if (!browser || !accessToken.value || !accessToken.expiresAt) return;

	ensureAuthChannel();
	bindVisibilityRefresh();

	const expiresMs = Date.parse(accessToken.expiresAt);
	if (Number.isNaN(expiresMs)) return;

	const remainingMs = expiresMs - Date.now();
	const delayMs =
		remainingMs > PROACTIVE_REFRESH_LEAD_MS * 2
			? remainingMs - PROACTIVE_REFRESH_LEAD_MS
			: Math.max(PROACTIVE_REFRESH_MIN_DELAY_MS, Math.floor(remainingMs * 0.75));

	proactiveTimer = setTimeout(() => {
		proactiveTimer = null;
		if (!isAuthenticated.value || !accessToken.value) return;
		if (typeof document !== 'undefined' && document.visibilityState !== 'visible') return;

		void refreshAccessToken({ redirectOnUnauthorized: true }).catch(() => {
			// 401 already cleared auth state; transient 5xx/network errors stay logged in.
		});
	}, delayMs);
}

export function clearLocalAuthState(
	options: { broadcast?: boolean; redirect?: boolean } = {}
): void {
	clearProactiveRefresh();
	accessToken.clear();
	isAuthenticated.set(false);
	notifyAuthCleared();
	if (options.broadcast) {
		broadcastAuthLogout();
	}
	if (options.redirect && shouldRedirectToLogin()) {
		void goto('/login', { replaceState: true });
	}
}

function waitForBroadcastToken(staleToken: string, timeoutMs: number): Promise<string | null> {
	if (accessToken.value && accessToken.value !== staleToken && !accessToken.isExpired) {
		return Promise.resolve(accessToken.value);
	}
	ensureAuthChannel();
	return new Promise((resolve) => {
		let settled = false;
		const finish = (token: string | null) => {
			if (settled) return;
			settled = true;
			tokenWaiters.delete(onToken);
			clearTimeout(timer);
			resolve(token);
		};
		const onToken = (token: string) => {
			if (token && token !== staleToken) {
				finish(token);
			}
		};
		const timer = setTimeout(() => finish(null), timeoutMs);
		tokenWaiters.add(onToken);
	});
}

async function runWithRefreshLock<T>(fn: () => Promise<T>): Promise<T> {
	const locks = browser ? navigator?.locks : undefined;
	if (locks && typeof locks.request === 'function') {
		return locks.request(AUTH_LOCK_NAME, fn);
	}
	return fn();
}

export function refreshAccessToken(options: RefreshOptions = {}): Promise<string> {
	if (refreshPromise) return refreshPromise;

	ensureAuthChannel();
	const staleToken = options.staleToken ?? accessToken.value;
	const wasAuthenticated = isAuthenticated.value || Boolean(accessToken.value);

	refreshPromise = runWithRefreshLock(async () => {
		// Another tab may have already rotated and broadcast a fresh token while we waited for the lock.
		if (accessToken.value && accessToken.value !== staleToken && !accessToken.isExpired) {
			isAuthenticated.set(true);
			scheduleProactiveRefresh();
			return accessToken.value;
		}

		for (let attempt = 0; attempt <= MAX_GRACE_RETRIES; attempt++) {
			const response = await fetch(`${getRequestBase()}/auth/refresh`, {
				method: 'POST',
				credentials: 'include',
				headers: {
					'X-Myaaw-Client': 'web'
				}
			});

			if (response.ok) {
				const data = (await response.json()) as RefreshResponse;
				if (!data?.token) {
					throw {
						detail: 'Refresh response missing access token',
						status: 500
					} as ApiError;
				}
				accessToken.set(data.token, data.expires_at ?? '');
				isAuthenticated.set(true);
				scheduleProactiveRefresh();
				broadcastAuthToken(data.token, data.expires_at ?? '');
				return data.token;
			}

			const apiErr = (await toApiError(response)) as ApiError & { code?: string };

			if (response.status === 401) {
				if (apiErr.code === 'refresh_in_progress' && attempt < MAX_GRACE_RETRIES) {
					const received = await waitForBroadcastToken(staleToken, GRACE_WAIT_MS);
					if (received) {
						return received;
					}
					continue;
				}

				clearLocalAuthState({
					broadcast:
						apiErr.code === 'refresh_in_progress'
							? false
							: (options.broadcastLogoutOnUnauthorized ?? wasAuthenticated),
					redirect: options.redirectOnUnauthorized ?? true
				});
				throw apiErr;
			}

			// Non-401 (e.g. 502/503/500): throw without logging out or clearing auth state.
			throw apiErr;
		}

		// Unreachable, satisfies TypeScript control-flow analysis.
		throw { detail: 'Refresh failed', status: 401 } as ApiError;
	}).finally(() => {
		refreshPromise = null;
	});

	return refreshPromise;
}

if (browser) {
	ensureAuthChannel();
	bindVisibilityRefresh();
}

export async function toApiError(response: Response): Promise<ApiError> {
	const contentType = response.headers.get('content-type') ?? '';
	let payload: unknown = null;

	if (contentType.includes('application/json')) {
		payload = await response.json().catch(() => null);
	} else {
		payload = await response.text().catch(() => '');
	}

	if (typeof payload === 'object' && payload !== null) {
		return { ...(payload as Record<string, unknown>), status: response.status } as ApiError;
	}

	return {
		detail: typeof payload === 'string' && payload !== '' ? payload : response.statusText,
		status: response.status
	};
}

function isAuthPath(path: string): boolean {
	return path === '/auth' || path.startsWith('/auth/') || path.startsWith('/auth?');
}

function isRefreshExcludedPath(path: string): boolean {
	return (
		path === '/auth/refresh' ||
		path.startsWith('/auth/refresh?') ||
		path === '/auth/login' ||
		path.startsWith('/auth/login?') ||
		path === '/auth/logout' ||
		path.startsWith('/auth/logout?')
	);
}

function isRawBody(body: unknown): body is BodyInit {
	return (
		typeof body === 'string' ||
		(typeof FormData !== 'undefined' && body instanceof FormData) ||
		(typeof URLSearchParams !== 'undefined' && body instanceof URLSearchParams) ||
		(typeof Blob !== 'undefined' && body instanceof Blob) ||
		(typeof ArrayBuffer !== 'undefined' && body instanceof ArrayBuffer)
	);
}

async function executeRequest(
	path: string,
	options: ClientOptions,
	retried: boolean
): Promise<Response> {
	const headers = new Headers(options.headers);
	const sentToken = accessToken.value;
	if (sentToken) {
		headers.set('Authorization', `Bearer ${sentToken}`);
	}

	const authEndpoint = isAuthPath(path);
	if (authEndpoint && !headers.has('X-Myaaw-Client')) {
		headers.set('X-Myaaw-Client', 'web');
	}

	const body = options.body;
	let payload: BodyInit | null | undefined;
	if (body === undefined || body === null) {
		payload = body;
	} else if (isRawBody(body)) {
		payload = body;
	} else {
		headers.set('Content-Type', 'application/json');
		payload = JSON.stringify(body);
	}

	const response = await fetch(`${getRequestBase()}${path}`, {
		method: options.method,
		headers,
		body: payload,
		signal: options.signal,
		credentials: options.credentials ?? (authEndpoint ? 'include' : 'same-origin'),
		cache: options.cache,
		redirect: options.redirect,
		referrer: options.referrer,
		referrerPolicy: options.referrerPolicy,
		integrity: options.integrity,
		keepalive: options.keepalive,
		mode: options.mode
	});

	if (response.status === 401) {
		if (isRefreshExcludedPath(path)) {
			return response;
		}
		if (!retried) {
			await refreshAccessToken({
				staleToken: sentToken,
				redirectOnUnauthorized: true
			});
			return executeRequest(path, options, true);
		}
		clearLocalAuthState({ broadcast: true, redirect: true });
		throw await toApiError(response);
	}

	return response;
}

export async function request(path: string, options: ClientOptions = {}): Promise<Response> {
	return executeRequest(path, options, false);
}

export async function client<T>(path: string, options: ClientOptions = {}): Promise<T> {
	const response = await request(path, options);

	if (!response.ok) {
		throw await toApiError(response);
	}
	if (response.status === 204) {
		return undefined as T;
	}
	if (options.responseType === 'text') {
		return (await response.text()) as T;
	}

	const contentType = response.headers.get('content-type') ?? '';
	if (contentType.includes('application/json')) {
		return (await response.json()) as T;
	}
	return (await response.text()) as T;
}

export function agentPath(name: string, suffix: string): string {
	return `/agents/${encodeURIComponent(name)}${suffix}`;
}
