<script lang="ts">
	import { X } from 'lucide-svelte';
	import SidebarToggleIcon from '$lib/components/app/SidebarToggleIcon.svelte';
	import Myaaw from '$lib/components/common/Myaaw.svelte';
	import MyaawWordmark from '$lib/components/common/MyaawWordmark.svelte';
	import { agentSelection, sidebar } from '$lib/stores';
	import { useTranslation } from '$lib/i18n/useTranslation';

	const { t } = useTranslation();

	interface Props {
		/** Icon-only rail: the wordmark fades out and a re-expand handle appears. */
		compact?: boolean;
		/** Optional compact badge displayed beside the Myaaw wordmark (e.g. "Cockpit"). */
		badge?: string;
		/** Dismisses the phone drawer; desktop never shows the close button. */
		onClose: () => void;
	}

	let { compact = false, badge = '', onClose }: Props = $props();
</script>

<!--
	One header for both sidebar widths. The logo box stays fixed while the rail
	animates; the wordmark fades. The collapse handle is pinned to the header's
	right edge (not `ml-auto`, which slid it over the logo mid-transition) and only
	fades in after the rail has finished widening.
-->
<div
	data-sidebar-brand
	class="relative flex h-14 shrink-0 items-center overflow-hidden pr-2 pl-4 md:pr-0"
>
	<a
		href="/app"
		onclick={onClose}
		class={[
			'flex min-w-0 items-center rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-ring/60',
			compact ? 'h-full w-full' : ''
		]}
	>
		<div
			class="flex h-[54px] w-[54px] shrink-0 items-center justify-center transition-transform duration-200 {compact
				? '-translate-x-[15px] scale-[0.741]'
				: 'translate-x-0 scale-100'}"
			data-brand-logo
			data-compact={compact ? 'true' : undefined}
		>
			<Myaaw mood="attentif" size={54} color={agentSelection.color} />
		</div>
		<div
			class={[
				'flex min-w-0 flex-col justify-center overflow-hidden whitespace-nowrap transition-all duration-200',
				compact
					? 'w-0 max-w-0 p-0 opacity-0 delay-0'
					: 'max-w-44 py-1 pr-1.5 pl-0.5 opacity-100 delay-200'
			]}
		>
			<MyaawWordmark size={badge ? 'md' : 'lg'} class={badge ? '' : 'translate-y-[1px]'} />
			{#if badge}
				<span
					class="mt-0.5 text-[10px] leading-none font-semibold tracking-[0.16em] text-muted-foreground uppercase"
				>
					{badge}
				</span>
			{/if}
		</div>
	</a>
	<button
		data-sidebar-collapse
		class={[
			'absolute inset-y-0 right-0 hidden w-10 items-center justify-end self-stretch rounded-l-md pr-1 text-muted-foreground hover:bg-muted hover:text-foreground md:flex',
			compact
				? 'pointer-events-none opacity-0 transition-none'
				: 'opacity-100 transition-[opacity,color,background-color] duration-200 delay-200'
		]}
		onclick={() => sidebar.toggle()}
		title={t('myaaw.sidebar.collapse')}
		aria-label={t('myaaw.sidebar.collapse')}
		aria-keyshortcuts="Control+\\ Meta+\\"
	>
		<span class="grid size-6 place-items-center rounded-md bg-muted/70">
			<SidebarToggleIcon open={true} class="h-4 w-4" />
		</span>
	</button>
	<button
		class="ml-auto flex w-10 shrink-0 items-center justify-end self-stretch rounded-l-md pr-2 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground md:hidden"
		onclick={onClose}
		title={t('myaaw.sidebar.close')}
		aria-label={t('myaaw.sidebar.close')}
	>
		<X class="h-4 w-4" />
	</button>
</div>

<button
	data-sidebar-expand
	class={[
		'absolute top-4 -right-3 z-50 flex h-6 w-6 items-center justify-center rounded-full border bg-card text-muted-foreground shadow-sm frost-card hover:bg-muted hover:text-foreground',
		compact
			? 'opacity-100 transition-opacity duration-200 delay-200'
			: 'pointer-events-none opacity-0 transition-none'
	]}
	inert={!compact}
	aria-hidden={!compact}
	onclick={() => sidebar.toggle()}
	title={t('myaaw.sidebar.expand')}
	aria-label={t('myaaw.sidebar.expand')}
	aria-keyshortcuts="Control+\\ Meta+\\"
>
	<SidebarToggleIcon open={false} class="h-4 w-4" />
</button>
