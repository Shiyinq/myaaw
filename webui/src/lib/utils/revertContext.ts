import { browser } from '$app/environment';

/**
 * Rejected files wait in localStorage until the user sends their next message,
 * then ride it as a model-only `<reverted_changes>` tag so the agent knows the
 * earlier edits are no longer on disk. Everything here is client-side: the
 * backend only stores whatever text the composer sends.
 */

const STORAGE_KEY = 'myaaw_pending_reverts';
const MAX_PATHS = 200;
const MAX_LISTED = 30;

type PendingMap = Record<string, string[]>;

function read(): PendingMap {
	if (!browser) return {};
	try {
		const raw = localStorage.getItem(STORAGE_KEY);
		const parsed: unknown = raw ? JSON.parse(raw) : {};
		if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
		const map: PendingMap = {};
		for (const [key, value] of Object.entries(parsed as Record<string, unknown>)) {
			if (Array.isArray(value)) {
				map[key] = value.filter((entry): entry is string => typeof entry === 'string');
			}
		}
		return map;
	} catch {
		return {};
	}
}

function write(map: PendingMap) {
	if (!browser) return;
	try {
		localStorage.setItem(STORAGE_KEY, JSON.stringify(map));
	} catch {
		// Storage can be full or disabled; the in-flight session still works.
	}
}

/** Stable key for one chat or group. */
export function revertContextKey(agent: string, conversationId: string): string {
	return `${agent}:${conversationId}`;
}

/** Remembers files a reject restored, for the next message in that chat. */
export function queueRevertedPaths(key: string, paths: string[]): void {
	if (!browser || !key || paths.length === 0) return;
	const map = read();
	const merged = Array.from(new Set([...(map[key] ?? []), ...paths]));
	map[key] = merged.slice(-MAX_PATHS);
	write(map);
}

/** Returns and forgets the queued paths, so one message carries them once. */
export function takeRevertedPaths(key: string): string[] {
	if (!browser || !key) return [];
	const map = read();
	const paths = map[key] ?? [];
	if (paths.length === 0) return [];
	delete map[key];
	write(map);
	return paths;
}

/** Puts paths back after a failed send, so the next message still carries them. */
export function restoreRevertedPaths(key: string, paths: string[]): void {
	queueRevertedPaths(key, paths);
}

/** Builds the model-only block prepended to the next user message. */
export function revertedChangesBlock(paths: string[]): string {
	const cleaned = Array.from(
		new Set(paths.map((path) => path.replace(/[<>\r\n]/g, ' ').trim()).filter(Boolean))
	);
	if (cleaned.length === 0) return '';
	const shown = cleaned.slice(0, MAX_LISTED);
	const more = cleaned.length - shown.length;
	const list = shown.join(', ') + (more > 0 ? ` and ${more} more` : '');
	return [
		'<reverted_changes>',
		`The user reverted files changed by an earlier turn. Their content is back to the state before that turn: ${list}.`,
		'Do not assume those edits are still present; read a file again before changing it.',
		'</reverted_changes>'
	].join('\n');
}

/**
 * Adds the block in front of a message body. Interaction envelopes must keep
 * their tag first, so callers skip this for machine-generated sends.
 */
export function withRevertContext(text: string, paths: string[]): string {
	const block = revertedChangesBlock(paths);
	if (!block) return text;
	return text ? `${block}\n\n${text}` : block;
}
