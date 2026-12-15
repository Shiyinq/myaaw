import type { ProjectWorkspaceTab } from '$lib/types';

export const MAX_CLOSED_TABS = 20;

/**
 * Pushes a single closed file/diff tab snapshot onto the top of the closed-tabs
 * stack (deduplicated by `id`, most recent first, capped at `MAX_CLOSED_TABS`).
 */
export function pushClosedTab(
	stack: ProjectWorkspaceTab[],
	tab: ProjectWorkspaceTab
): ProjectWorkspaceTab[] {
	const snapshot: ProjectWorkspaceTab = { ...tab };
	return [snapshot, ...stack.filter((item) => item.id !== tab.id)].slice(0, MAX_CLOSED_TABS);
}

/**
 * Pushes multiple closed tabs onto the stack (e.g. Close all / Close others).
 * Pass tabs in oldest-to-newest close order; the last entry ends up on top so
 * `reopenClosedTab` restores it first.
 */
export function pushClosedTabs(
	stack: ProjectWorkspaceTab[],
	closed: ProjectWorkspaceTab[]
): ProjectWorkspaceTab[] {
	let next = stack;
	for (const tab of closed) {
		next = pushClosedTab(next, tab);
	}
	return next;
}

/**
 * Pops the most recently closed tab that is not already open in `openTabs`.
 */
export function popNextReopenableTab(
	stack: ProjectWorkspaceTab[],
	openTabs: ProjectWorkspaceTab[]
): { tab: ProjectWorkspaceTab | null; rest: ProjectWorkspaceTab[] } {
	const openIds = new Set(openTabs.map((tab) => tab.id));
	let idx = 0;
	while (idx < stack.length) {
		const candidate = stack[idx];
		idx += 1;
		if (!openIds.has(candidate.id)) {
			return { tab: candidate, rest: stack.slice(idx) };
		}
	}
	return { tab: null, rest: [] };
}

/**
 * Removes closed-tab entries targeting a deleted file or folder so reopening
 * never resurrects deleted paths.
 */
export function pruneDeletedClosedTabs(
	stack: ProjectWorkspaceTab[],
	deletedPath: string
): ProjectWorkspaceTab[] {
	if (!deletedPath || stack.length === 0) return stack;
	const prefix = `${deletedPath}/`;
	return stack.filter((tab) => {
		if (tab.kind !== 'file') return true;
		return tab.path !== deletedPath && !tab.path.startsWith(prefix);
	});
}
