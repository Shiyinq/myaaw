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
			data-desktop-header
			class="mobile-top-chrome pointer-events-none absolute inset-x-0 top-0 z-30 flex h-[calc(var(--mobile-header-h)+var(--safe-top))] items-center gap-2 px-3 pt-[var(--safe-top)] sm:px-4 md:h-16 md:justify-between md:pt-0 md:pl-4 lg:px-6"
		>
			<!-- Reserves symmetric space for the floating left mascot Liquid Glass circle on mobile -->
			<span class="size-10 shrink-0 md:hidden" aria-hidden="true"></span>
			<div class="flex min-w-0 flex-1 justify-center md:flex-none md:justify-start">
				<h1
					class="pointer-events-auto inline-flex max-w-[min(100%,14rem)] items-center text-[length:var(--mobile-nav-title)] font-semibold tracking-[-0.015em] text-foreground md:h-11 md:max-w-full md:rounded-full md:border md:border-border/75 md:bg-card/85 md:px-4 md:text-sm md:tracking-tight md:shadow-sm md:backdrop-blur-md terminal:rounded-none md:frost-card"
				>
					<span class="truncate">{t('myaaw.nav.teams')}</span>
				</h1>
			</div>
			<div
				class="pointer-events-auto flex shrink-0 items-center justify-end gap-1.5 sm:gap-2 md:ml-auto"
			>
				{#if teamLiveSummary.approval > 0}
					<span
						class="hidden h-10 items-center gap-1.5 rounded-full border border-amber-500/40 bg-amber-50/90 px-3 text-xs font-medium text-amber-800 shadow-sm backdrop-blur-md terminal:rounded-none sm:inline-flex md:h-11 md:px-3.5 dark:bg-amber-950/85 dark:text-amber-300"
					>
						<ShieldAlert class="size-3.5 shrink-0" />
						<span>{teamLiveSummary.approval} {t('myaaw.teams.status_approval')}</span>
					</span>
				{/if}
				{#if teamLiveSummary.working > 0}
					<span
						class="hidden h-10 items-center gap-2 rounded-full border border-blue-500/40 bg-blue-50/90 px-3 text-xs font-medium text-blue-700 shadow-sm backdrop-blur-md terminal:rounded-none sm:inline-flex md:h-11 md:px-3.5 dark:bg-blue-950/85 dark:text-blue-300"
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
						class="hidden h-11 items-center gap-2 rounded-full border border-border/75 bg-card/85 px-3.5 text-xs font-medium text-muted-foreground shadow-sm backdrop-blur-md terminal:rounded-none sm:inline-flex frost-card"
					>
						<span class="size-2 shrink-0 rounded-full bg-emerald-500"></span>
						<span>{t('myaaw.teams.summary_all_idle')}</span>
					</span>
				{/if}
				<button
					type="button"
					class="mobile-glass-control mobile-press inline-flex size-10 shrink-0 items-center justify-center gap-2 rounded-full text-[13px] font-medium text-foreground transition-colors focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none terminal:rounded-none sm:h-10 sm:w-auto sm:px-3.5 md:h-11 md:border md:border-border/75 md:bg-card/85 md:px-4 md:text-muted-foreground md:shadow-sm md:backdrop-blur-md md:hover:bg-card/95 md:hover:text-foreground md:frost-card"
					onclick={() => teamsStore.autoLayout()}
					aria-label={t('myaaw.teams.auto_layout')}
					title={t('myaaw.teams.auto_layout')}
				>
					<LayoutGrid class="size-[18px] shrink-0 sm:size-3.5" />
					<span class="hidden sm:inline">{t('myaaw.teams.auto_layout')}</span>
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
