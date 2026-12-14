<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';

	const TRACK_INSET = 4;
	const CORNER_GAP = 10;
	const MIN_THUMB = 32;
	const IDLE_HIDE_MS = 900;
	const CLEANUP_MS = 240;
	const EDGE_REVEAL_PX = 16;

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
	let hoverRaf = 0;
	let pendingHover: { clientX: number; clientY: number; target: Element } | null = null;
	let drag: DragState | null = null;
	let mounted = false;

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
				'[data-desktop-sidebar], [data-mini-rail], [data-no-scrollbar], [data-overlay-scrollbar-layer]'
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

	function getVisibleRect(
		el: Element
	): { top: number; left: number; right: number; bottom: number } | null {
		if (isRootScrollElement(el)) {
			return { top: 0, left: 0, right: window.innerWidth, bottom: window.innerHeight };
		}
		const r = el.getBoundingClientRect();
		if (r.width <= 0 || r.height <= 0) return null;

		const cs = getComputedStyle(el);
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

	function computeAxes(el: Element): { v: AxisMetrics | null; h: AxisMetrics | null } | null {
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

		const rect = getVisibleRect(target);
		if (!rect) return null;

		const scrollTop = root ? window.scrollY : target.scrollTop;
		const scrollLeft = root ? window.scrollX : target.scrollLeft;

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
				const thumbOffset = progress * (trackSize - thumbSize);
				v = {
					trackX: rect.right,
					trackY,
					trackSize,
					thumbOffset,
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
				const thumbOffset = progress * (trackSize - thumbSize);
				h = {
					trackX,
					trackY: rect.bottom,
					trackSize,
					thumbOffset,
					thumbSize,
					maxScroll
				};
			}
		}

		if (!v && !h) return null;
		return { v, h };
	}

	function flushNow() {
		flushRaf = 0;
		const next: RenderedBar[] = [];
		for (const [el, entry] of entries) {
			if (!el.isConnected) {
				clearEntryTimers(entry);
				entries.delete(el);
				continue;
			}
			const axes = computeAxes(el);
			if (!axes) {
				if (entry.draggingAxis) {
					drag = null;
				}
				clearEntryTimers(entry);
				entries.delete(el);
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
		bars = next;
	}

	function scheduleFlush() {
		if (!flushRaf) {
			flushRaf = window.requestAnimationFrame(flushNow);
		}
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
					entries.delete(entry.el);
					scheduleFlush();
				}
			}, CLEANUP_MS);
		}, IDLE_HIDE_MS);
	}

	function revealElement(el: Element) {
		if (isScrollbarHidden(el)) return;
		let entry = entries.get(el);
		if (!entry) {
			const axes = computeAxes(el);
			if (!axes) return;
			entry = {
				id: nextId++,
				el,
				shown: true,
				v: axes.v,
				h: axes.h,
				hoveredAxis: null,
				draggingAxis: null,
				hideTimer: undefined,
				cleanupTimer: undefined
			};
			entries.set(el, entry);
		} else {
			entry.shown = true;
		}
		scheduleHide(entry);
		scheduleFlush();
	}

	function clearAll() {
		for (const entry of entries.values()) {
			clearEntryTimers(entry);
		}
		entries.clear();
		drag = null;
		bars = [];
	}

	function processHoverReveal() {
		hoverRaf = 0;
		const info = pendingHover;
		pendingHover = null;
		if (!info || drag) return;

		const { clientX, clientY } = info;
		let cur: Element | null = info.target;
		const root = document.scrollingElement ?? document.documentElement;

		while (cur) {
			if (!isScrollbarHidden(cur)) {
				const isRoot = isRootScrollElement(cur);
				const hasPotentialOverflow =
					isRoot ||
					cur.scrollHeight - cur.clientHeight > 1 ||
					cur.scrollWidth - cur.clientWidth > 1;
				if (hasPotentialOverflow) {
					const axes = computeAxes(cur);
					if (axes) {
						const nearV =
							axes.v !== null &&
							clientX >= axes.v.trackX - EDGE_REVEAL_PX &&
							clientX <= axes.v.trackX &&
							clientY >= axes.v.trackY - TRACK_INSET &&
							clientY <= axes.v.trackY + axes.v.trackSize + TRACK_INSET;
						const nearH =
							axes.h !== null &&
							clientY >= axes.h.trackY - EDGE_REVEAL_PX &&
							clientY <= axes.h.trackY &&
							clientX >= axes.h.trackX - TRACK_INSET &&
							clientX <= axes.h.trackX + axes.h.trackSize + TRACK_INSET;
						if (nearV || nearH) {
							revealElement(isRoot ? root : cur);
							return;
						}
					}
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

		const root = isRootScrollElement(el);
		const startScroll =
			axis === 'v' ? (root ? window.scrollY : el.scrollTop) : root ? window.scrollX : el.scrollLeft;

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

		if (isRootScrollElement(entry.el)) {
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

		const onScroll = (event: Event) => {
			const el = normalizeScrollElement(event.target);
			if (!el) return;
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
			if (!hoverRaf) {
				hoverRaf = window.requestAnimationFrame(processHoverReveal);
			}
		};

		const onResize = () => {
			if (entries.size > 0) scheduleFlush();
		};

		document.addEventListener('scroll', onScroll, { capture: true, passive: true });
		window.addEventListener('pointermove', onPointerMove, { passive: true });
		window.addEventListener('resize', onResize, { passive: true });

		return () => {
			mounted = false;
			delete document.documentElement.dataset.overlayScrollbar;
			document.removeEventListener('scroll', onScroll, { capture: true });
			window.removeEventListener('pointermove', onPointerMove);
			window.removeEventListener('resize', onResize);
			if (flushRaf) window.cancelAnimationFrame(flushRaf);
			if (hoverRaf) window.cancelAnimationFrame(hoverRaf);
			clearAll();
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
