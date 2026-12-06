<script lang="ts">
	import { fade } from 'svelte/transition';
	import { ArrowDown } from 'lucide-svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { cn } from '$lib/utils';

	interface Props {
		visible: boolean;
		unreadCount?: number;
		onclick: () => void;
		class?: string;
	}

	let { visible, unreadCount = 0, onclick, class: className }: Props = $props();

	const { t } = useTranslation();
</script>

{#if visible}
	<button
		type="button"
		transition:fade={{ duration: 150 }}
		{onclick}
		title={t('myaaw.groups.scroll_bottom')}
		aria-label={t('myaaw.groups.scroll_bottom')}
		class={cn(
			'absolute -top-13 right-0 z-20 inline-flex h-11 items-center justify-center gap-1.5 rounded-full border bg-card text-muted-foreground shadow-sm transition-colors hover:bg-muted hover:text-foreground sm:-top-15 sm:h-12 frost-card',
			unreadCount > 0 ? 'px-3' : 'w-11 sm:w-12',
			className
		)}
	>
		{#if unreadCount > 0}
			<span
				class="inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-primary px-1.5 text-[11px] leading-none font-semibold text-primary-foreground tabular-nums"
			>
				{unreadCount > 99 ? '99+' : unreadCount}
			</span>
		{/if}
		<ArrowDown class="h-5 w-5" />
	</button>
{/if}
