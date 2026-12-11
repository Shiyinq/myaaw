import { isDesktopApp } from '$lib/constants/api';

// Matches desktop/open_external.go. The macOS WKWebView drops target="_blank"
// navigations, so the desktop shell opens them in the system browser instead.
const OPEN_EXTERNAL_PATH = '/_webui/open-external';

/** Resolves `href` against the current page and keeps only http(s) URLs. */
function resolveHttpUrl(href: string): string | null {
	try {
		const url = new URL(href, window.location.href);
		return url.protocol === 'http:' || url.protocol === 'https:' ? url.href : null;
	} catch {
		return null;
	}
}

/**
 * Opens a URL in a new browser tab, or in the system browser when running
 * inside the desktop app. Returns false when the URL could not be opened.
 */
export async function openExternalUrl(href: string): Promise<boolean> {
	const url = resolveHttpUrl(href);
	if (!url) return false;
	if (!isDesktopApp()) {
		return window.open(url, '_blank', 'noopener,noreferrer') !== null;
	}
	try {
		const response = await fetch(OPEN_EXTERNAL_PATH, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ url })
		});
		return response.ok;
	} catch {
		return false;
	}
}

/**
 * Desktop only: routes clicks on `<a target="_blank">` http(s) links to the
 * system browser. Returns a cleanup function.
 */
export function interceptExternalLinks(): () => void {
	const onClick = (event: MouseEvent) => {
		if (event.defaultPrevented || event.button !== 0) return;
		const anchor = (event.target as Element | null)?.closest?.('a[href]');
		if (!(anchor instanceof HTMLAnchorElement) || anchor.target !== '_blank') return;
		if (anchor.hasAttribute('download')) return;
		const url = resolveHttpUrl(anchor.href);
		if (!url) return;
		event.preventDefault();
		void openExternalUrl(url);
	};
	document.addEventListener('click', onClick);
	return () => document.removeEventListener('click', onClick);
}
