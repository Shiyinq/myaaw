import { browser } from '$app/environment';
import { t } from '$lib/i18n';
import {
	desktopStore,
	isUpdateActivePhase,
	type DesktopUpdateApplyRequest,
	type DesktopUpdateCheck,
	type DesktopUpdatePhase,
	type DesktopUpdateStatus
} from '$lib/stores/desktop.svelte';
import { toastStore } from '$lib/stores/toast.svelte';

let status = $state<DesktopUpdateStatus | null>(null);
let checkResult = $state<DesktopUpdateCheck | null>(null);
let startingApply = $state(false);
let restarting = $state(false);
let dismissedTerminal = $state(false);
let cliUpgradeRevision = $state(0);

let stopEvents: (() => void) | null = null;
let prevPhase: DesktopUpdatePhase | null = null;
let hydrated = false;

function detachEvents() {
	stopEvents?.();
	stopEvents = null;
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
	if (!hydrated) {
		hydrated = true;
		void syncStatus();
	}
	return () => {
		detachEvents();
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
	if (!status) return;
	if (status.phase === 'done' || status.phase === 'error') {
		dismissedTerminal = true;
	}
}

function setCheckResult(result: DesktopUpdateCheck | null) {
	checkResult = result;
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
		if (!status) return false;
		if ((status.phase === 'done' || status.phase === 'error') && !dismissedTerminal) {
			return true;
		}
		return false;
	},
	init,
	syncStatus,
	setCheckResult,
	startApply,
	restartToUpdate,
	clearTerminalStatus,
	dismiss,
	openAbout
};
