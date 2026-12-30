import { untrack } from 'svelte';
import { browser } from '$app/environment';
import { isLoopbackApiBase } from '$lib/constants/api';
import { t } from '$lib/i18n';
import { apiBase } from '$lib/stores/apiBase.svelte';
import {
	desktopStore,
	isUpdateActivePhase,
	type DesktopUpdateApplyRequest,
	type DesktopUpdateCheck,
	type DesktopUpdatePhase,
	type DesktopUpdateStatus
} from '$lib/stores/desktop.svelte';
import { toastStore } from '$lib/stores/toast.svelte';

const AUTO_CHECK_STORAGE_KEY = 'myaaw_desktop_auto_check_updates';
const NOTIFIED_VERSION_STORAGE_KEY = 'myaaw_desktop_notified_update_version';
const AUTO_CHECK_INTERVAL_MS = 6 * 60 * 60 * 1000;
const STARTUP_CHECK_DELAY_MS = 4000;

function loadAutoCheckEnabled(): boolean {
	if (!browser) return false;
	try {
		return localStorage.getItem(AUTO_CHECK_STORAGE_KEY) === 'true';
	} catch {
		return false;
	}
}

function readNotifiedVersion(): string {
	if (!browser) return '';
	try {
		return localStorage.getItem(NOTIFIED_VERSION_STORAGE_KEY) ?? '';
	} catch {
		return '';
	}
}

function writeNotifiedVersion(version: string) {
	if (!browser || !version) return;
	try {
		localStorage.setItem(NOTIFIED_VERSION_STORAGE_KEY, version);
	} catch {
		// Ignore storage quota errors.
	}
}

function checkHasAnyUpdate(result: DesktopUpdateCheck | null): boolean {
	if (!result) return false;
	const cliNeeds =
		result.localCli.installed &&
		(result.localCli.updateAvailable || result.localCli.webuiUpdateAvailable);
	return Boolean(result.desktopUpdateAvailable || cliNeeds);
}

let status = $state<DesktopUpdateStatus | null>(null);
let checkResult = $state<DesktopUpdateCheck | null>(null);
let startingApply = $state(false);
let restarting = $state(false);
let autoChecking = $state(false);
let autoCheckEnabled = $state<boolean>(loadAutoCheckEnabled());
let dismissedTerminal = $state(false);
let dismissedAvailableKey = $state('');
let cliUpgradeRevision = $state(0);

let stopEvents: (() => void) | null = null;
let prevPhase: DesktopUpdatePhase | null = null;
let hydrated = false;
let startupTimer: number | undefined;
let intervalTimer: number | undefined;
let autoCheckAbort: AbortController | null = null;

function detachEvents() {
	stopEvents?.();
	stopEvents = null;
}

function stopAutoCheckTimers() {
	if (startupTimer !== undefined) {
		window.clearTimeout(startupTimer);
		startupTimer = undefined;
	}
	if (intervalTimer !== undefined) {
		window.clearInterval(intervalTimer);
		intervalTimer = undefined;
	}
	autoCheckAbort?.abort();
	autoCheckAbort = null;
}

function startAutoCheckTimers(runStartupCheck: boolean) {
	if (!browser || !hydrated || !autoCheckEnabled) return;
	stopAutoCheckTimers();
	if (runStartupCheck) {
		startupTimer = window.setTimeout(() => {
			startupTimer = undefined;
			void runAutoCheck();
		}, STARTUP_CHECK_DELAY_MS);
	}
	intervalTimer = window.setInterval(() => {
		void runAutoCheck();
	}, AUTO_CHECK_INTERVAL_MS);
}

async function runAutoCheck(): Promise<void> {
	if (!browser || !autoCheckEnabled || autoChecking) return;
	if (typeof navigator !== 'undefined' && !navigator.onLine) return;
	if (startingApply || restarting) return;
	if (
		status &&
		(status.running || isUpdateActivePhase(status.phase) || status.phase === 'ready_to_restart')
	) {
		return;
	}

	autoCheckAbort?.abort();
	const controller = new AbortController();
	autoCheckAbort = controller;
	autoChecking = true;

	try {
		const result = await desktopStore.checkUpdate(controller.signal);
		if (autoCheckAbort !== controller || controller.signal.aborted) return;
		checkResult = result;

		if (checkHasAnyUpdate(result)) {
			const versionKey = result.latestVersion?.trim() || result.checkedAt;
			if (versionKey && readNotifiedVersion() !== versionKey) {
				writeNotifiedVersion(versionKey);
				toastStore.info(
					result.latestVersion
						? t('myaaw.about.auto_check_toast', { version: result.latestVersion })
						: t('myaaw.about.auto_check_toast_generic')
				);
			}
		}
	} catch {
		// Background auto-checks fail silently (offline, rate-limited, etc.).
	} finally {
		if (autoCheckAbort === controller) {
			autoCheckAbort = null;
			autoChecking = false;
		}
	}
}

