<script lang="ts">
	import { onMount } from 'svelte';
	import { fade } from 'svelte/transition';
	import { LayoutGrid } from 'lucide-svelte';
	import TeamsCanvas from '$lib/components/teams/TeamsCanvas.svelte';
	import TeamsInspector from '$lib/components/teams/TeamsInspector.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { teamsStore } from '$lib/stores/teams.svelte';

	const { t } = useTranslation();
	const inspectorOpen = $derived(teamsStore.hasSelection);

	onMount(() => teamsStore.hydrate());
</script>

<div class="relative flex h-full min-h-0 overflow-hidden">
	<div class="relative min-h-0 min-w-0 flex-1">
		<TeamsCanvas />
		<div
			class="pointer-events-none absolute inset-x-0 top-0 z-30 flex h-14 items-center justify-between gap-2 px-3 pl-12 sm:px-4 sm:pl-12 md:pl-4 lg:px-6"
		>
			<h1 class="truncate text-base font-bold tracking-tight text-foreground sm:text-lg">
				{t('myaaw.nav.teams')}
			</h1>
			<div class="pointer-events-auto ml-auto flex items-center gap-1.5 sm:gap-2">
				<button
					type="button"
					class="inline-flex h-8 items-center gap-1.5 rounded-md border bg-card/95 px-2.5 text-xs font-medium text-muted-foreground shadow-sm backdrop-blur-sm transition-colors hover:bg-muted hover:text-foreground sm:px-3"
					onclick={() => teamsStore.autoLayout()}
				>
					<LayoutGrid class="size-3.5 shrink-0" />
					<span>{t('myaaw.teams.auto_layout')}</span>
				</button>
			</div>
		</div>
	</div>

	{#if inspectorOpen}
		<button
			type="button"
			class="fixed inset-0 z-40 bg-black/40 lg:hidden"
			aria-label={t('common.close')}
			onclick={() => teamsStore.clearSelection()}
			transition:fade={{ duration: 150 }}
		></button>
	{/if}

	<aside
		inert={!inspectorOpen}
		class={[
			'fixed inset-y-0 right-0 z-50 flex w-88 max-w-[92vw] shrink-0 flex-col overflow-hidden border-l bg-card shadow-xl frost-drawer transition-transform duration-200 ease-out motion-reduce:transition-none lg:static lg:z-auto lg:h-full lg:max-w-none lg:translate-x-0 lg:shadow-none lg:transition-[width] lg:duration-200',
			inspectorOpen
				? 'translate-x-0 lg:w-88'
				: 'pointer-events-none translate-x-full lg:pointer-events-auto lg:w-0 lg:border-l-0'
		]}
	>
		<div class="flex h-full w-full flex-col lg:w-88 lg:min-w-88">
			<TeamsInspector />
		</div>
	</aside>
</div>
