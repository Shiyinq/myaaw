<script lang="ts">
	import { X, ZoomIn, ZoomOut } from 'lucide-svelte';
	import { mode } from 'mode-watcher';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { renderMermaid, type MermaidMode } from '$lib/utils/mermaid';
	import { attachPanZoom, type PanZoomHandle } from '$lib/utils/panZoom';

	/*
	 * Fullscreen reader for one mermaid fence. Markdown.svelte opens it from the
	 * diagram toolbar; the SVG is rendered here from the same source, so the
	 * viewer works even when the inline block is showing its source.
	 *
	 * Zoom and pan follow LightBox: the picture is fitted to the viewport at
	 * 100%, and the transform grows it around the pointer or pinch, so a dense
	 * diagram can be read without changing the page layout around it.
	 */

	interface Props {
		/** Mermaid source, exactly as it appeared in the answer. */
		source: string;
		open?: boolean;
	}

	let { source, open = $bindable(false) }: Props = $props();

	const { t } = useTranslation();

	const MIN_SCALE = 0.25;
	const MAX_SCALE = 8;

	let stage = $state<HTMLDivElement | null>(null);
	let closeButton = $state<HTMLButtonElement | null>(null);

	let svg = $state('');
	let failed = $state(false);
	let scale = $state(1);
	let offsetX = $state(0);
	let offsetY = $state(0);
	let dragging = $state(false);

	let controller: PanZoomHandle | null = null;
	/**
	 * The click that dismisses the viewer must start on the empty backdrop. Pointer
	 * capture retargets the follow-up click to the stage even when the press began
	 * on the diagram, and a pan that ends over the diagram would otherwise close it.
	 */
	let pressedBackdrop = false;

	let diagramMode: MermaidMode = $derived(mode.current === 'dark' ? 'dark' : 'light');
	let isZoomed = $derived(scale > 1.001);
	let zoomLabel = $derived(`${Math.round(scale * 100)}%`);

	function resetZoom() {
		controller?.reset();
		if (!controller) {
			scale = 1;
			offsetX = 0;
			offsetY = 0;
			dragging = false;
		}
	}

	function zoomBy(factor: number) {
		controller?.zoomBy(factor);
	}

	function close() {
		open = false;
	}

	$effect(() => {
		const src = source;
		const diagramTheme = diagramMode;
		let cancelled = false;
		svg = '';
		failed = false;
		void renderMermaid(src, diagramTheme)
			.then((markup) => {
				if (!cancelled) svg = markup;
			})
			.catch(() => {
				if (!cancelled) failed = true;
			});
		return () => {
			cancelled = true;
		};
	});

	$effect(() => {
		if (!open) return;
		closeButton?.focus({ preventScroll: true });
	});

	$effect(() => {
		if (!open || typeof document === 'undefined') return;
		const previous = document.body.style.overflow;
		document.body.style.overflow = 'hidden';
		return () => {
			document.body.style.overflow = previous;
		};
	});

	$effect(() => {
		if (!open) return;
		const onKey = (event: KeyboardEvent) => {
			switch (event.key) {
				case 'Escape':
					event.preventDefault();
					close();
					break;
				case '+':
				case '=':
					event.preventDefault();
					zoomBy(1.25);
					break;
				case '-':
				case '_':
					event.preventDefault();
					zoomBy(0.8);
					break;
				case '0':
					event.preventDefault();
					resetZoom();
					break;
			}
		};
		window.addEventListener('keydown', onKey);
		return () => window.removeEventListener('keydown', onKey);
	});

	// Pointer and touch gestures are shared with the inline diagram cards.
	$effect(() => {
		if (!open) return;
		const node = stage;
		if (!node) return;
		const handle = attachPanZoom({
			element: node,
			get: () => ({ scale, offsetX, offsetY }),
			set: (next) => {
				scale = next.scale;
				offsetX = next.offsetX;
				offsetY = next.offsetY;
			},
			minScale: MIN_SCALE,
			maxScale: MAX_SCALE,
			wheelZoom: 'always',
			onDragChange: (next) => {
				dragging = next;
			},
			onPointerDown: (event) => {
				pressedBackdrop = event.target === node;
			},
			onClick: (event, moved) => {
				// Only a press that began on the empty area dismisses the viewer, and never
				// after a pan: the drag was meant to move the diagram, not to close it.
				const dismiss = pressedBackdrop && !moved && event.target === node;
				pressedBackdrop = false;
				if (dismiss) close();
			}
		});
		controller = handle;
		return () => {
			controller = null;
			handle.destroy();
		};
	});

	const buttonClass =
		'pointer-events-auto grid size-9 place-items-center rounded-full bg-black/50 text-white transition-colors hover:bg-black/70 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white';
</script>

{#if open}
	<div
		class="fixed inset-0 z-100 select-none bg-black/90 text-white"
		role="dialog"
		aria-modal="true"
		aria-label={t('common.markdown.expand')}
	>
		<div
			bind:this={stage}
			class="mermaid-viewer absolute inset-0 flex touch-none items-center justify-center overflow-hidden p-4 pt-20 pb-16"
			role="presentation"
		>
			{#if svg}
				<div
					class="rounded-lg bg-background p-3 shadow-2xl will-change-transform"
					class:transition-transform={!dragging}
					class:duration-150={!dragging}
					class:cursor-grab={isZoomed && !dragging}
					class:cursor-grabbing={isZoomed && dragging}
					class:cursor-zoom-in={!isZoomed}
					style:transform={`translate(${offsetX}px, ${offsetY}px) scale(${scale})`}
				>
					<!-- eslint-disable-next-line svelte/no-at-html-tags -->
					{@html svg}
				</div>
			{:else if failed}
				<pre
					class="max-h-full max-w-full overflow-auto rounded-lg bg-black/40 p-4 text-xs text-white/80">{source}</pre>
			{:else}
				<span class="text-xs text-white/60">{t('common.loading')}</span>
			{/if}
		</div>

		<div class="pointer-events-none absolute inset-x-0 top-0 flex justify-end gap-1 p-3">
			<button
				type="button"
				class={buttonClass}
				title={t('common.markdown.zoom_out')}
				aria-label={t('common.markdown.zoom_out')}
				onclick={() => zoomBy(0.8)}
			>
				<ZoomOut class="h-4 w-4" />
			</button>
			<button
				type="button"
				class="pointer-events-auto min-w-14 rounded-full bg-black/50 px-2 py-1.5 text-xs font-medium text-white tabular-nums transition-colors hover:bg-black/70"
				title={t('common.markdown.zoom_reset')}
				aria-label={t('common.markdown.zoom_reset')}
				onclick={resetZoom}
			>
				{zoomLabel}
			</button>
			<button
				type="button"
				class={buttonClass}
				title={t('common.markdown.zoom_in')}
				aria-label={t('common.markdown.zoom_in')}
				onclick={() => zoomBy(1.25)}
			>
				<ZoomIn class="h-4 w-4" />
			</button>
			<button
				bind:this={closeButton}
				type="button"
				class={buttonClass}
				title={t('common.markdown.close')}
				aria-label={t('common.markdown.close')}
				onclick={close}
			>
				<X class="h-4 w-4" />
			</button>
		</div>
	</div>
{/if}

<style>
	/*
	 * The diagram is fitted to the viewport at 100% (max-width and max-height keep
	 * the ratio), then the wrapper's transform zooms it around the pointer.
	 */
	.mermaid-viewer :global(svg) {
		display: block;
		max-width: calc(100vw - 4rem);
		max-height: calc(100dvh - 11rem);
		height: auto;
	}
</style>
