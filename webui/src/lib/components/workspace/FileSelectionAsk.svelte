<script module lang="ts">
	/** Payload emitted when the user clicks `" Ask` on a file or diff selection. */
	export interface FileAskQuotePayload {
		id: string;
		text: string;
		sourceLabel: string;
		filePath: string;
		startLine?: number;
		endLine?: number;
	}

	let nextFileAskId = 0;
</script>

<script lang="ts">
	import { browser } from '$app/environment';
	import { fade } from 'svelte/transition';
	import { Quote } from 'lucide-svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';

	interface Props {
		/** Container element to monitor for text selections. */
		container: HTMLElement | null;
		/** Default repo-relative (or `/project/...`) file path. Elements may override via `data-file-path`. */
		filePath: string;
		/** Disable selection tracking (e.g. while loading or in edit mode). */
		disabled?: boolean;
		/** Emitted when the user clicks the floating `" Ask` pill. */
		onAsk?: (payload: FileAskQuotePayload) => void;
	}

	let { container, filePath, disabled = false, onAsk }: Props = $props();

	const { t } = useTranslation();

	interface AnchorState {
		text: string;
		filePath: string;
		startLine?: number;
		endLine?: number;
		sourceLabel: string;
		top: number;
		left: number;
	}

	let anchor = $state<AnchorState | null>(null);

	function normalizeRelativePath(raw: string): string {
		return raw.replace(/^\/project\/?/, '').replace(/^\/+/, '');
	}

	function parsePositiveInt(value: string | undefined): number | undefined {
		if (!value) return undefined;
		const parsed = Number.parseInt(value, 10);
		return Number.isFinite(parsed) && parsed > 0 ? parsed : undefined;
	}

	function isIgnoredNode(node: Node | null): boolean {
		const el = node instanceof Element ? node : node?.parentElement;
		if (!el) return false;
		return Boolean(el.closest('input, textarea, [contenteditable="true"], [data-find-bar]'));
	}

	function resolveBoundaryElement(
		node: Node | null,
		offset: number,
		isEnd: boolean
	): Element | null {
		if (!node) return null;
		let target: Node = node;
		if (node.nodeType === Node.ELEMENT_NODE && node.childNodes.length > 0) {
			const idx = isEnd ? Math.max(0, offset - 1) : Math.min(offset, node.childNodes.length - 1);
			const child = node.childNodes[idx];
			if (child) target = child;
		}
		return target instanceof Element ? target : target.parentElement;
	}

	function findLineElement(
		node: Node | null,
		offset: number,
		isEnd: boolean,
		root: HTMLElement
	): HTMLElement | null {
		const el = resolveBoundaryElement(node, offset, isEnd);
		const found = el?.closest<HTMLElement>('[data-file-line]') ?? null;
		return found && root.contains(found) ? found : null;
	}

	function hasNonEmptyIntersection(range: Range, el: HTMLElement): boolean {
		try {
			const elRange = document.createRange();
			elRange.selectNodeContents(el);
			if (range.compareBoundaryPoints(Range.END_TO_START, elRange) >= 0) return false;
			if (range.compareBoundaryPoints(Range.START_TO_END, elRange) <= 0) return false;
			const clipped = document.createRange();
			const startAfter = range.compareBoundaryPoints(Range.START_TO_START, elRange) > 0;
			const endBefore = range.compareBoundaryPoints(Range.END_TO_END, elRange) < 0;
			clipped.setStart(
				startAfter ? range.startContainer : elRange.startContainer,
				startAfter ? range.startOffset : elRange.startOffset
			);
			clipped.setEnd(
				endBefore ? range.endContainer : elRange.endContainer,
				endBefore ? range.endOffset : elRange.endOffset
			);
			return clipped.toString().length > 0;
		} catch {
			return false;
		}
	}

	function resolveLineRange(
		range: Range,
		root: HTMLElement
	): { startLine?: number; endLine?: number; filePathOverride?: string } | null {
		const startEl = findLineElement(range.startContainer, range.startOffset, false, root);
		const endEl = findLineElement(range.endContainer, range.endOffset, true, root);

		const startPathHost =
			resolveBoundaryElement(range.startContainer, range.startOffset, false)?.closest<HTMLElement>(
				'[data-file-path]'
			) ?? null;
		const endPathHost =
			resolveBoundaryElement(range.endContainer, range.endOffset, true)?.closest<HTMLElement>(
				'[data-file-path]'
			) ?? null;
		if (
			startPathHost &&
			endPathHost &&
			root.contains(startPathHost) &&
			root.contains(endPathHost) &&
			startPathHost !== endPathHost
		) {
			return null;
		}
		const filePathOverride =
			startPathHost && root.contains(startPathHost) ? startPathHost.dataset.filePath : undefined;

		if (startEl && endEl) {
			if (startEl === endEl) {
				const line = parsePositiveInt(startEl.dataset.fileLine);
				return { startLine: line, endLine: line, filePathOverride };
			}
			if (hasNonEmptyIntersection(range, startEl) && hasNonEmptyIntersection(range, endEl)) {
				const a = parsePositiveInt(startEl.dataset.fileLine);
				const b = parsePositiveInt(endEl.dataset.fileLine);
				if (a != null && b != null) {
					return {
						startLine: Math.min(a, b),
						endLine: Math.max(a, b),
						filePathOverride
					};
				}
			}
		}

		// Fallback for triple-click boundary at offset 0 of next line or selections starting/ending
		// on a container / diff hunk header: inspect intersecting line elements directly.
		const scopeNode = range.commonAncestorContainer;
		const scopeEl = scopeNode instanceof HTMLElement && root.contains(scopeNode) ? scopeNode : root;
		const lineEls = scopeEl.querySelectorAll<HTMLElement>('[data-file-line]');
		let minLine: number | undefined;
		let maxLine: number | undefined;
		for (const el of lineEls) {
			if (!range.intersectsNode(el)) continue;
			if (!hasNonEmptyIntersection(range, el)) continue;
			const num = parsePositiveInt(el.dataset.fileLine);
			if (num == null) continue;
			if (minLine == null || num < minLine) minLine = num;
			if (maxLine == null || num > maxLine) maxLine = num;
		}
		return { startLine: minLine, endLine: maxLine, filePathOverride };
	}

	function pickAnchorRect(range: Range): DOMRect | null {
		const rects = Array.from(range.getClientRects());
		for (let i = rects.length - 1; i >= 0; i -= 1) {
			const r = rects[i];
			if (r.width > 0 || r.height > 0) return r;
		}
		const fallback = range.getBoundingClientRect();
		if (fallback.width === 0 && fallback.height === 0) return null;
		return fallback;
	}

	function updateAnchor() {
		if (!browser || disabled || !onAsk || !container || container.offsetParent === null) {
			anchor = null;
			return;
		}
		const selection = window.getSelection();
		if (!selection || selection.isCollapsed || selection.rangeCount === 0) {
			anchor = null;
			return;
		}
		const text = selection.toString().trim();
		if (!text) {
			anchor = null;
			return;
		}
		const range = selection.getRangeAt(0);
		if (
			!container.contains(range.startContainer) ||
			!container.contains(range.endContainer) ||
			isIgnoredNode(range.startContainer) ||
			isIgnoredNode(range.endContainer)
		) {
			anchor = null;
			return;
		}

		const rect = pickAnchorRect(range);
		if (!rect || rect.bottom < 0 || rect.top > window.innerHeight) {
			anchor = null;
			return;
		}

		const resolved = resolveLineRange(range, container);
		if (!resolved) {
			anchor = null;
			return;
		}
		const { startLine, endLine, filePathOverride } = resolved;
		const normalizedPath = normalizeRelativePath(filePathOverride || filePath);
		const sourceLabel =
			startLine != null
				? endLine != null && endLine !== startLine
					? `${normalizedPath}:${startLine}-${endLine}`
					: `${normalizedPath}:${startLine}`
				: normalizedPath;

		const width = 104;
		const height = 34;
		const margin = 8;
		let top = rect.top - height - 6;
		if (top < 64) top = rect.bottom + 6;
		let left = rect.right - width;
		left = Math.min(Math.max(margin, left), window.innerWidth - width - margin);
		top = Math.min(Math.max(margin, top), window.innerHeight - height - margin);

		anchor = {
			text,
			filePath: normalizedPath,
			startLine,
			endLine,
			sourceLabel,
			top,
			left
		};
	}

	function handleAsk() {
		const current = anchor;
		if (!current || !onAsk) return;
		anchor = null;
		window.getSelection()?.removeAllRanges();
		nextFileAskId += 1;
		onAsk({
			id: `file-ask-${Date.now().toString(36)}-${nextFileAskId}`,
			text: current.text,
			sourceLabel: current.sourceLabel,
			filePath: current.filePath,
			startLine: current.startLine,
			endLine: current.endLine
		});
	}

	$effect(() => {
		if (!browser || disabled || !onAsk || !container) {
			anchor = null;
			return;
		}
		let frame = 0;
		const schedule = () => {
			cancelAnimationFrame(frame);
			frame = requestAnimationFrame(updateAnchor);
		};
		const onPointerDown = (event: PointerEvent) => {
			const target = event.target as HTMLElement | null;
			if (!target?.closest('[data-ask-anchor]')) anchor = null;
		};
		const onScroll = () => {
			if (anchor) anchor = null;
		};
		const onKeydown = (event: KeyboardEvent) => {
			if (event.key === 'Escape' && anchor) {
				anchor = null;
			}
		};

		document.addEventListener('selectionchange', schedule);
		document.addEventListener('mouseup', schedule);
		document.addEventListener('touchend', schedule);
		document.addEventListener('keyup', schedule);
		document.addEventListener('pointerdown', onPointerDown, true);
		window.addEventListener('scroll', onScroll, { capture: true, passive: true });
		window.addEventListener('keydown', onKeydown);

		return () => {
			cancelAnimationFrame(frame);
			document.removeEventListener('selectionchange', schedule);
			document.removeEventListener('mouseup', schedule);
			document.removeEventListener('touchend', schedule);
			document.removeEventListener('keyup', schedule);
			document.removeEventListener('pointerdown', onPointerDown, true);
			window.removeEventListener('scroll', onScroll, { capture: true });
			window.removeEventListener('keydown', onKeydown);
		};
	});
</script>

{#if anchor}
	<button
		type="button"
		data-ask-anchor
		data-file-ask-anchor
		class="fixed z-50 inline-flex items-center gap-1.5 rounded-full border bg-popover px-3 py-1.5 text-xs font-medium text-popover-foreground shadow-md transition-colors hover:bg-muted"
		style:top={`${anchor.top}px`}
		style:left={`${anchor.left}px`}
		title={t('myaaw.chat.ask_hint')}
		aria-label={t('myaaw.chat.ask_hint')}
		onmousedown={(event) => event.preventDefault()}
		onclick={handleAsk}
		in:fade={{ duration: 90 }}
	>
		<Quote class="h-3.5 w-3.5" />
		{t('myaaw.chat.ask')}
	</button>
{/if}
