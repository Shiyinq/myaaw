import { browser } from '$app/environment';

const STORAGE_KEY = 'myaaw_sidebar_collapsed';
const AUTO_COLLAPSE_QUERY = '(max-width: 959px)';

let userCollapsed = $state(browser ? localStorage.getItem(STORAGE_KEY) === 'true' : false);
let autoCompact = $state(
	browser && typeof window.matchMedia === 'function'
		? window.matchMedia(AUTO_COLLAPSE_QUERY).matches
		: false
);
// Temporary override while the window is below 960px so the user can still
// manually expand/collapse without clobbering their wide-desktop preference.
let narrowOverride = $state<boolean | null>(null);

if (browser && typeof window.matchMedia === 'function') {
	const query = window.matchMedia(AUTO_COLLAPSE_QUERY);
	const sync = () => {
		const next = query.matches;
		if (next !== autoCompact) {
			autoCompact = next;
			narrowOverride = null;
		}
	};
	query.addEventListener('change', sync);
}

export const sidebar = {
	get collapsed() {
		if (autoCompact) return narrowOverride ?? true;
		return userCollapsed;
	},
	set(value: boolean) {
		if (autoCompact) {
			narrowOverride = value;
			return;
		}
		userCollapsed = value;
		if (browser) localStorage.setItem(STORAGE_KEY, String(value));
	},
	toggle() {
		sidebar.set(!sidebar.collapsed);
	}
};
