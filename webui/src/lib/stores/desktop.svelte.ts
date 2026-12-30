import {
	applyDesktopUpdate,
	checkDesktopUpdate,
	compareVersions,
	formatDesktopVersion,
	getDesktopInfo,
	getDesktopUpdateStatus,
	isUpdateActivePhase,
	isVersionOlder,
	restartDesktopToUpdate,
	subscribeDesktopUpdateEvents,
	type DesktopInfo,
	type DesktopLocalCliStatus,
	type DesktopUpdateApplyRequest,
	type DesktopUpdateCheck,
	type DesktopUpdatePhase,
	type DesktopUpdateStatus,
	type DesktopUpdateSubscriptionOptions
} from '$lib/apis/desktop';

export type {
	DesktopInfo,
	DesktopLocalCliStatus,
	DesktopUpdateApplyRequest,
	DesktopUpdateCheck,
	DesktopUpdatePhase,
	DesktopUpdateStatus,
	DesktopUpdateSubscriptionOptions
};

export { compareVersions, formatDesktopVersion, isUpdateActivePhase, isVersionOlder };

/**
 * Store facade over the same-origin desktop shell HTTP endpoints (`/_desktop/*`).
 * Keeps components decoupled from `$lib/apis/*` per the dashboard lint rules.
 */
export const desktopStore = {
	getInfo: (signal?: AbortSignal) => getDesktopInfo(signal),
	checkUpdate: (signal?: AbortSignal) => checkDesktopUpdate(signal),
	applyUpdate: (payload: DesktopUpdateApplyRequest, signal?: AbortSignal) =>
		applyDesktopUpdate(payload, signal),
	restartToUpdate: (signal?: AbortSignal) => restartDesktopToUpdate(signal),
	getStatus: (signal?: AbortSignal) => getDesktopUpdateStatus(signal),
	subscribeEvents: (options: DesktopUpdateSubscriptionOptions) =>
		subscribeDesktopUpdateEvents(options)
};
