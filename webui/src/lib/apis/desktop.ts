export type DesktopUpdatePhase =
	| 'idle'
	| 'checking'
	| 'upgrading_cli'
	| 'downloading'
	| 'verifying'
	| 'ready_to_restart'
	| 'installing'
	| 'restarting'
	| 'done'
	| 'error';

export interface DesktopInfo {
	version: string;
	commit: string;
	os: string;
	arch: string;
	localCliInstalled: boolean;
	localCliPath: string;
	canSelfUpdate: boolean;
	cannotUpdateReason: string;
}

export interface DesktopLocalCliStatus {
	installed: boolean;
	currentVersion: string;
	updateAvailable: boolean;
	webuiInstalled: boolean;
	webuiVersion: string;
	webuiUpdateAvailable: boolean;
}

export interface DesktopUpdateCheck {
	checkedAt: string;
	currentVersion: string;
	commit: string;
	os: string;
	arch: string;
	latestVersion: string;
	releaseUrl: string;
	releaseNotes: string;
	desktopUpdateAvailable: boolean;
	desktopAssetName: string;
	desktopAssetSize: number;
	canSelfUpdate: boolean;
	cannotUpdateReason: string;
	localCli: DesktopLocalCliStatus;
}

export interface DesktopUpdateApplyRequest {
	updateDesktop: boolean;
	upgradeLocalCli: boolean;
}

export interface DesktopUpdateStatus {
	running: boolean;
	phase: DesktopUpdatePhase;
	message: string;
	error: string;
	bytesDownloaded: number;
	bytesTotal: number;
	progressPercent?: number | null;
	logs: string[];
	cliUpgraded: boolean;
	desktopUpdated: boolean;
	pendingVersion?: string;
}

const DESKTOP_INFO_PATH = '/_desktop/info';
const DESKTOP_UPDATE_CHECK_PATH = '/_desktop/update/check';
const DESKTOP_UPDATE_APPLY_PATH = '/_desktop/update/apply';
const DESKTOP_UPDATE_RESTART_PATH = '/_desktop/update/restart';
const DESKTOP_UPDATE_STATUS_PATH = '/_desktop/update/status';
const DESKTOP_UPDATE_EVENTS_PATH = '/_desktop/update/events';

async function readErrorMessage(response: Response, fallback: string): Promise<string> {
	try {
		const contentType = response.headers.get('content-type') ?? '';
		if (contentType.includes('application/json')) {
			const body = (await response.json()) as { error?: unknown; message?: unknown };
			if (typeof body.error === 'string' && body.error.trim() !== '') return body.error.trim();
			if (typeof body.message === 'string' && body.message.trim() !== '') {
				return body.message.trim();
			}
		} else {
			const text = (await response.text()).trim();
			if (text !== '') return text;
		}
	} catch {
		// Ignore parse failures and fall back to status text.
	}
	return response.statusText ? `${fallback} (${response.statusText})` : fallback;
}

function isStatusPayload(value: unknown): value is DesktopUpdateStatus {
	return (
		typeof value === 'object' &&
		value !== null &&
		typeof (value as DesktopUpdateStatus).phase === 'string'
	);
}

function normalizeStatus(raw: Partial<DesktopUpdateStatus>): DesktopUpdateStatus {
	return {
		running: Boolean(raw.running),
		phase: (raw.phase ?? 'idle') as DesktopUpdatePhase,
		message: typeof raw.message === 'string' ? raw.message : '',
		error: typeof raw.error === 'string' ? raw.error : '',
		bytesDownloaded:
			typeof raw.bytesDownloaded === 'number' && Number.isFinite(raw.bytesDownloaded)
				? raw.bytesDownloaded
				: 0,
		bytesTotal:
			typeof raw.bytesTotal === 'number' && Number.isFinite(raw.bytesTotal) ? raw.bytesTotal : 0,
		progressPercent:
			typeof raw.progressPercent === 'number' && Number.isFinite(raw.progressPercent)
				? raw.progressPercent
				: null,
		logs: Array.isArray(raw.logs) ? raw.logs.filter((line) => typeof line === 'string') : [],
		cliUpgraded: Boolean(raw.cliUpgraded),
		desktopUpdated: Boolean(raw.desktopUpdated),
		pendingVersion: typeof raw.pendingVersion === 'string' ? raw.pendingVersion : ''
	};
}

/** Fetches build metadata and local CLI availability from the desktop shell. */
export async function getDesktopInfo(signal?: AbortSignal): Promise<DesktopInfo> {
	const response = await fetch(DESKTOP_INFO_PATH, {
		cache: 'no-store',
		signal
	});
	if (!response.ok) {
		throw new Error(await readErrorMessage(response, 'Failed to load desktop info'));
	}
	return (await response.json()) as DesktopInfo;
}