function setAutoCheckEnabled(enabled: boolean) {
	const next = Boolean(enabled);
	autoCheckEnabled = next;
	if (browser) {
		try {
			localStorage.setItem(AUTO_CHECK_STORAGE_KEY, String(next));
		} catch {
			// Ignore storage quota errors.
		}
	}
	if (next) {
		if (hydrated) {
			startAutoCheckTimers(false);
			void runAutoCheck();
		}
	} else {
		stopAutoCheckTimers();
	}
}

function applyIncomingStatus(next: DesktopUpdateStatus, fromSync = false) {
	const previous = prevPhase;
	const wasActive = previous !== null && isUpdateActivePhase(previous);
	prevPhase = next.phase;

	if (next.phase === 'idle' && !next.running) {
		if (!startingApply && !restarting) {
			status = null;
			prevPhase = null;
		}
		detachEvents();
		return;
	}

	status = next;

	const active = next.running || isUpdateActivePhase(next.phase);
	if (active || next.phase === 'ready_to_restart') {
		dismissedTerminal = false;
	}
	if (!active) {
		detachEvents();
	}

	if (!fromSync && wasActive) {
		if (next.phase === 'ready_to_restart') {
			const version = next.pendingVersion?.trim() || checkResult?.latestVersion?.trim() || '';
			toastStore.success(
				version
					? t('myaaw.about.bg_ready_toast', { version })
					: t('myaaw.about.bg_ready_toast_generic')
			);
		} else if (next.phase === 'done' && !next.desktopUpdated) {
			cliUpgradeRevision += 1;
			toastStore.success(t('myaaw.about.bg_done_toast'));
		} else if (next.phase === 'error') {
			toastStore.error(next.error || t('myaaw.about.bg_error_toast'));
		}
	} else if (next.phase === 'done' && previous !== 'done' && !next.desktopUpdated) {
		cliUpgradeRevision += 1;
	}
}

function attachEvents() {
	if (stopEvents || !browser) return;
	stopEvents = desktopStore.subscribeEvents({
		onStatus: (next) => {
			applyIncomingStatus(next, false);
		}
	});
}

async function syncStatus(signal?: AbortSignal): Promise<void> {
	if (!browser) return;
	try {
		const snap = await desktopStore.getStatus(signal);
		if (signal?.aborted) return;
		if (snap.phase !== 'idle' || snap.running) {
			applyIncomingStatus(snap, true);
			if (snap.running || isUpdateActivePhase(snap.phase)) {
				attachEvents();
			}
		} else if (!startingApply && !restarting) {
			status = null;
			prevPhase = null;
		}
	} catch {
		// Ignore status probe errors when updater endpoint is unavailable.
	}
}

function init(): () => void {
	if (!browser) return () => {};
	untrack(() => {
		if (!hydrated) {
			hydrated = true;
			autoCheckEnabled = loadAutoCheckEnabled();
			void syncStatus();
			if (autoCheckEnabled) {
				startAutoCheckTimers(true);
			}
		}
	});
	return () => {
		detachEvents();
		stopAutoCheckTimers();
		hydrated = false;
	};
}

async function startApply(payload: DesktopUpdateApplyRequest): Promise<void> {
	if (startingApply || restarting) return;
	if (status && (status.running || isUpdateActivePhase(status.phase))) return;

	startingApply = true;
	dismissedTerminal = false;

	try {
		const next = await desktopStore.applyUpdate(payload);
		applyIncomingStatus(next, false);
		if (next.running || isUpdateActivePhase(next.phase)) {
			attachEvents();
		}
	} catch (err) {
		const message =
			err instanceof Error && err.message ? err.message : t('myaaw.about.update_error_title');
		status = {
			running: false,
			phase: 'error',
			message: '',
			error: message,
			bytesDownloaded: 0,
			bytesTotal: 0,
			logs: [],
			cliUpgraded: false,
			desktopUpdated: false,
			pendingVersion: ''
		};
		prevPhase = 'error';
		toastStore.error(message);
	} finally {
		startingApply = false;
	}
}

async function startAvailableUpdate(): Promise<void> {
	if (!checkResult) {
		openAbout(true);
		return;
	}
	const updateDesktop = Boolean(checkResult.desktopUpdateAvailable && checkResult.canSelfUpdate);
	const cliNeeds = Boolean(
		checkResult.localCli.installed &&
		(checkResult.localCli.updateAvailable || checkResult.localCli.webuiUpdateAvailable)
	);
	const isRemote = !isLoopbackApiBase(apiBase.value);
	const upgradeLocalCli = cliNeeds && (!isRemote || !updateDesktop);

	if (!updateDesktop && !upgradeLocalCli) {
		// Installation cannot self-update (e.g. read-only DMG or missing pkexec):
		// open About Myaaw so the user sees the reason and GitHub release link.
		openAbout(false);
		return;
	}

	await startApply({ updateDesktop, upgradeLocalCli });
}

