import { browser } from '$app/environment';
import { isDesktopApp, isMacDesktopApp, setDesktopApp } from '$lib/constants/api';
import { applyMacWindowControlsStyle } from '$lib/stores/preferences.svelte';
import type { Locale } from '$lib/i18n';
import type { LayoutLoad } from './$types';

export const ssr = false;
export const prerender = false;

interface RuntimeConfigResponse {
	apiUrl?: string;
	binaryInstalled?: boolean;
	publicMode?: boolean;
	webuiVersion?: string | null;
	desktop?: boolean;
}

const STORAGE_KEY = 'app_locale';

function readCookie(name: string): string | null {
	if (!browser) return null;
	const prefix = `${name}=`;
	for (const part of document.cookie.split(';')) {
		const trimmed = part.trim();
		if (trimmed.startsWith(prefix)) {
			return decodeURIComponent(trimmed.slice(prefix.length));
		}
	}
	return null;
}

function detectClientLocale(url: URL): Locale {
	if (!browser) return 'en';

	// 1. URL Priority (?lang=)
	const urlLocale = url.searchParams.get('lang');
	if (urlLocale === 'id' || urlLocale === 'en') {
		return urlLocale;
	}

	// 2. Stored preference (localStorage or cookie)
	try {
		const stored = localStorage.getItem(STORAGE_KEY);
		if (stored === 'id' || stored === 'en') {
			return stored;
		}
	} catch {
		// Private browsing can deny storage access.
	}
	const cookieLocale = readCookie(STORAGE_KEY);
	if (cookieLocale === 'id' || cookieLocale === 'en') {
		return cookieLocale;
	}

	// 3. Browser language
	const languages = navigator.languages?.length ? navigator.languages : [navigator.language];
	for (const lang of languages) {
		const code = (lang || '').split('-')[0].toLowerCase();
		if (code === 'id' || code === 'en') {
			return code;
		}
	}

	return 'en';
}

export const load: LayoutLoad = async ({ fetch, url }) => {
	const locale = detectClientLocale(url);

	if (!browser) {
		return {
			locale,
			apiUrl: '',
			binaryInstalled: false,
			publicMode: false,
			webuiVersion: null as string | null,
			desktop: false
		};
	}

	let desktop = isDesktopApp();
	let apiUrl = '';
	let binaryInstalled = false;
	// If the dashboard is hosted as pure static files (no Go webuiserver behind
	// `/_webui/config`), treat it as public mode so host-local `/setup` is hidden.
	let publicMode = !desktop;
	let webuiVersion: string | null = null;

	try {
		const response = await fetch('/_webui/config', { cache: 'no-store' });
		const contentType = response.headers.get('content-type') ?? '';
		if (response.ok && contentType.includes('application/json')) {
			const cfg = (await response.json()) as RuntimeConfigResponse;
			apiUrl = typeof cfg.apiUrl === 'string' ? cfg.apiUrl : '';
			binaryInstalled = cfg.binaryInstalled === true;
			publicMode = cfg.publicMode === true;
			webuiVersion =
				typeof cfg.webuiVersion === 'string' && cfg.webuiVersion.trim() !== ''
					? cfg.webuiVersion.trim()
					: null;
			if (cfg.desktop === true) {
				desktop = true;
			}
		}
	} catch {
		// Offline or pure static host: fall back to safe defaults above.
	}

	setDesktopApp(desktop);
	if (desktop) {
		document.documentElement.dataset.desktopApp = '1';
	} else {
		delete document.documentElement.dataset.desktopApp;
	}
	if (isMacDesktopApp()) {
		document.documentElement.dataset.desktopMacos = '1';
		applyMacWindowControlsStyle();
	} else {
		delete document.documentElement.dataset.desktopMacos;
		delete document.documentElement.dataset.desktopMacosStyle;
	}

	return {
		locale,
		apiUrl,
		binaryInstalled,
		publicMode,
		webuiVersion,
		desktop
	};
};
