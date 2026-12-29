<script lang="ts">
	import { tick } from 'svelte';
	import { ChevronDown, ChevronUp } from 'lucide-svelte';
	import type { Snippet } from 'svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';

	interface Props {
		/** Maximum visible height in pixels while collapsed. */
		maxHeight?: number;
		children: Snippet;
	}

	let { maxHeight = 256, children }: Props = $props();

	const { t } = useTranslation();

	let expanded = $state(false);
	let contentHeight = $state(0);
	let viewport = $state<HTMLDivElement | null>(null);
	const overflows = $derived(contentHeight > maxHeight + 1);

	async function toggle() {
		const collapsing = expanded;
		expanded = !expanded;
		if (!collapsing) return;
		// Collapsing shortens the bubble; if the reader had scrolled down through the
		// expanded text, bring the bubble back into view instead of stranding them.
		// Snap instead of animating: a tall bubble can clamp scrollTop to the shorter
		// transcript's bottom first, and animating from there reads as "jump to the
		// bottom, then slide up". Instant keeps DM and Group identical.
		await tick();
		viewport?.scrollIntoView({ block: 'nearest', behavior: 'auto' });
	}
</script>

<div
	bind:this={viewport}
	class="relative scroll-mt-24 scroll-mb-4 overflow-hidden"
	class:md-message-clamped={overflows && !expanded}
	style:max-height={expanded ? undefined : `${maxHeight}px`}
>
	<div bind:clientHeight={contentHeight}>{@render children()}</div>
</div>
{#if overflows}
	<button
		type="button"
		class="mt-1.5 inline-flex items-center gap-1 rounded-md text-xs font-medium text-muted-foreground transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
		aria-expanded={expanded}
		onclick={() => void toggle()}
	>
		{expanded ? t('myaaw.chat.bubble_collapse') : t('myaaw.chat.bubble_expand')}
		{#if expanded}
			<ChevronUp class="h-3.5 w-3.5" />
		{:else}
			<ChevronDown class="h-3.5 w-3.5" />
		{/if}
	</button>
{/if}

<style>
	.md-message-clamped {
		-webkit-mask-image: linear-gradient(to bottom, #000 calc(100% - 2.5rem), transparent);
		mask-image: linear-gradient(to bottom, #000 calc(100% - 2.5rem), transparent);
	}
</style>
