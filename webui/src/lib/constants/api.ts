import { browser } from '$app/environment';
import { API_BASE_KEY } from './auth';

// `/api` keeps the same-origin proxy (tokens never leave this origin). An
// absolute URL (loopback, Tailscale, Cloudflare, ngrok, or an SSH forward)
// makes the browser call the control plane directly.
export const DEFAULT_API_BASE = '/api';

let desktopMode = false;

export function setDesktopApp(enabled: boolean): void {
	desktopMode = enabled;
}

// Detects the Wails v3 desktop WebView immediately on load (even before
// `/_webui/config` finishes), as well as via the explicit runtime config flag.
export function isDesktopApp(): boolean {
	if (desktopMode) return true;
	if (!browser) return false;
	const win = window as unknown as { __MYAAW_DESKTOP__?: boolean; wails?: unknown };
	if (win.__MYAAW_DESKTOP__ === true || typeof win.wails !== 'undefined') {
		return true;
	}
	const { protocol, hostname } = window.location;
	return (
		protocol === 'wails:' || hostname === 'wails.localhost' || hostname.endsWith('.wails.localhost')
	);
}

export function isMacDesktopApp(): boolean {
	if (!browser || !isDesktopApp()) return false;
	const win = window as unknown as { __MYAAW_PLATFORM__?: string };
	if (win.__MYAAW_PLATFORM__) {
		return win.__MYAAW_PLATFORM__ === 'darwin';
	}
	return /mac/i.test(navigator.platform || navigator.userAgent);
}

export function normalizeApiBase(value: string): string {
	let trimmed = value.trim().replace(/\/+$/, '');
	// Be forgiving when someone pastes the proxied path.
	if (/^https?:\/\//i.test(trimmed)) {
		trimmed = trimmed.replace(/\/api$/i, '');
	}
	return trimmed === '' ? DEFAULT_API_BASE : trimmed;
}

// True for the same-origin proxy and for any loopback origin. Used to decide
// whether a configured URL needs its own saved connection entry.
export function isLoopbackApiBase(value: string): boolean {
	const normalized = normalizeApiBase(value);
	if (normalized === DEFAULT_API_BASE) return true;
	try {
		const { hostname } = new URL(normalized);
		return hostname === 'localhost' || hostname === '127.0.0.1' || hostname === '::1';
	} catch {
		return false;
	}
}

let currentApiBase = browser
	? normalizeApiBase(localStorage.getItem(API_BASE_KEY) ?? '')
	: DEFAULT_API_BASE;

export function getApiBase(): string {
	return currentApiBase;
}

// Resolves the base prefix used for actual network/media requests.
// On Web/PWA it returns the configured API base unchanged.
// Inside the Wails desktop app, absolute http(s) URLs are routed through the
// same-origin Go reverse proxy (`/_webui/proxy/<scheme>/<host><basePath>`) so
// remote control planes work without CORS restrictions.
export function getRequestBase(base: string = currentApiBase): string {
	const normalized = normalizeApiBase(base);
	if (!isDesktopApp() || !/^https?:\/\//i.test(normalized)) {
		return normalized;
	}
	try {
		const parsed = new URL(normalized);
		const scheme = parsed.protocol.replace(/:$/, '').toLowerCase();
		const basePath = parsed.pathname.replace(/\/+$/, '');
		return `/_webui/proxy/${scheme}/${parsed.host}${basePath}`;
	} catch {
		return normalized;
	}
}

export function setApiBase(value: string): void {
	currentApiBase = normalizeApiBase(value);
	if (browser) {
		if (currentApiBase === DEFAULT_API_BASE) {
			localStorage.removeItem(API_BASE_KEY);
		} else {
			localStorage.setItem(API_BASE_KEY, currentApiBase);
		}
	}
}

// Only /health is unauthenticated on the control plane. Everything else needs
// the bearer token.
export const PUBLIC_ENDPOINTS = ['/health'];