async function restartToUpdate(): Promise<void> {
	if (restarting || startingApply) return;
	if (status && (status.running || isUpdateActivePhase(status.phase))) return;

	restarting = true;
	dismissedTerminal = false;

	try {
		const next = await desktopStore.restartToUpdate();
		applyIncomingStatus(next, false);
		if (next.running || isUpdateActivePhase(next.phase)) {
			attachEvents();
		}
	} catch (err) {
		const message =
			err instanceof Error && err.message ? err.message : t('myaaw.about.update_error_title');
		status = {
			running: false,
			phase: 'error',
			message: '',
			error: message,
			bytesDownloaded: 0,
			bytesTotal: 0,
			logs: status?.logs ?? [],
			cliUpgraded: status?.cliUpgraded ?? false,
			desktopUpdated: false,
			pendingVersion: status?.pendingVersion ?? ''
		};
		prevPhase = 'error';
		toastStore.error(message);
	} finally {
		restarting = false;
	}
}

function clearTerminalStatus() {
	if (!status) return;
	if (status.running || isUpdateActivePhase(status.phase) || status.phase === 'ready_to_restart') {
		return;
	}
	status = null;
	prevPhase = null;
	dismissedTerminal = false;
}

function dismiss() {
	if (status && (status.phase === 'done' || status.phase === 'error')) {
		dismissedTerminal = true;
		return;
	}
	if (checkHasAnyUpdate(checkResult)) {
		dismissedAvailableKey = checkResult?.latestVersion?.trim() || checkResult?.checkedAt || 'avail';
	}
}

function setCheckResult(result: DesktopUpdateCheck | null) {
	checkResult = result;
	if (result && checkHasAnyUpdate(result)) {
		dismissedAvailableKey = '';
	}
}

function openAbout(autoCheck = false) {
	if (!browser) return;
	window.dispatchEvent(new CustomEvent(autoCheck ? 'myaaw:open-updates' : 'myaaw:open-about'));
}

export function desktopUpdatePhaseLabel(phase: DesktopUpdatePhase): string {
	switch (phase) {
		case 'checking':
			return t('myaaw.about.phase_checking');
		case 'upgrading_cli':
			return t('myaaw.about.phase_upgrading_cli');
		case 'downloading':
			return t('myaaw.about.phase_downloading');
		case 'verifying':
			return t('myaaw.about.phase_verifying');
		case 'ready_to_restart':
			return t('myaaw.about.phase_ready_to_restart');
		case 'installing':
			return t('myaaw.about.phase_installing');
		case 'restarting':
			return t('myaaw.about.phase_restarting');
		case 'done':
			return t('myaaw.about.phase_done');
		case 'error':
			return t('myaaw.about.phase_error');
		default:
			return '';
	}
}

export const desktopUpdateStore = {
	get status() {
		return status;
	},
	get checkResult() {
		return checkResult;
	},
	get startingApply() {
		return startingApply;
	},
	get restarting() {
		return restarting;
	},
	get autoChecking() {
		return autoChecking;
	},
	get autoCheckEnabled() {
		return autoCheckEnabled;
	},
	get cliUpgradeRevision() {
		return cliUpgradeRevision;
	},
	get isApplying() {
		return (
			startingApply ||
			restarting ||
			Boolean(status && (status.running || isUpdateActivePhase(status.phase)))
		);
	},
	get isReadyToRestart() {
		return (
			!startingApply &&
			!restarting &&
			Boolean(status && !status.running && status.phase === 'ready_to_restart')
		);
	},
	get hasAvailableUpdate() {
		return !this.isApplying && !this.isReadyToRestart && checkHasAnyUpdate(checkResult);
	},
	get isAvailableUpdateVisible() {
		if (!this.hasAvailableUpdate) return false;
		if (status && (status.phase === 'done' || status.phase === 'error') && !dismissedTerminal) {
			return false;
		}
		const key = checkResult?.latestVersion?.trim() || checkResult?.checkedAt || 'avail';
		return dismissedAvailableKey !== key;
	},
	get downloadPercent(): number | null {
		if (!status) return null;
		if (status.bytesTotal > 0) {
			const pct = Math.round((status.bytesDownloaded / status.bytesTotal) * 100);
			return Math.max(0, Math.min(100, pct));
		}
		if (typeof status.progressPercent === 'number') {
			return Math.max(0, Math.min(100, Math.round(status.progressPercent)));
		}
		return null;
	},
	get targetVersion(): string {
		return status?.pendingVersion?.trim() || checkResult?.latestVersion?.trim() || '';
	},
	get isVisibleInShell(): boolean {
		if (this.isApplying || this.isReadyToRestart) return true;
		if (status && (status.phase === 'done' || status.phase === 'error') && !dismissedTerminal) {
			return true;
		}
		return this.isAvailableUpdateVisible;
	},
	init,
	syncStatus,
	setCheckResult,
	setAutoCheckEnabled,
	runAutoCheck,
	startApply,
	startAvailableUpdate,
	restartToUpdate,
	clearTerminalStatus,
	dismiss,
	openAbout
};
