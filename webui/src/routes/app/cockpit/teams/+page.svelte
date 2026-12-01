<script lang="ts">
	import { onMount } from 'svelte';
	import { fade } from 'svelte/transition';
	import { LayoutGrid, ShieldAlert } from 'lucide-svelte';
	import TeamsCanvas from '$lib/components/teams/TeamsCanvas.svelte';
	import TeamsInspector from '$lib/components/teams/TeamsInspector.svelte';
	import { resolveAgentActivity } from '$lib/components/teams/activity';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { groupsStore } from '$lib/stores/groups.svelte';
	import { kanbanStore } from '$lib/stores/kanban.svelte';
	import { teamsStore } from '$lib/stores/teams.svelte';

	const { t } = useTranslation();
	const inspectorOpen = $derived(teamsStore.hasSelection);

	const teamLiveSummary = $derived.by(() => {
		let working = 0;
		let approval = 0;
		let idle = 0;
		for (const node of teamsStore.nodes) {
			const agent = teamsStore.agentNameOf(node.id);
			if (!agent) continue;
			const act = resolveAgentActivity(agent);
			if (act.status === 'working') working += 1;
			else if (act.status === 'approval') approval += 1;
			else if (act.status === 'idle') idle += 1;
		}
		return { working, approval, idle };
	});

	onMount(() => {
		teamsStore.hydrate();
		if (!kanbanStore.loaded && !kanbanStore.loading) {
			void kanbanStore.hydrate();
		}
		if (!groupsStore.loaded && !groupsStore.loading) {
			void groupsStore.load();
		}
	});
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
				{#if teamLiveSummary.approval > 0}
					<span
						class="inline-flex h-8 items-center gap-1.5 rounded-md border border-amber-500/40 bg-amber-50/95 px-2.5 text-xs font-medium text-amber-800 shadow-sm backdrop-blur-sm dark:bg-amber-950/90 dark:text-amber-300"
					>
						<ShieldAlert class="size-3.5 shrink-0" />
						<span>{teamLiveSummary.approval} {t('myaaw.teams.status_approval')}</span>
					</span>
				{/if}
				{#if teamLiveSummary.working > 0}
					<span
						class="inline-flex h-8 items-center gap-1.5 rounded-md border border-blue-500/40 bg-blue-50/95 px-2.5 text-xs font-medium text-blue-700 shadow-sm backdrop-blur-sm dark:bg-blue-950/90 dark:text-blue-300"
					>
						<span class="relative flex size-2 shrink-0">
							<span
								class="absolute inline-flex size-full animate-ping rounded-full bg-blue-500 opacity-75"
							></span>
							<span class="relative inline-flex size-2 rounded-full bg-blue-500"></span>
						</span>
						<span>{t('myaaw.teams.summary_working', { count: teamLiveSummary.working })}</span>
					</span>
				{:else if teamLiveSummary.idle > 0}
					<span
						class="hidden h-8 items-center gap-1.5 rounded-md border bg-card/95 px-2.5 text-xs font-medium text-muted-foreground shadow-sm backdrop-blur-sm sm:inline-flex"
					>
						<span class="size-2 shrink-0 rounded-full bg-emerald-500"></span>
						<span>{t('myaaw.teams.summary_all_idle')}</span>
					</span>
				{/if}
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