/** Checks GitHub releases for Desktop app and local CLI updates. */
export async function checkDesktopUpdate(signal?: AbortSignal): Promise<DesktopUpdateCheck> {
	const response = await fetch(DESKTOP_UPDATE_CHECK_PATH, {
		cache: 'no-store',
		signal
	});
	if (!response.ok) {
		throw new Error(await readErrorMessage(response, 'Failed to check for updates'));
	}
	return (await response.json()) as DesktopUpdateCheck;
}

/**
 * Starts applying selected desktop and/or local CLI updates.
 * If an update is already running (409), returns the active status instead of failing.
 */
export async function applyDesktopUpdate(
	payload: DesktopUpdateApplyRequest,
	signal?: AbortSignal
): Promise<DesktopUpdateStatus> {
	const response = await fetch(DESKTOP_UPDATE_APPLY_PATH, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(payload),
		cache: 'no-store',
		signal
	});

	if (response.status === 409) {
		try {
			const body: unknown = await response.json();
			if (isStatusPayload(body)) {
				return normalizeStatus(body);
			}
		} catch {
			// Fall back to reading the current status endpoint.
		}
		return getDesktopUpdateStatus(signal);
	}

	if (!response.ok) {
		throw new Error(await readErrorMessage(response, 'Failed to start update'));
	}

	const body = (await response.json()) as Partial<DesktopUpdateStatus>;
	return normalizeStatus(body);
}

/**
 * Triggers installation and relaunch for a verified desktop update waiting in
 * the `ready_to_restart` state.
 */
export async function restartDesktopToUpdate(signal?: AbortSignal): Promise<DesktopUpdateStatus> {
	const response = await fetch(DESKTOP_UPDATE_RESTART_PATH, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: '{}',
		cache: 'no-store',
		signal
	});

	if (response.status === 409) {
		try {
			const body: unknown = await response.json();
			if (isStatusPayload(body)) {
				return normalizeStatus(body);
			}
		} catch {
			// Fall back to reading the current status endpoint.
		}
		return getDesktopUpdateStatus(signal);
	}

	if (!response.ok) {
		throw new Error(await readErrorMessage(response, 'Failed to restart and apply update'));
	}

	const body = (await response.json()) as Partial<DesktopUpdateStatus>;
	return normalizeStatus(body);
}

/** Reads the current desktop update status snapshot. */
export async function getDesktopUpdateStatus(signal?: AbortSignal): Promise<DesktopUpdateStatus> {
	const response = await fetch(DESKTOP_UPDATE_STATUS_PATH, {
		cache: 'no-store',
		signal
	});
	if (!response.ok) {
		throw new Error(await readErrorMessage(response, 'Failed to load update status'));
	}
	const body = (await response.json()) as Partial<DesktopUpdateStatus>;
	return normalizeStatus(body);
}

export interface DesktopUpdateSubscriptionOptions {
	onStatus: (status: DesktopUpdateStatus) => void;
	onPollError?: (error: unknown) => void;
	pollIntervalMs?: number;
}

/**
 * Subscribes to live desktop update progress over SSE (`/_desktop/update/events`)
 * and automatically falls back to polling `/_desktop/update/status` if SSE drops
 * or is unavailable. Returns a cleanup function.
 */
export function subscribeDesktopUpdateEvents(
	options: DesktopUpdateSubscriptionOptions
): () => void {
	const { onStatus, onPollError, pollIntervalMs = 1000 } = options;
	let closed = false;
	let pollTimer: number | undefined;
	let eventSource: EventSource | null = null;
	let pollInFlight = false;

	const stopPolling = () => {
		if (pollTimer !== undefined) {
			window.clearInterval(pollTimer);
			pollTimer = undefined;
		}
	};

	const pollOnce = async () => {
		if (closed || pollInFlight) return;
		pollInFlight = true;
		try {
			const status = await getDesktopUpdateStatus();
			if (!closed) {
				onStatus(status);
			}
		} catch (err) {
			if (!closed) {
				onPollError?.(err);
			}
		} finally {
			pollInFlight = false;
		}
	};

	const startPolling = () => {
		if (closed || pollTimer !== undefined) return;
		void pollOnce();
		pollTimer = window.setInterval(() => {
			void pollOnce();
		}, pollIntervalMs);
	};

	const handlePayload = (rawData: string) => {
		if (closed) return;
		try {
			const parsed: unknown = JSON.parse(rawData);
			if (isStatusPayload(parsed)) {
				// SSE is healthy; pause fallback polling.
				stopPolling();
				onStatus(normalizeStatus(parsed));
			}
		} catch {
			// Ignore malformed SSE frames.
		}
	};

	if (typeof EventSource !== 'undefined') {
		try {
			eventSource = new EventSource(DESKTOP_UPDATE_EVENTS_PATH);
			eventSource.addEventListener('status', (event) => {
				if (event instanceof MessageEvent && typeof event.data === 'string') {
					handlePayload(event.data);
				}
			});
			eventSource.onmessage = (event) => {
				if (typeof event.data === 'string') {
					handlePayload(event.data);
				}
			};
			eventSource.onerror = () => {
				if (!closed) {
					startPolling();
				}
			};
		} catch {
			startPolling();
		}
	} else {
		startPolling();
	}

	return () => {
		closed = true;
		stopPolling();
		if (eventSource) {
			eventSource.close();
			eventSource = null;
		}
	};
}

