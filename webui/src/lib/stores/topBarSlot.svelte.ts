import type { Snippet } from 'svelte';

/**
 * One page can own the right side of the top bar. The slot receives a snippet,
 * so a page can render any control there (a button, a search box, or a group)
 * while keeping its own state and handlers.
 */
export interface TopBarSlot {
	id: string;
	content: Snippet;
}

let slot = $state<TopBarSlot | null>(null);

export const topBarSlot = {
	get current() {
		return slot;
	},
	set(next: TopBarSlot) {
		slot = next;
	},
	clear(id?: string) {
		if (!id || slot?.id === id) {
			slot = null;
		}
	}
};

let leadSlot = $state<TopBarSlot | null>(null);

/**
 * Optional leading widget in the top bar (e.g. the Telegram-style floating room
 * pill in DM and Group chats). Replaces the plain `<h1>` while mounted.
 */
export const topBarLeadSlot = {
	get current() {
		return leadSlot;
	},
	set(next: TopBarSlot) {
		leadSlot = next;
	},
	clear(id?: string) {
		if (!id || leadSlot?.id === id) {
			leadSlot = null;
		}
	}
};

let titlebarSlotState = $state<TopBarSlot | null>(null);

/**
 * Optional workspace tab bar mounted into the macOS desktop Titlebar strip
 * when the `titlebar` window controls style is active (DM & Group chats).
 */
export const titlebarSlot = {
	get current() {
		return titlebarSlotState;
	},
	set(next: TopBarSlot) {
		titlebarSlotState = next;
	},
	clear(id?: string) {
		if (!id || titlebarSlotState?.id === id) {
			titlebarSlotState = null;
		}
	}
};

let rightRailSlotState = $state<TopBarSlot | null>(null);

/**
 * Optional right activity bar mounted directly beside `[data-desktop-main]`
 * when macOS desktop `Titlebar` mode is active so it blends seamlessly with
 * the titlebar just like the left MiniRail (DM & Group chats).
 */
export const rightRailSlot = {
	get current() {
		return rightRailSlotState;
	},
	set(next: TopBarSlot) {
		rightRailSlotState = next;
	},
	clear(id?: string) {
		if (!id || rightRailSlotState?.id === id) {
			rightRailSlotState = null;
		}
	}
};
