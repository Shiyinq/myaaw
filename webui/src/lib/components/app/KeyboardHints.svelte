<script lang="ts">
	import { onMount } from 'svelte';
	import { afterNavigate } from '$app/navigation';
	import { portal } from '$lib/actions/portal';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { isOverlayOpen, isTypingTarget, matchesShortcut } from '$lib/utils/keys';
	import {
		canActivateHint,
		collectHints,
		focusScrollRegion,
		type KeyboardHint
	} from '$lib/utils/keyboardHints';

	const { t } = useTranslation();
	let hints = $state.raw<KeyboardHint[]>([]);
	let prefix = $state('');
	const matches = $derived(hints.filter((hint) => hint.code.startsWith(prefix)));

	function close() {
		if (!hints.length) return;
		hints = [];
		prefix = '';
		delete document.documentElement.dataset.keyboardHints;
	}

	function open() {
		// Reveal actions normally shown on hover before measuring their positions.
		document.documentElement.dataset.keyboardHints = '';
		hints = collectHints();
		if (!hints.length) delete document.documentElement.dataset.keyboardHints;
	}

	function select(hint: KeyboardHint) {
		const available = canActivateHint(hint);
		close();
		if (!available) return;
		const { target } = hint;
		if (hint.scroll) {
			focusScrollRegion(target);
			return;
		}
		target.focus({ preventScroll: true });
		if (
			target instanceof HTMLSelectElement &&
			target.showPicker &&
			!target.multiple &&
			target.size <= 1
		) {
			try {
				target.showPicker();
				return;
			} catch {
				// Embedded dashboards may only be allowed to focus the native select.
			}
		}
		target.click();
	}

	afterNavigate(close);

	onMount(() => {
		const controller = new AbortController();
		const capture = { capture: true, signal: controller.signal };
		const heldKeys = new Set<string>();
		let fieldEscape: KeyboardEvent | null = null;
		let scrollFrame = 0;

		function refreshAfterScroll() {
			if (!hints.length || scrollFrame) return;
			scrollFrame = requestAnimationFrame(() => {
				scrollFrame = 0;
				if (!hints.length) return;
				const next = collectHints();
				// Scroll events can arrive after F. Keep a partial label only if it
				// still points to the same set of controls.
				if (
					!next.length ||
					(prefix &&
						(next.length !== hints.length ||
							next.some((hint, i) => hint.target !== hints[i].target)))
				) {
					close();
				} else {
					hints = next;
				}
			});
		}

		function consume(event: KeyboardEvent) {
			event.preventDefault();
			event.stopImmediatePropagation();
			heldKeys.add(event.code);
		}

		function keydown(event: KeyboardEvent) {
			if (event.repeat && heldKeys.has(event.code)) {
				consume(event);
				return;
			}
			if (event.defaultPrevented || event.isComposing) return;
			if (!hints.length) {
				const target = event.target;
				if (
					matchesShortcut(event, 'escape') &&
					target instanceof HTMLElement &&
					isTypingTarget(target) &&
					!target.closest('.xterm, dialog[open], [aria-modal="true"]') &&
					!isOverlayOpen()
				) {
					// A field or suggestion menu may still consume keydown as it bubbles.
					fieldEscape = event;
					return;
				}
				if (
					matchesShortcut(event, 'f2') ||
					(event.key.toLowerCase() === 'f' &&
						matchesShortcut(event, 'f') &&
						!isTypingTarget(event.target))
				) {
					consume(event);
					open();
				}
				return;
			}
			if (event.ctrlKey || event.metaKey || event.altKey) {
				close();
				return;
			}
			if (event.key === 'Escape' || event.key === 'F2') {
				consume(event);
				close();
			} else if (event.key === 'Backspace') {
				consume(event);
				prefix = prefix.slice(0, -1);
			} else if (event.key.length === 1) {
				consume(event);
				const next = prefix + event.key.toLowerCase();
				const exact = matches.find((hint) => hint.code === next);
				if (exact) select(exact);
				else prefix = matches.some((hint) => hint.code.startsWith(next)) ? next : '';
			} else if (event.key === 'Enter' || event.key === 'Delete') {
				// Keep a focused form or chat composer from acting on an unfinished label.
				consume(event);
			} else if (event.key !== 'Shift') {
				close();
			}
		}

		window.addEventListener('keydown', keydown, capture);
		window.addEventListener(
			'keyup',
			(event) => {
				if (event.key === 'Escape' && fieldEscape) {
					const target = fieldEscape.target;
					if (
						!fieldEscape.defaultPrevented &&
						target instanceof HTMLElement &&
						document.activeElement === target
					) {
						target.blur();
					}
					fieldEscape = null;
				}
				if (heldKeys.delete(event.code)) {
					event.preventDefault();
					event.stopImmediatePropagation();
				}
			},
			capture
		);
		window.addEventListener(
			'blur',
			() => {
				heldKeys.clear();
				fieldEscape = null;
				close();
			},
			{ signal: controller.signal }
		);
		window.addEventListener('pointerdown', close, capture);
		window.addEventListener('resize', close, { signal: controller.signal });
		window.addEventListener('scroll', refreshAfterScroll, capture);
		return () => {
			controller.abort();
			cancelAnimationFrame(scrollFrame);
			close();
		};
	});
</script>

{#if hints.length}
	<div use:portal class="pointer-events-none fixed inset-0 z-[9999] overflow-hidden">
		<div
			role="status"
			class="absolute bottom-3 left-1/2 w-max max-w-full -translate-x-1/2 rounded-md border bg-popover px-2.5 py-1 text-xs text-popover-foreground shadow max-sm:sr-only"
		>
			{t(
				hints.some((hint) => hint.scroll)
					? 'myaaw.shortcuts.hints_scroll_prompt'
					: 'myaaw.shortcuts.hints_prompt'
			)}
		</div>
		{#each matches as hint (hint.code)}
			<kbd
				aria-hidden="true"
				data-keyboard-hint={hint.code}
				data-scroll-hint={hint.scroll || undefined}
				class="absolute rounded-[3px] border border-amber-950 bg-amber-200 px-[3px] font-mono text-[11px] leading-[14px] font-bold text-amber-950 uppercase shadow-sm"
				style:left={'clamp(0px, ' +
					(hint.x - 6) +
					'px, 100% - ' +
					(hint.code.length + (hint.scroll ? 3.5 : 1.5)) +
					'ch)'}
				style:top={'clamp(0px, ' + (hint.y - 9) + 'px, 100% - 16px)'}
				>{#if hint.scroll}↕
				{/if}<span class="opacity-55">{prefix}</span>{hint.code.slice(prefix.length)}</kbd
			>
		{/each}
	</div>
{/if}

<style>
	:global([data-keyboard-scroll-focus]:focus) {
		outline: 2px solid var(--ring);
		outline-offset: -2px;
	}
	/* File rows, chat messages and bot lists expose their action strips on group hover. */
	:global(
		html[data-keyboard-hints] [class*='group-hover'][class*=':opacity-100'][class*='opacity-0']
	) {
		opacity: 1;
		transition: none;
	}
	:global(
		html[data-keyboard-hints]
			[class*='group-hover'][class*=':pointer-events-auto'][class~='pointer-events-none']
	) {
		pointer-events: auto;
	}
</style>
