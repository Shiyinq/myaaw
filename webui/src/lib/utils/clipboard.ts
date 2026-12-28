import { addToast } from '$lib/stores/toast.svelte';
import { logger } from '$lib/utils/logger';

/**
 * Writes text to the clipboard, falling back to a temporary textarea when the
 * Async Clipboard API is unavailable (e.g. non-HTTPS LAN origins).
 */
export async function copyText(text: string): Promise<boolean> {
	if (!text) return false;
	try {
		if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
			await navigator.clipboard.writeText(text);
			return true;
		}
	} catch {
		// Fall through to legacy execCommand fallback below.
	}
	if (typeof document === 'undefined') return false;
	try {
		const el = document.createElement('textarea');
		el.value = text;
		el.setAttribute('readonly', '');
		el.style.position = 'fixed';
		el.style.top = '-9999px';
		el.style.opacity = '0';
		document.body.appendChild(el);
		el.select();
		const ok = document.execCommand('copy');
		document.body.removeChild(el);
		return ok;
	} catch (err) {
		logger.error('Failed to copy to clipboard', err, { context: 'clipboard' });
		return false;
	}
}

/**
 * Copies text to clipboard and shows a success toast.
 * @param text - The string to copy
 * @param label - Descriptive name of what was copied (e.g., "API Key")
 */
export async function copyToClipboard(text: string, label = 'Content') {
	const ok = await copyText(text);
	if (ok) {
		addToast(`${label} copied to clipboard.`, 'success');
		return true;
	}
	addToast('Failed to copy content.', 'error');
	return false;
}
