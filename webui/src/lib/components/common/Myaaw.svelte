<script lang="ts">
	import { untrack, type Snippet } from 'svelte';
	import {
		BLOUB_DEFAULT_COLOR,
		mascotSrc,
		type MascotFraming,
		type BloubColor,
		type BloubCycle,
		type BloubMood
	} from '$lib/bloub';
	import { prefersReducedMotion } from 'svelte/motion';
	import { preferences } from '$lib/stores/preferences.svelte';
	import { cn } from '$lib/utils';

	interface Props {
		/** Expression to display when no cycle is selected. */
		mood?: BloubMood;
		/** Motion sequence. Reduced motion uses a still from the same pose. */
		cycle?: BloubCycle;
		/** Palette key. Agents carry their own; everything else stays ink. */
		color?: BloubColor;
		size?: number;
		framing?: MascotFraming;
		/** Accessible text. Omit for decorative instances (the default). */
		label?: string;
		/** Rendered instead of the image if the asset fails to load. */
		fallback?: Snippet;
		/** Set for above-the-fold instances such as the splash. */
		eager?: boolean;
		onmouseenter?: (event: MouseEvent) => void;
		onmouseleave?: (event: MouseEvent) => void;
		/** Trim the small transparent foot margin above a caption. */
		tight?: boolean;
		/** Cross-fade when the source changes instead of cutting straight to it. */
		fade?: boolean;
		class?: string;
	}

	let {
		mood = 'neutre',
		cycle,
		color = BLOUB_DEFAULT_COLOR,
		size = 64,
		framing = 'head',
		label,
		fallback,
		eager = false,
		onmouseenter,
		onmouseleave,
		tight = false,
		fade = false,
		class: className = ''
	}: Props = $props();

	const reduced = $derived(preferences.value.reduceMotion || prefersReducedMotion.current);
	const src = $derived(mascotSrc(cycle ?? mood, color, framing, reduced));
	const tightMargin = $derived(
		tight && framing === 'full' ? `${-Math.floor(size * 0.06)}px` : undefined
	);

	// Track which source failed, so a new source retries without an effect (and
	// without a one-frame fallback flash).
	let failedSrc = $state('');
	const failed = $derived(failedSrc === src);

	// The outgoing layer stays fully opaque underneath while the incoming layer
	// fades in on top, so the shared body never fades. Once the new layer is
	// opaque the old one is dropped: its parts outside the body (the notification
	// badge) must not linger behind the new face.
	const FADE_MS = 120;
	let layers = $state<[string, string]>([untrack(() => src), '']);
	let top = $state(0);
	let reveal = $state(true);
	let settled = $state(true);
	let lastSrc = untrack(() => src);
	$effect(() => {
		const next = src;
		if (!fade || reduced) {
			lastSrc = next;
			layers = [next, ''];
			top = 0;
			reveal = true;
			settled = true;
			return;
		}
		if (next === lastSrc) return;
		lastSrc = next;
		untrack(() => {
			const slot = top === 0 ? 1 : 0;
			layers = slot === 0 ? [next, layers[1]] : [layers[0], next];
			top = slot;
			reveal = false;
			settled = false;
		});
		let inner = 0;
		let settle: ReturnType<typeof setTimeout> | undefined;
		// Two frames: paint the new layer at opacity 0, then transition it in.
		const outer = requestAnimationFrame(() => {
			inner = requestAnimationFrame(() => {
				reveal = true;
				// Drop the old layer only after the new one is fully opaque.
				settle = setTimeout(() => (settled = true), FADE_MS + 40);
			});
		});
		return () => {
			cancelAnimationFrame(outer);
			cancelAnimationFrame(inner);
			if (settle !== undefined) clearTimeout(settle);
		};
	});
</script>

{#if failed}
	<span
		class={cn('inline-flex shrink-0 items-center justify-center select-none', className)}
		style:width={`${size}px`}
		style:height={`${size}px`}
		style:margin-bottom={tightMargin}
		aria-hidden="true"
		{onmouseenter}
		{onmouseleave}
	>
		{@render fallback?.()}
	</span>
{:else if fade && !reduced}
	<span
		class={cn('relative inline-block shrink-0 select-none', className)}
		style:width={`${size}px`}
		style:height={`${size}px`}
		style:margin-bottom={tightMargin}
		role={label ? 'img' : undefined}
		aria-label={label}
		aria-hidden={label ? undefined : 'true'}
		{onmouseenter}
		{onmouseleave}
	>
		{#each layers as layerSrc, index (index)}
			{#if layerSrc && (index === top || !settled)}
				<img
					src={layerSrc}
					width={size}
					height={size}
					alt=""
					aria-hidden="true"
					loading={eager ? 'eager' : 'lazy'}
					decoding="async"
					draggable="false"
					class="absolute inset-0 h-full w-full object-contain dark:drop-shadow-[0_0_0.6px_#fff0cd]"
					style:opacity={index === top ? (reveal ? 1 : 0) : settled ? 0 : 1}
					style:z-index={index === top ? 1 : 0}
					style:transition={`opacity ${index === top ? FADE_MS : 80}ms ease-out`}
					onerror={() => (failedSrc = layerSrc)}
				/>
			{/if}
		{/each}
	</span>
{:else}
	<img
		{src}
		width={size}
		height={size}
		alt={label ?? ''}
		aria-hidden={label ? undefined : 'true'}
		loading={eager ? 'eager' : 'lazy'}
		decoding="async"
		draggable="false"
		class={cn('shrink-0 select-none dark:drop-shadow-[0_0_0.6px_#fff0cd]', className)}
		style:margin-bottom={tightMargin}
		onerror={() => (failedSrc = src)}
		{onmouseenter}
		{onmouseleave}
	/>
{/if}