/** Returns true when an update phase is actively in flight. */
export function isUpdateActivePhase(phase: DesktopUpdatePhase): boolean {
	return (
		phase === 'checking' ||
		phase === 'upgrading_cli' ||
		phase === 'downloading' ||
		phase === 'verifying' ||
		phase === 'installing' ||
		phase === 'restarting'
	);
}

interface ParsedVersion {
	core: number[];
	prerelease: string[];
}

function parseVersion(raw: string | null | undefined): ParsedVersion | null {
	if (!raw) return null;
	// Drop trailing commit metadata like "v2026.12.12 (4bccbf06)" and leading "v".
	const token = raw.trim().split(/\s+/)[0]?.replace(/^v/i, '');
	if (!token) return null;

	// Ignore build metadata after "+".
	const withoutBuild = token.split('+')[0] ?? '';
	const dashIdx = withoutBuild.indexOf('-');
	const coreStr = dashIdx === -1 ? withoutBuild : withoutBuild.slice(0, dashIdx);
	const preStr = dashIdx === -1 ? '' : withoutBuild.slice(dashIdx + 1);

	const parts = coreStr.split('.');
	if (parts.length === 0) return null;

	const core: number[] = [];
	for (const part of parts) {
		if (!/^\d+$/.test(part)) return null;
		core.push(Number.parseInt(part, 10));
	}

	const prerelease = preStr ? preStr.split('.').filter((p) => p.length > 0) : [];
	return { core, prerelease };
}

/**
 * Compares two normalized versions (e.g. `v2026.12.12` vs `2026.12.14`).
 * Returns -1 if `a < b`, 0 if equal, 1 if `a > b`, or `null` if either is unparseable.
 */
export function compareVersions(
	a: string | null | undefined,
	b: string | null | undefined
): -1 | 0 | 1 | null {
	const pa = parseVersion(a);
	const pb = parseVersion(b);
	if (!pa || !pb) return null;

	const maxLen = Math.max(pa.core.length, pb.core.length);
	for (let i = 0; i < maxLen; i += 1) {
		const va = pa.core[i] ?? 0;
		const vb = pb.core[i] ?? 0;
		if (va < vb) return -1;
		if (va > vb) return 1;
	}

	if (pa.prerelease.length === 0 && pb.prerelease.length === 0) return 0;
	if (pa.prerelease.length === 0) return 1;
	if (pb.prerelease.length === 0) return -1;

	const preLen = Math.max(pa.prerelease.length, pb.prerelease.length);
	for (let i = 0; i < preLen; i += 1) {
		const ia = pa.prerelease[i];
		const ib = pb.prerelease[i];
		if (ia === undefined) return -1;
		if (ib === undefined) return 1;
		const aNum = /^\d+$/.test(ia);
		const bNum = /^\d+$/.test(ib);
		if (aNum && bNum) {
			const na = Number.parseInt(ia, 10);
			const nb = Number.parseInt(ib, 10);
			if (na < nb) return -1;
			if (na > nb) return 1;
		} else if (ia < ib) {
			return -1;
		} else if (ia > ib) {
			return 1;
		}
	}

	return 0;
}

/** Returns true when both versions parse and `current` is strictly older than `latest`. */
export function isVersionOlder(
	current: string | null | undefined,
	latest: string | null | undefined
): boolean {
	return compareVersions(current, latest) === -1;
}

/** Formats a Desktop version with optional short commit hash (e.g. `v2026.12.12 (4bccbf06)`). */
export function formatDesktopVersion(version: string, commit?: string): string {
	const v = version.trim();
	const c = (commit ?? '').trim();
	if (!v) return '';
	if (!c || c === 'none' || c === 'unknown') return v;
	const shortCommit = c.length > 8 ? c.slice(0, 8) : c;
	return v.includes(shortCommit) ? v : `${v} (${shortCommit})`;
}
