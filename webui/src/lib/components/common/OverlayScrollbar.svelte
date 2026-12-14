<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';

	const TRACK_INSET = 4;
	const CORNER_GAP = 10;
	const MIN_THUMB = 32;
	const IDLE_HIDE_MS = 900;
	const CLEANUP_MS = 220;
	const EDGE_REVEAL_PX = 16;
	const HOVER_THROTTLE_MS = 100;

	const LAYOUT_TRANSITION_PROPS = new Set([
		'width',
		'max-width',
		'min-width',
		'height',
		'max-height',
		'transform',
		'translate',
		'left',
		'right',
		'flex-basis',
		'margin-left',
		'margin-right',
		'padding-left',
		'padding-right'
	]);

	interface VisibleRect {
		top: number;
		left: number;
		right: number;
		bottom: number;
	}

	interface AxisMetrics {
		trackX: number;
		trackY: number;
		trackSize: number;
		thumbOffset: number;
		thumbSize: number;
		maxScroll: number;
	}

	interface ScrollbarEntry {
		id: number;
		el: Element;
		root: boolean;
		canY: boolean;
		canX: boolean;
		rect: VisibleRect;
		observedW: number;
		observedH: number;
		shown: boolean;
		v: AxisMetrics | null;
		h: AxisMetrics | null;
		hoveredAxis: 'v' | 'h' | null;
		draggingAxis: 'v' | 'h' | null;
		hideTimer: number | undefined;
		cleanupTimer: number | undefined;
	}

	interface RenderedBar {
		id: number;
		el: Element;
		shown: boolean;
		v: AxisMetrics | null;
		h: AxisMetrics | null;
		hoveredAxis: 'v' | 'h' | null;
		draggingAxis: 'v' | 'h' | null;
	}

	interface DragState {
		entry: ScrollbarEntry;
		axis: 'v' | 'h';
		pointerId: number;
		startClient: number;
		startScroll: number;
		trackTravel: number;
		maxScroll: number;
	}

	let bars = $state<RenderedBar[]>([]);

	const entries = new Map<Element, ScrollbarEntry>();
	let nextId = 1;
	let flushRaf = 0;
	let hoverTimer: number | undefined;
	let lastHoverCheckAt = 0;
	let pendingHover: { clientX: number; clientY: number; target: Element } | null = null;
	let drag: DragState | null = null;
	let mounted = false;
	let resizeObserver: ResizeObserver | null = null;
	let observedElements = new Set<Element>();

	function isRootScrollElement(el: Element): boolean {
		return (
			el === document.scrollingElement || el === document.documentElement || el === document.body
		);
	}

	function normalizeScrollElement(raw: EventTarget | null): Element | null {
		if (!raw) return null;
		if (
			raw === window ||
			raw === document ||
			raw === document.documentElement ||
			raw === document.body
		) {
			return document.scrollingElement ?? document.documentElement;
		}
		return raw instanceof Element ? raw : null;
	}

	function isScrollbarHidden(el: Element): boolean {
		if (isRootScrollElement(el)) {
			return document.documentElement.dataset.landing === 'true';
		}
		if (
			el.closest(
				'[data-desktop-sidebar], [data-mini-rail], [data-no-scrollbar], [data-overlay-scrollbar-layer], [inert]'
			)
		) {
			return true;
		}
		const cls = typeof el.className === 'string' ? el.className : '';
		if (
			cls.includes('[scrollbar-width:none]') ||
			cls.includes('[&::-webkit-scrollbar]:hidden') ||
			cls.includes('no-scrollbar')
		) {
			return true;
		}
		return false;
	}

	function measureVisibleRect(
		el: Element,
		root: boolean,
		cs: CSSStyleDeclaration
	): VisibleRect | null {
		if (root) {
			return { top: 0, left: 0, right: window.innerWidth, bottom: window.innerHeight };
		}
		const r = el.getBoundingClientRect();
		if (r.width <= 0 || r.height <= 0) return null;

		let top = r.top + (parseFloat(cs.borderTopWidth) || 0);
		let left = r.left + (parseFloat(cs.borderLeftWidth) || 0);
		let right = r.right - (parseFloat(cs.borderRightWidth) || 0);
		let bottom = r.bottom - (parseFloat(cs.borderBottomWidth) || 0);

		top = Math.max(top, 0);
		left = Math.max(left, 0);
		right = Math.min(right, window.innerWidth);
		bottom = Math.min(bottom, window.innerHeight);

		if (cs.position !== 'fixed') {
			let parent = el.parentElement;
			while (parent && parent !== document.body && parent !== document.documentElement) {
				const pcs = getComputedStyle(parent);
				const ox = pcs.overflowX;
				const oy = pcs.overflowY;
				if (ox !== 'visible' || oy !== 'visible') {
					const pr = parent.getBoundingClientRect();
					if (ox !== 'visible') {
						left = Math.max(left, pr.left);
						right = Math.min(right, pr.right);
					}
					if (oy !== 'visible') {
						top = Math.max(top, pr.top);
						bottom = Math.min(bottom, pr.bottom);
					}
				}
				if (pcs.position === 'fixed') break;
				parent = parent.parentElement;
			}
		}

		if (right - left < 24 || bottom - top < 24) return null;
		return { top, left, right, bottom };
	}

	/**
	 * Measure style + clipped rect ONCE when an entry is created (or on window resize).
	 * Subsequent scroll frames read only scrollTop/scrollHeight/clientHeight with zero
	 * getComputedStyle or ancestor walks.
	 */
	function measureEntryLayout(
		el: Element
	): { root: boolean; canY: boolean; canX: boolean; rect: VisibleRect } | null {
		if (!el.isConnected || isScrollbarHidden(el)) return null;

		const root = isRootScrollElement(el);
		const target = root ? (document.scrollingElement ?? document.documentElement) : el;
		const scrollHeight = target.scrollHeight;
		const scrollWidth = target.scrollWidth;
		const clientHeight = root ? window.innerHeight : target.clientHeight;
		const clientWidth = root ? window.innerWidth : target.clientWidth;

		const hasOverflowY = scrollHeight - clientHeight > 1;
		const hasOverflowX = scrollWidth - clientWidth > 1;
		if (!hasOverflowY && !hasOverflowX) return null;

		const cs = getComputedStyle(target);
		if (cs.visibility === 'hidden' || cs.visibility === 'collapse') return null;

		const bodyCs = root && document.body ? getComputedStyle(document.body) : null;
		const canY =
			hasOverflowY &&
			(root
				? cs.overflowY !== 'hidden' &&
					cs.overflowY !== 'clip' &&
					bodyCs?.overflowY !== 'hidden' &&
					bodyCs?.overflowY !== 'clip'
				: cs.overflowY === 'auto' || cs.overflowY === 'scroll' || cs.overflowY === 'overlay');
		const canX =
			hasOverflowX &&
			(root
				? cs.overflowX !== 'hidden' &&
					cs.overflowX !== 'clip' &&
					bodyCs?.overflowX !== 'hidden' &&
					bodyCs?.overflowX !== 'clip'
				: cs.overflowX === 'auto' || cs.overflowX === 'scroll' || cs.overflowX === 'overlay');

		if (!canY && !canX) return null;

		const rect = measureVisibleRect(target, root, cs);
		if (!rect) return null;

		return { root, canY, canX, rect };
	}

	/**
	 * Fast-path thumb update during active scrolling: zero getComputedStyle, zero
	 * ancestor traversal, zero getBoundingClientRect.
	 */
	function computeAxesFast(
		entry: ScrollbarEntry
	): { v: AxisMetrics | null; h: AxisMetrics | null } | null {
		const target = entry.root ? (document.scrollingElement ?? document.documentElement) : entry.el;
		const scrollHeight = target.scrollHeight;
		const scrollWidth = target.scrollWidth;
		const clientHeight = entry.root ? window.innerHeight : target.clientHeight;
		const clientWidth = entry.root ? window.innerWidth : target.clientWidth;

		const canY = entry.canY && scrollHeight - clientHeight > 1;
		const canX = entry.canX && scrollWidth - clientWidth > 1;
		if (!canY && !canX) return null;

		const { rect } = entry;
		const scrollTop = entry.root ? window.scrollY : target.scrollTop;
		const scrollLeft = entry.root ? window.scrollX : target.scrollLeft;

		let v: AxisMetrics | null = null;
		if (canY) {
			const trackY = rect.top + TRACK_INSET;
			const trackSize = rect.bottom - rect.top - TRACK_INSET * 2 - (canX ? CORNER_GAP : 0);
			if (trackSize >= MIN_THUMB) {
				const maxScroll = Math.max(1, scrollHeight - clientHeight);
				const thumbSize = Math.max(
					MIN_THUMB,
					Math.min(trackSize, (clientHeight / scrollHeight) * trackSize)
				);
				const progress = Math.max(0, Math.min(1, scrollTop / maxScroll));
				v = {
					trackX: rect.right,
					trackY,
					trackSize,
					thumbOffset: progress * (trackSize - thumbSize),
					thumbSize,
					maxScroll
				};
			}
		}

		let h: AxisMetrics | null = null;
		if (canX) {
			const trackX = rect.left + TRACK_INSET;
			const trackSize = rect.right - rect.left - TRACK_INSET * 2 - (v ? CORNER_GAP : 0);
			if (trackSize >= MIN_THUMB) {
				const maxScroll = Math.max(1, scrollWidth - clientWidth);
				const thumbSize = Math.max(
					MIN_THUMB,
					Math.min(trackSize, (clientWidth / scrollWidth) * trackSize)
				);
				const progress = Math.max(0, Math.min(1, scrollLeft / maxScroll));
				h = {
					trackX,
					trackY: rect.bottom,
					trackSize,
					thumbOffset: progress * (trackSize - thumbSize),
					thumbSize,
					maxScroll
				};
			}
		}

		if (!v && !h) return null;
		return { v, h };
	}

	function axisEqual(a: AxisMetrics | null, b: AxisMetrics | null): boolean {
		if (a === b) return true;
		if (!a || !b) return false;
		return (
			Math.abs(a.trackX - b.trackX) < 0.25 &&
			Math.abs(a.trackY - b.trackY) < 0.25 &&
			Math.abs(a.trackSize - b.trackSize) < 0.25 &&
			Math.abs(a.thumbOffset - b.thumbOffset) < 0.25 &&
			Math.abs(a.thumbSize - b.thumbSize) < 0.25 &&
			a.maxScroll === b.maxScroll
		);
	}

	function barsEqual(prev: RenderedBar[], next: RenderedBar[]): boolean {
		if (prev.length !== next.length) return false;
		for (let i = 0; i < prev.length; i++) {
			const a = prev[i];
			const b = next[i];
			if (
				a.id !== b.id ||
				a.shown !== b.shown ||
				a.hoveredAxis !== b.hoveredAxis ||
				a.draggingAxis !== b.draggingAxis ||
				!axisEqual(a.v, b.v) ||
				!axisEqual(a.h, b.h)
			) {
				return false;
			}
		}
		return true;
	}

	function observeElement(el: Element) {
		if (!resizeObserver || observedElements.has(el) || isRootScrollElement(el)) return;
		observedElements.add(el);
		resizeObserver.observe(el);
	}

	function unobserveElement(el: Element) {
		if (!resizeObserver || !observedElements.has(el)) return;
		observedElements.delete(el);
		resizeObserver.unobserve(el);
	}

	function clearEntryTimers(entry: ScrollbarEntry) {
		if (entry.hideTimer !== undefined) {
			window.clearTimeout(entry.hideTimer);
			entry.hideTimer = undefined;
		}
		if (entry.cleanupTimer !== undefined) {
			window.clearTimeout(entry.cleanupTimer);
			entry.cleanupTimer = undefined;
		}
	}

	function removeEntry(el: Element) {
		const entry = entries.get(el);
		if (!entry) return;
		if (entry.draggingAxis) {
			drag = null;
		}
		clearEntryTimers(entry);
		unobserveElement(el);
		entries.delete(el);
	}

	function dismissMatchingEntries(predicate: (el: Element) => boolean) {
		if (entries.size === 0) return;
		let removed = false;
		for (const [el, entry] of entries) {
			if (!entry.draggingAxis && predicate(el)) {
				removeEntry(el);
				removed = true;
			}
		}
		if (removed) {
			flushNow();
		}
	}

	function flushNow(remeasureAll = false) {
		if (flushRaf) {
			window.cancelAnimationFrame(flushRaf);
			flushRaf = 0;
		}
		const next: RenderedBar[] = [];
		for (const [el, entry] of entries) {
			if (!el.isConnected) {
				removeEntry(el);
				continue;
			}
			if (remeasureAll) {
				const layout = measureEntryLayout(el);
				if (!layout) {
					removeEntry(el);
					continue;
				}
				entry.root = layout.root;
				entry.canY = layout.canY;
				entry.canX = layout.canX;
				entry.rect = layout.rect;
				entry.observedW = el.clientWidth;
				entry.observedH = el.clientHeight;
			}
			const axes = computeAxesFast(entry);
			if (!axes) {
				removeEntry(el);
				continue;
			}
			entry.v = axes.v;
			entry.h = axes.h;
			next.push({
				id: entry.id,
				el: entry.el,
				shown: entry.shown,
				v: entry.v,
				h: entry.h,
				hoveredAxis: entry.hoveredAxis,
				draggingAxis: entry.draggingAxis
			});
		}
		if (!barsEqual(bars, next)) {
			bars = next;
		}
	}

	function scheduleFlush() {
		if (!flushRaf) {
			flushRaf = window.requestAnimationFrame(() => flushNow(false));
		}
	}

	function scheduleHide(entry: ScrollbarEntry) {
		clearEntryTimers(entry);
		if (entry.hoveredAxis || entry.draggingAxis) return;
		entry.hideTimer = window.setTimeout(() => {
			entry.hideTimer = undefined;
			if (entry.hoveredAxis || entry.draggingAxis) return;
			entry.shown = false;
			scheduleFlush();
			entry.cleanupTimer = window.setTimeout(() => {
				entry.cleanupTimer = undefined;
				if (!entry.shown && !entry.hoveredAxis && !entry.draggingAxis) {
					removeEntry(entry.el);
					scheduleFlush();
				}
			}, CLEANUP_MS);
		}, IDLE_HIDE_MS);
	}

	function revealElement(el: Element) {
		let entry = entries.get(el);
		if (!entry) {
			const layout = measureEntryLayout(el);
			if (!layout) return;
			entry = {
				id: nextId++,
				el,
				root: layout.root,
				canY: layout.canY,
				canX: layout.canX,
				rect: layout.rect,
				observedW: el.clientWidth,
				observedH: el.clientHeight,
				shown: true,
				v: null,
				h: null,
				hoveredAxis: null,
				draggingAxis: null,
				hideTimer: undefined,
				cleanupTimer: undefined
			};
			const axes = computeAxesFast(entry);
			if (!axes) return;
			entry.v = axes.v;
			entry.h = axes.h;
			entries.set(el, entry);
			observeElement(el);
		} else {
			entry.shown = true;
		}
		scheduleHide(entry);
		scheduleFlush();
	}

	function clearAll() {
		for (const el of Array.from(entries.keys())) {
			removeEntry(el);
		}
		drag = null;
		bars = [];
	}

	/**
	 * Cheap edge-reveal check: bails out immediately via simple rect proximity before
	 * touching getComputedStyle, and runs throttled to at most once per 100ms.
	 */
	function processHoverReveal() {
		hoverTimer = undefined;
		lastHoverCheckAt = performance.now();
		const info = pendingHover;
		pendingHover = null;
		if (!info || drag) return;

		const { clientX, clientY } = info;
		let cur: Element | null = info.target;
		const root = document.scrollingElement ?? document.documentElement;

		while (cur) {
			const isRoot = isRootScrollElement(cur);
			const target = isRoot ? root : cur;
			const overflowY =
				target.scrollHeight - (isRoot ? window.innerHeight : target.clientHeight) > 1;
			const overflowX = target.scrollWidth - (isRoot ? window.innerWidth : target.clientWidth) > 1;

			if (overflowY || overflowX) {
				const r = isRoot
					? { top: 0, left: 0, right: window.innerWidth, bottom: window.innerHeight }
					: target.getBoundingClientRect();
				const nearV =
					overflowY &&
					clientX >= r.right - EDGE_REVEAL_PX &&
					clientX <= r.right &&
					clientY >= r.top &&
					clientY <= r.bottom;
				const nearH =
					overflowX &&
					clientY >= r.bottom - EDGE_REVEAL_PX &&
					clientY <= r.bottom &&
					clientX >= r.left &&
					clientX <= r.right;

				if ((nearV || nearH) && !isScrollbarHidden(target)) {
					revealElement(target);
					return;
				}
			}

			if (cur === root) break;
			cur = cur.parentElement ?? (cur !== root ? root : null);
		}
	}

	function handleThumbPointerEnter(el: Element, axis: 'v' | 'h') {
		const entry = entries.get(el);
		if (!entry) return;
		entry.hoveredAxis = axis;
		entry.shown = true;
		clearEntryTimers(entry);
		scheduleFlush();
	}

	function handleThumbPointerLeave(el: Element, axis: 'v' | 'h') {
		const entry = entries.get(el);
		if (!entry) return;
		if (entry.hoveredAxis === axis) {
			entry.hoveredAxis = null;
		}
		if (!entry.draggingAxis) {
			scheduleHide(entry);
		}
		scheduleFlush();
	}

	function handleThumbPointerDown(event: PointerEvent, el: Element, axis: 'v' | 'h') {
		if (event.button !== 0 || event.pointerType === 'touch') return;
		const entry = entries.get(el);
		if (!entry) return;
		const metrics = axis === 'v' ? entry.v : entry.h;
		if (!metrics) return;

		event.preventDefault();
		event.stopPropagation();

		const startScroll =
			axis === 'v'
				? entry.root
					? window.scrollY
					: el.scrollTop
				: entry.root
					? window.scrollX
					: el.scrollLeft;

		entry.draggingAxis = axis;
		entry.shown = true;
		clearEntryTimers(entry);

		drag = {
			entry,
			axis,
			pointerId: event.pointerId,
			startClient: axis === 'v' ? event.clientY : event.clientX,
			startScroll,
			trackTravel: Math.max(1, metrics.trackSize - metrics.thumbSize),
			maxScroll: metrics.maxScroll
		};

		try {
			(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
		} catch {
			// Ignore if pointer capture is unsupported.
		}
		scheduleFlush();
	}

	function handleThumbPointerMove(event: PointerEvent) {
		if (!drag || event.pointerId !== drag.pointerId) return;
		const { entry, axis, startClient, startScroll, trackTravel, maxScroll } = drag;
		const delta = (axis === 'v' ? event.clientY : event.clientX) - startClient;
		const targetScroll = Math.max(
			0,
			Math.min(maxScroll, startScroll + (delta / trackTravel) * maxScroll)
		);

		if (entry.root) {
			if (axis === 'v') {
				window.scrollTo({ top: targetScroll, behavior: 'instant' });
			} else {
				window.scrollTo({ left: targetScroll, behavior: 'instant' });
			}
		} else if (axis === 'v') {
			entry.el.scrollTop = targetScroll;
		} else {
			entry.el.scrollLeft = targetScroll;
		}
		scheduleFlush();
	}

	function handleThumbPointerUp(event: PointerEvent) {
		if (!drag || event.pointerId !== drag.pointerId) return;
		const { entry } = drag;
		drag = null;
		entry.draggingAxis = null;
		const thumbEl = event.currentTarget as HTMLElement | null;
		if (thumbEl) {
			const r = thumbEl.getBoundingClientRect();
			const inside =
				event.clientX >= r.left &&
				event.clientX <= r.right &&
				event.clientY >= r.top &&
				event.clientY <= r.bottom;
			if (!inside) {
				entry.hoveredAxis = null;
			}
		}
		scheduleHide(entry);
		scheduleFlush();
	}

	$effect(() => {
		// Clear stale bars whenever the route changes.
		void page.url.pathname;
		if (mounted) clearAll();
	});

	onMount(() => {
		mounted = true;
		document.documentElement.dataset.overlayScrollbar = '1';

		if (typeof ResizeObserver !== 'undefined') {
			resizeObserver = new ResizeObserver((roEntries) => {
				let changed = false;
				for (const item of roEntries) {
					const entry = entries.get(item.target);
					if (!entry) continue;
					const newW = item.target.clientWidth;
					const newH = item.target.clientHeight;
					// Ignore ResizeObserver's mandatory initial fire on observe() when
					// the element's dimensions have not actually changed.
					if (Math.abs(newW - entry.observedW) <= 1 && Math.abs(newH - entry.observedH) <= 1) {
						continue;
					}
					entry.observedW = newW;
					entry.observedH = newH;
					if (entry.draggingAxis) {
						// Active drag: remeasure in place.
						const layout = measureEntryLayout(item.target);
						if (layout) {
							entry.rect = layout.rect;
							entry.canY = layout.canY;
							entry.canX = layout.canX;
							changed = true;
						}
					} else {
						// Container actually resized (e.g. sidebar/drawer toggled): dismiss
						// fading thumb immediately so it never floats at the stale edge.
						removeEntry(item.target);
						changed = true;
					}
				}
				if (changed) flushNow(false);
			});
		}

		const onScroll = (event: Event) => {
			const el = normalizeScrollElement(event.target);
			if (!el) return;
			// If an outer container scrolls while a child container had a fading bar,
			// dismiss non-dragging other bars so none float at stale coordinates.
			if (entries.size > 1 || (entries.size === 1 && !entries.has(el))) {
				for (const [otherEl, otherEntry] of entries) {
					if (otherEl !== el && !otherEntry.draggingAxis) {
						removeEntry(otherEl);
					}
				}
			}
			revealElement(el);
		};

		const onPointerMove = (event: PointerEvent) => {
			if (event.pointerType !== 'mouse' || drag) return;
			if (!(event.target instanceof Element)) return;
			pendingHover = {
				clientX: event.clientX,
				clientY: event.clientY,
				target: event.target
			};
			if (hoverTimer !== undefined) return;
			const elapsed = performance.now() - lastHoverCheckAt;
			const delay = Math.max(0, HOVER_THROTTLE_MS - elapsed);
			hoverTimer = window.setTimeout(processHoverReveal, delay);
		};

		const onResize = () => {
			if (entries.size > 0) flushNow(true);
		};

		// When an ancestor drawer/sidebar starts sliding or resizing via CSS
		// transition, dismiss only bars inside that transitioning container so
		// hovering child cards never dismisses a scrollbar while scrolling.
		const onTransitionStart = (event: TransitionEvent) => {
			if (entries.size === 0 || drag) return;
			if (!LAYOUT_TRANSITION_PROPS.has(event.propertyName)) return;
			const target = event.target;
			if (!(target instanceof Element)) return;
			dismissMatchingEntries((el) => target === el || target.contains(el));
		};

		document.addEventListener('scroll', onScroll, { capture: true, passive: true });
		document.addEventListener('transitionstart', onTransitionStart, {
			capture: true,
			passive: true
		});
		window.addEventListener('pointermove', onPointerMove, { passive: true });
		window.addEventListener('resize', onResize, { passive: true });

		return () => {
			mounted = false;
			delete document.documentElement.dataset.overlayScrollbar;
			document.removeEventListener('scroll', onScroll, { capture: true });
			document.removeEventListener('transitionstart', onTransitionStart, { capture: true });
			window.removeEventListener('pointermove', onPointerMove);
			window.removeEventListener('resize', onResize);
			if (flushRaf) window.cancelAnimationFrame(flushRaf);
			if (hoverTimer !== undefined) window.clearTimeout(hoverTimer);
			clearAll();
			resizeObserver?.disconnect();
			resizeObserver = null;
			observedElements.clear();
		};
	});
</script>

{#if bars.length > 0}
	<div class="overlay-scrollbar-layer" data-overlay-scrollbar-layer="1" aria-hidden="true">
		{#each bars as bar (bar.id)}
			{#if bar.v}
				<div
					role="presentation"
					class="overlay-scrollbar-thumb overlay-scrollbar-thumb-v"
					class:is-visible={bar.shown}
					class:is-hover={bar.hoveredAxis === 'v'}
					class:is-active={bar.draggingAxis === 'v'}
					style="transform: translate3d({bar.v.trackX - 12}px, {bar.v.trackY +
						bar.v.thumbOffset}px, 0); height: {bar.v.thumbSize}px;"
					onpointerenter={() => handleThumbPointerEnter(bar.el, 'v')}
					onpointerleave={() => handleThumbPointerLeave(bar.el, 'v')}
					onpointerdown={(e) => handleThumbPointerDown(e, bar.el, 'v')}
					onpointermove={handleThumbPointerMove}
					onpointerup={handleThumbPointerUp}
					onpointercancel={handleThumbPointerUp}
				>
					<span class="overlay-scrollbar-pill overlay-scrollbar-pill-v"></span>
				</div>
			{/if}
			{#if bar.h}
				<div
					role="presentation"
					class="overlay-scrollbar-thumb overlay-scrollbar-thumb-h"
					class:is-visible={bar.shown}
					class:is-hover={bar.hoveredAxis === 'h'}
					class:is-active={bar.draggingAxis === 'h'}
					style="transform: translate3d({bar.h.trackX + bar.h.thumbOffset}px, {bar.h.trackY -
						12}px, 0); width: {bar.h.thumbSize}px;"
					onpointerenter={() => handleThumbPointerEnter(bar.el, 'h')}
					onpointerleave={() => handleThumbPointerLeave(bar.el, 'h')}
					onpointerdown={(e) => handleThumbPointerDown(e, bar.el, 'h')}
					onpointermove={handleThumbPointerMove}
					onpointerup={handleThumbPointerUp}
					onpointercancel={handleThumbPointerUp}
				>
					<span class="overlay-scrollbar-pill overlay-scrollbar-pill-h"></span>
				</div>
			{/if}
		{/each}
	</div>
{/if}

<style>
	.overlay-scrollbar-layer {
		position: fixed;
		inset: 0;
		z-index: 80;
		pointer-events: none;
		overflow: hidden;
	}

	.overlay-scrollbar-thumb {
		position: fixed;
		top: 0;
		left: 0;
		opacity: 0;
		pointer-events: none;
		will-change: transform, opacity;
		transition: opacity 200ms ease;
		display: flex;
	}

	.overlay-scrollbar-thumb-v {
		width: 12px;
		justify-content: flex-end;
		padding-right: 3px;
	}

	.overlay-scrollbar-thumb-h {
		height: 12px;
		align-items: flex-end;
		padding-bottom: 3px;
	}

	.overlay-scrollbar-thumb.is-visible {
		opacity: 1;
	}

	@media (hover: hover) and (pointer: fine) {
		.overlay-scrollbar-thumb.is-visible {
			pointer-events: auto;
			cursor: default;
		}
	}

	.overlay-scrollbar-pill {
		display: block;
		border-radius: 9999px;
		background-color: color-mix(in oklch, var(--foreground) 28%, transparent);
		box-shadow: 0 0 0 1px color-mix(in oklch, var(--background) 32%, transparent);
		transition:
			width 120ms ease,
			height 120ms ease,
			background-color 120ms ease;
	}

	.overlay-scrollbar-pill-v {
		width: 6px;
		height: 100%;
	}

	.overlay-scrollbar-pill-h {
		height: 6px;
		width: 100%;
	}

	.overlay-scrollbar-thumb.is-hover .overlay-scrollbar-pill {
		background-color: color-mix(in oklch, var(--foreground) 46%, transparent);
	}

	.overlay-scrollbar-thumb.is-hover .overlay-scrollbar-pill-v,
	.overlay-scrollbar-thumb.is-active .overlay-scrollbar-pill-v {
		width: 8px;
	}

	.overlay-scrollbar-thumb.is-hover .overlay-scrollbar-pill-h,
	.overlay-scrollbar-thumb.is-active .overlay-scrollbar-pill-h {
		height: 8px;
	}

	.overlay-scrollbar-thumb.is-active .overlay-scrollbar-pill {
		background-color: color-mix(in oklch, var(--foreground) 62%, transparent);
	}

	@media print {
		.overlay-scrollbar-layer {
			display: none;
		}
	}
</style>
