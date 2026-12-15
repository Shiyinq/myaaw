import { browser } from '$app/environment';
import { client, onAuthCleared } from '$lib/apis/client';
import { accessToken } from '$lib/stores/accessToken.svelte';

interface SignedEntry {
	suffix: string;
	exp: number;
}

interface SignResponse {
	expires_at: number;
	urls: Record<string, string>;
}

const MAX_BATCH_SIZE = 200;
const REFRESH_MARGIN_MS = 60_000;
const FAILURE_COOLDOWN_MS = 15_000;

/** Signed query suffixes keyed by groupId and `<msgId>/<storedName>`. Reactive, so uploadUrl re-renders. */
const cache = $state<Record<string, SignedEntry>>({});
/** Paths each group asked for, re-signed when the tab becomes visible again. */
const watched = new Map<string, Set<string>>();
/** Pending relative paths queued during a render pass, flushed in a microtask. */
const pendingBatches = new Map<string, Set<string>>();
/** Keys currently being signed so duplicate requests are coalesced. */
const inFlight = new Set<string>();
/** Short backoff per key after a signing error so render never spins. */
const failedUntil = new Map<string, number>();

let listening = false;
let flushScheduled = false;

onAuthCleared(() => {
	for (const k of Object.keys(cache)) {
		delete cache[k];
	}
	watched.clear();
	pendingBatches.clear();
	inFlight.clear();
	failedUntil.clear();
});

function cacheKey(groupId: string, relPath: string): string {
	return `${groupId}\u0000${relPath}`;
}

function uploadRelPath(messageId: string, storedName: string): string {
	return `${messageId}/${storedName}`;
}

function isUsable(entry: SignedEntry | undefined): boolean {
	if (!entry || !entry.suffix) return false;
	return entry.exp * 1000 - Date.now() >= REFRESH_MARGIN_MS;
}

function listenOnce() {
	if (listening || !browser) return;
	listening = true;
	document.addEventListener('visibilitychange', () => {
		if (document.visibilityState !== 'visible') return;
		if (!accessToken.value) return;
		failedUntil.clear();
		for (const [groupId, paths] of watched) {
			void ensureGroupUploadsSigned(groupId, [...paths]);
		}
	});
}

function queueSign(groupId: string, relPath: string) {
	if (!browser || !groupId || !relPath || !accessToken.value) return;
	const k = cacheKey(groupId, relPath);
	if (inFlight.has(k)) return;
	const retryAfter = failedUntil.get(k);
	if (retryAfter !== undefined && Date.now() < retryAfter) return;

	let set = pendingBatches.get(groupId);
	if (!set) {
		set = new Set<string>();
		pendingBatches.set(groupId, set);
	}
	set.add(relPath);

	if (!flushScheduled) {
		flushScheduled = true;
		queueMicrotask(() => {
			flushScheduled = false;
			const batches = [...pendingBatches.entries()];
			pendingBatches.clear();
			for (const [gid, relPaths] of batches) {
				void ensureGroupUploadsSigned(gid, [...relPaths]);
			}
		});
	}
}

/**
 * Returns a valid signed query suffix (`exp=...&sig=...`) for a group upload,
 * or an empty string while signing is queued/in-flight.
 */
export function groupUploadSignedSuffix(
	groupId: string,
	messageId: string,
	storedName: string
): string {
	if (!groupId || !messageId || !storedName) return '';
	const relPath = uploadRelPath(messageId, storedName);
	const entry = cache[cacheKey(groupId, relPath)];
	if (isUsable(entry)) {
		return entry.suffix;
	}
	queueSign(groupId, relPath);
	return '';
}

/** Signs the group upload paths (`<msgId>/<storedName>`) that do not have a usable signature yet. */
export async function ensureGroupUploadsSigned(groupId: string, paths: string[]): Promise<void> {
	if (!browser || !groupId || !accessToken.value) return;
	const unique = [...new Set(paths.filter((p) => p && p.includes('/')))];
	if (unique.length === 0) return;

	listenOnce();
	const entry = watched.get(groupId) ?? new Set<string>();
	unique.forEach((p) => entry.add(p));
	watched.set(groupId, entry);

	const wanted = unique.filter((p) => {
		const k = cacheKey(groupId, p);
		return !isUsable(cache[k]) && !inFlight.has(k);
	});
	if (wanted.length === 0) return;

	for (let i = 0; i < wanted.length; i += MAX_BATCH_SIZE) {
		const chunk = wanted.slice(i, i + MAX_BATCH_SIZE);
		for (const p of chunk) {
			inFlight.add(cacheKey(groupId, p));
		}
		try {
			const response = await client<SignResponse>(
				`/groups/${encodeURIComponent(groupId)}/uploads/sign`,
				{
					method: 'POST',
					body: { paths: chunk }
				}
			);
			const exp = Number(response?.expires_at ?? 0);
			const urls = response?.urls ?? {};
			for (const p of chunk) {
				const k = cacheKey(groupId, p);
				const suffix = urls[p];
				if (suffix) {
					cache[k] = { suffix, exp };
					failedUntil.delete(k);
				} else {
					failedUntil.set(k, Date.now() + FAILURE_COOLDOWN_MS);
				}
			}
		} catch {
			const until = Date.now() + FAILURE_COOLDOWN_MS;
			for (const p of chunk) {
				failedUntil.set(cacheKey(groupId, p), until);
			}
		} finally {
			for (const p of chunk) {
				inFlight.delete(cacheKey(groupId, p));
			}
		}
	}
}
