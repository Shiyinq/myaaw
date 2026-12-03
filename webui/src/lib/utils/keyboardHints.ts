const controls = [
	'a[href]',
	'button',
	'input:not([type="hidden"])',
	'textarea',
	'select',
	'summary',
	'[contenteditable]:not([contenteditable="false"])',
	'[role="button"]',
	'[role="link"]',
	'[role="tab"]',
	'[role="option"]',
	'[role^="menuitem"]',
	'[role="switch"]',
	'[role="radio"]',
	'[role="checkbox"]',
	'[role="treeitem"]'
].join(',');

const overlays = [
	'dialog[open]',
	'[aria-modal="true"]',
	'[data-slot="dialog-content"][data-state="open"]',
	'[role="menu"][data-state="open"]',
	'[data-slot="popover-content"][data-state="open"]'
].join(',');

const unavailable = '[inert], [hidden], [aria-hidden="true"], [aria-disabled="true"], :disabled';
const scrollContainers =
	'[class*="overflow-y-auto"], [class*="overflow-auto"], [class*="overflow-y-scroll"], [class*="overflow-scroll"]';

export interface KeyboardHint {
	target: HTMLElement;
	anchor: HTMLElement;
	x: number;
	y: number;
	code: string;
	scroll: boolean;
}

function hintScope() {
	// Nested menus and dialogs are portalled after the surface that opened them.
	return (
		Array.from(document.querySelectorAll<HTMLElement>(overlays))
			.reverse()
			.find((el) => !el.closest('[inert], [aria-hidden="true"]') && el.getClientRects().length) ??
		document
	);
}

function hitsTarget(anchor: HTMLElement, x: number, y: number, scroll: boolean) {
	const hit = document.elementFromPoint(x, y);
	if (scroll || anchor instanceof HTMLLabelElement) return anchor.contains(hit);
	return hit?.closest(controls) === anchor;
}

function visiblePoint(anchor: HTMLElement, scroll = false) {
	for (const rect of anchor.getClientRects()) {
		const left = Math.max(0, rect.left);
		const top = Math.max(0, rect.top);
		const right = Math.min(document.documentElement.clientWidth, rect.right);
		const bottom = Math.min(document.documentElement.clientHeight, rect.bottom);
		if (right - left < 2 || bottom - top < 2) continue;
		const midX = (left + right) / 2;
		const midY = (top + bottom) / 2;
		const insetX = Math.min(7, midX - left);
		const insetY = Math.min(7, midY - top);
		const points = scroll
			? [
					[right - Math.min(32, midX - left), midY],
					[midX, midY],
					[midX, top + insetY]
				]
			: [
					[left + insetX, top + insetY],
					[midX, midY],
					[right - insetX, bottom - insetY]
				];
		for (const [x, y] of points) {
			if (hitsTarget(anchor, x, y, scroll)) return { x, y };
		}
	}
}

// Expand the shortest codes first. No complete code is a prefix of another,
// so a selection never needs Enter or a timeout.
function hintCodes(count: number) {
	const alphabet = 'asdfjklghweruiop';
	const codes = [...alphabet];
	let first = 0;
	while (codes.length - first < count) {
		const prefix = codes[first++];
		for (const letter of alphabet) codes.push(prefix + letter);
	}
	return codes.slice(first, first + count);
}

export function collectHints(): KeyboardHint[] {
	const scope = hintScope();
	const targets = scope.querySelectorAll<HTMLElement>(controls);
	const hints: KeyboardHint[] = [];
	for (const target of targets) {
		if (target.closest(unavailable)) continue;
		let anchor: HTMLElement = target;
		let point = visiblePoint(anchor);
		// Custom radio swatches and file inputs can have a visible label around a hidden input.
		if (!point && target instanceof HTMLInputElement && target.labels) {
			for (const label of target.labels) {
				point = visiblePoint(label);
				if (point) {
					anchor = label;
					break;
				}
			}
		}
		if (point && anchor.checkVisibility({ opacityProperty: true, visibilityProperty: true })) {
			hints.push({ target, anchor, ...point, code: '', scroll: false });
		}
	}
	for (const target of scope.querySelectorAll<HTMLElement>(scrollContainers)) {
		if (
			target.closest(unavailable) ||
			target.matches(controls) ||
			target.scrollHeight <= target.clientHeight + 1 ||
			!['auto', 'scroll'].includes(getComputedStyle(target).overflowY) ||
			!target.checkVisibility({ opacityProperty: true, visibilityProperty: true })
		)
			continue;
		const point = visiblePoint(target, true);
		if (point) hints.push({ target, anchor: target, ...point, code: '', scroll: true });
	}
	const codes = hintCodes(hints.length);
	hints.forEach((hint, index) => (hint.code = codes[index]));
	return hints;
}

export function canActivateHint({ target, anchor, x, y, scroll }: KeyboardHint) {
	return (
		hintScope().contains(target) &&
		!target.closest(unavailable) &&
		anchor.checkVisibility({ opacityProperty: true, visibilityProperty: true }) &&
		hitsTarget(anchor, x, y, scroll)
	);
}

export function focusScrollRegion(region: HTMLElement) {
	if (region.hasAttribute('data-keyboard-scroll-focus')) return;
	const addedTabIndex = !region.hasAttribute('tabindex');
	if (addedTabIndex) region.tabIndex = -1;
	region.dataset.keyboardScrollFocus = '';
	region.focus({ preventScroll: true });

	function onKey(event: KeyboardEvent) {
		if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || event.isComposing)
			return;
		const distance: Record<string, number> = {
			ArrowDown: 40,
			ArrowUp: -40,
			PageDown: region.clientHeight * 0.9,
			PageUp: -region.clientHeight * 0.9,
			Home: -region.scrollHeight,
			End: region.scrollHeight
		};
		if (event.key === 'Escape') region.blur();
		else if (Object.hasOwn(distance, event.key))
			region.scrollBy({ top: distance[event.key], behavior: 'instant' });
		else return;
		event.preventDefault();
		event.stopPropagation();
	}

	region.addEventListener('keydown', onKey);
	region.addEventListener(
		'blur',
		() => {
			region.removeEventListener('keydown', onKey);
			delete region.dataset.keyboardScrollFocus;
			if (addedTabIndex) region.removeAttribute('tabindex');
		},
		{ once: true }
	);
}
