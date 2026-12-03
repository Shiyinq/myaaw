<script lang="ts">
	import { page } from '$app/state';
	import {
		ChevronDown,
		ChevronRight,
		ChevronUp,
		ChevronsUp,
		FolderKanban,
		Minus
	} from 'lucide-svelte';
	import TeamsAvatar from '$lib/components/teams/TeamsAvatar.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import KanbanProjectsList from './KanbanProjectsList.svelte';
	import { listActors, resolveActor } from './actors';
	import { priorityIconClass } from './priority';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import {
		ALL_KANBAN_PRIORITIES,
		CORE_KANBAN_STATUSES,
		kanbanStore,
		type KanbanPriority,
		type KanbanStatus
	} from '$lib/stores/kanban.svelte';

	let { onClose }: { onClose: () => void } = $props();
	const { t } = useTranslation();

	let statusCollapsed = $state(false);
	let prioritiesCollapsed = $state(false);
	let assigneesCollapsed = $state(false);

	const statusDots: Record<KanbanStatus, string> = {
		backlog: 'bg-stone-400',
		todo: 'bg-slate-400',
		in_progress: 'bg-blue-500',
		blocked: 'bg-amber-500',
		review: 'bg-purple-500',
		done: 'bg-emerald-500',
		failed: 'bg-red-500',
		cancelled: 'bg-zinc-400'
	};

	const routeProjectId = $derived(page.params.project ?? '');
	const sidebarProject = $derived(
		kanbanStore.activeProject ??
			(routeProjectId ? kanbanStore.projectById(routeProjectId) : undefined)
	);
	const sidebarProjectLoading = $derived(
		Boolean(routeProjectId) &&
			!sidebarProject &&
			(!kanbanStore.loaded || kanbanStore.isBoardLoading(routeProjectId))
	);
	const boardLoaded = $derived(
		sidebarProject ? kanbanStore.isBoardLoaded(sidebarProject.id) : false
	);
	const serverFacets = $derived(
		sidebarProject ? kanbanStore.facetsForProject(sidebarProject.id) : undefined
	);
	const scopedCards = $derived(
		sidebarProject ? kanbanStore.cardsForProject(sidebarProject.id) : kanbanStore.activeCards
	);

	const statusCounts = $derived.by<Record<KanbanStatus, number>>(() => {
		if (serverFacets) {
			const counts = serverFacets.statusCounts;
			return {
				backlog: counts.backlog ?? 0,
				todo: counts.todo ?? 0,
				in_progress: counts.in_progress ?? 0,
				blocked: counts.blocked ?? 0,
				review: counts.review ?? 0,
				done: counts.done ?? 0,
				failed: counts.failed ?? 0,
				cancelled: counts.cancelled ?? 0
			};
		}
		if (sidebarProject && !boardLoaded) {
			const counts = sidebarProject.cardCounts ?? {};
			return {
				backlog: counts.backlog ?? 0,
				todo: counts.todo ?? 0,
				in_progress: counts.in_progress ?? 0,
				blocked: counts.blocked ?? 0,
				review: counts.review ?? 0,
				done: counts.done ?? 0,
				failed: counts.failed ?? 0,
				cancelled: counts.cancelled ?? 0
			};
		}
		return {
			backlog: scopedCards.filter((card) => card.status === 'backlog').length,
			todo: scopedCards.filter((card) => card.status === 'todo').length,
			in_progress: scopedCards.filter((card) => card.status === 'in_progress').length,
			blocked: scopedCards.filter((card) => card.status === 'blocked').length,
			review: scopedCards.filter((card) => card.status === 'review').length,
			done: scopedCards.filter((card) => card.status === 'done').length,
			failed: scopedCards.filter((card) => card.status === 'failed').length,
			cancelled: scopedCards.filter((card) => card.status === 'cancelled').length
		};
	});

	const priorityCounts = $derived.by<Record<KanbanPriority, number>>(() => {
		if (serverFacets) {
			const counts = serverFacets.priorityCounts;
			return {
				urgent: counts.urgent ?? 0,
				high: counts.high ?? 0,
				medium: counts.medium ?? 0,
				low: counts.low ?? 0
			};
		}
		const counts: Record<KanbanPriority, number> = {
			urgent: 0,
			high: 0,
			medium: 0,
			low: 0
		};
		for (const card of scopedCards) {
			counts[card.priority] = (counts[card.priority] ?? 0) + 1;
		}
		return counts;
	});

	const assignees = $derived.by(() => {
		const countById = new Map<string, number>();
		if (serverFacets) {
			for (const [actorId, count] of Object.entries(serverFacets.assigneeCounts)) {
				if (actorId) countById.set(actorId, count);
			}
		} else {
			for (const card of scopedCards) {
				if (!card.assignee) continue;
				countById.set(card.assignee, (countById.get(card.assignee) ?? 0) + 1);
			}
		}
		const all = listActors(false);
		const seen = new Set(all.map((actor) => actor.id));
		const extras = [...countById.keys()]
			.filter((id) => !seen.has(id))
			.map((id) => resolveActor(id));
		return [...all, ...extras]
			.map((actor) => ({ actor, count: countById.get(actor.id) ?? 0 }))
			.sort((a, b) => b.count - a.count || a.actor.name.localeCompare(b.actor.name));
	});
</script>

<div class="flex min-h-0 flex-1 flex-col overflow-hidden">
	<!-- Projects switcher (bounded height so board status & assignees never get pushed away) -->
	<KanbanProjectsList bounded showAllLink={Boolean(sidebarProject || routeProjectId)} {onClose} />

	{#if sidebarProject}
		<!-- Active project board status -->
		<div class={['shrink-0 border-b p-3', statusCollapsed ? 'pb-2' : 'space-y-2']}>
			<div class="flex items-center justify-between gap-2 px-1">
				<button
					type="button"
					class="inline-flex min-w-0 items-center gap-1 text-xs font-semibold text-foreground transition-colors hover:text-primary"
					aria-expanded={!statusCollapsed}
					onclick={() => (statusCollapsed = !statusCollapsed)}
				>
					{#if statusCollapsed}
						<ChevronRight class="size-3.5 shrink-0" />
					{:else}
						<ChevronDown class="size-3.5 shrink-0" />
					{/if}
					<span class="truncate">{t('myaaw.kanban.board_summary')}</span>
					{#if statusCollapsed && scopedCards.length > 0}
						<span
							class="rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground tabular-nums"
						>
							{scopedCards.length}
						</span>
					{/if}
				</button>
				{#if kanbanStore.statusFilter}
					<button
						type="button"
						class="shrink-0 text-[11px] font-medium text-primary hover:underline"
						onclick={() => kanbanStore.clearStatusFilter()}
					>
						{t('myaaw.kanban.clear_filter')}
					</button>
				{/if}
			</div>
			{#if !statusCollapsed}
				<div class="grid grid-cols-2 gap-1.5 text-[11px]">
					{#each CORE_KANBAN_STATUSES as st (st)}
						{@const active = kanbanStore.statusFilter === st}
						<button
							type="button"
							data-kanban-sidebar-status={st}
							aria-pressed={active}
							class={[
								'flex items-center justify-between gap-1 rounded-md px-2 py-1 text-left transition-colors',
								active
									? 'bg-accent font-medium text-accent-foreground ring-1 ring-primary/35'
									: 'bg-muted/40 text-muted-foreground hover:bg-muted hover:text-foreground'
							]}
							onclick={() => {
								kanbanStore.toggleStatusFilter(st);
								onClose();
							}}
						>
							<span class="inline-flex min-w-0 items-center gap-1.5">
								<span class={['size-2 shrink-0 rounded-full', statusDots[st]]}></span>
								<span class="truncate">{t(`myaaw.kanban.status_${st}`)}</span>
							</span>
							<span
								class={[
									'shrink-0 font-semibold tabular-nums',
									active ? 'text-accent-foreground' : 'text-foreground'
								]}
							>
								{statusCounts[st]}
							</span>
						</button>
					{/each}
				</div>
			{/if}
		</div>

		<!-- Active project priorities filter -->
		<div class={['shrink-0 border-b p-3', prioritiesCollapsed ? 'pb-2' : 'space-y-2']}>
			<div class="flex items-center justify-between gap-2 px-1">
				<button
					type="button"
					class="inline-flex min-w-0 items-center gap-1 text-xs font-semibold text-foreground transition-colors hover:text-primary"
					aria-expanded={!prioritiesCollapsed}
					onclick={() => (prioritiesCollapsed = !prioritiesCollapsed)}
				>
					{#if prioritiesCollapsed}
						<ChevronRight class="size-3.5 shrink-0" />
					{:else}
						<ChevronDown class="size-3.5 shrink-0" />
					{/if}
					<span class="truncate">{t('myaaw.kanban.filter_priority')}</span>
					{#if prioritiesCollapsed && scopedCards.length > 0}
						<span
							class="rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground tabular-nums"
						>
							{scopedCards.length}
						</span>
					{/if}
				</button>
				{#if kanbanStore.priorityFilter}
					<button
						type="button"
						class="shrink-0 text-[11px] font-medium text-primary hover:underline"
						onclick={() => kanbanStore.clearPriorityFilter()}
					>
						{t('myaaw.kanban.clear_filter')}
					</button>
				{/if}
			</div>
			{#if !prioritiesCollapsed}
				<div class="grid grid-cols-2 gap-1.5 text-[11px]">
					{#each ALL_KANBAN_PRIORITIES as pr (pr)}
						{@const active = kanbanStore.priorityFilter === pr}
						<button
							type="button"
							data-kanban-sidebar-priority={pr}
							aria-pressed={active}
							class={[
								'flex items-center justify-between gap-1 rounded-md px-2 py-1 text-left transition-colors',
								active
									? 'bg-accent font-medium text-accent-foreground ring-1 ring-primary/35'
									: 'bg-muted/40 text-muted-foreground hover:bg-muted hover:text-foreground'
							]}
							onclick={() => {
								kanbanStore.togglePriorityFilter(pr);
								onClose();
							}}
						>
							<span class="inline-flex min-w-0 items-center gap-1.5">
								{#if pr === 'urgent'}
									<ChevronsUp class={`size-3 shrink-0 ${priorityIconClass('urgent')}`} />
								{:else if pr === 'high'}
									<ChevronUp class={`size-3 shrink-0 ${priorityIconClass('high')}`} />
								{:else if pr === 'low'}
									<ChevronDown class={`size-3 shrink-0 ${priorityIconClass('low')}`} />
								{:else}
									<Minus class={`size-3 shrink-0 ${priorityIconClass('medium')}`} />
								{/if}
								<span class="truncate">{t(`myaaw.kanban.priority_${pr}`)}</span>
							</span>
							<span
								class={[
									'shrink-0 font-semibold tabular-nums',
									active ? 'text-accent-foreground' : 'text-foreground'
								]}
							>
								{priorityCounts[pr]}
							</span>
						</button>
					{/each}
				</div>
			{/if}
		</div>

		<!-- Assignee filter -->
		<div
			class={[
				'flex shrink-0 items-center justify-between gap-2 px-4 pt-3',
				assigneesCollapsed ? 'pb-2' : 'pb-1.5'
			]}
		>
			<button
				type="button"
				class="inline-flex min-w-0 items-center gap-1 text-xs font-semibold text-foreground transition-colors hover:text-primary"
				aria-expanded={!assigneesCollapsed}
				onclick={() => (assigneesCollapsed = !assigneesCollapsed)}
			>
				{#if assigneesCollapsed}
					<ChevronRight class="size-3.5 shrink-0" />
				{:else}
					<ChevronDown class="size-3.5 shrink-0" />
				{/if}
				<span class="truncate">{t('myaaw.kanban.filter_assignee')}</span>
				{#if assigneesCollapsed && assignees.length > 0}
					<span
						class="rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground tabular-nums"
					>
						{assignees.length}
					</span>
				{/if}
			</button>
			{#if kanbanStore.assigneeFilter}
				<button
					type="button"
					class="shrink-0 text-[11px] font-medium text-primary hover:underline"
					onclick={() => kanbanStore.clearAssigneeFilter()}
				>
					{t('myaaw.kanban.clear_filter')}
				</button>
			{/if}
		</div>

		{#if !assigneesCollapsed}
			<ul class="min-h-0 flex-1 space-y-0.5 overflow-y-auto px-2 pb-3">
				{#each assignees as item (item.actor.id)}
					{@const active = kanbanStore.assigneeFilter === item.actor.id}
					<li>
						<button
							type="button"
							class={[
								'flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-xs transition-colors',
								active
									? 'bg-accent font-medium text-accent-foreground'
									: 'text-muted-foreground hover:bg-muted hover:text-foreground'
							]}
							onclick={() => {
								kanbanStore.setAssigneeFilter(item.actor.id);
								onClose();
							}}
						>
							<TeamsAvatar node={item.actor} size={24} />
							<span class="min-w-0 flex-1 truncate">{item.actor.name}</span>
							{#if item.count > 0}
								<span
									class="shrink-0 rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground tabular-nums"
								>
									{item.count}
								</span>
							{/if}
						</button>
					</li>
				{/each}
			</ul>
		{/if}
	{:else if sidebarProjectLoading}
		<div
			role="status"
			aria-label={t('common.loading')}
			class="skeleton-group-delayed flex min-h-0 flex-1 flex-col overflow-hidden"
		>
			<div class="shrink-0 space-y-2 border-b p-3">
				<Skeleton class="h-3.5 w-24 rounded" />
				<div class="grid grid-cols-2 gap-1.5">
					{#each [0, 1, 2, 3, 4, 5] as idx (idx)}
						<Skeleton class="h-6 w-full rounded-md" />
					{/each}
				</div>
			</div>
			<div class="shrink-0 space-y-2 border-b p-3">
				<Skeleton class="h-3.5 w-20 rounded" />
				<div class="grid grid-cols-2 gap-1.5">
					{#each [0, 1, 2, 3] as idx (idx)}
						<Skeleton class="h-6 w-full rounded-md" />
					{/each}
				</div>
			</div>
			<div class="space-y-2 p-3">
				<Skeleton class="h-3.5 w-28 rounded" />
				{#each [0, 1, 2] as idx (idx)}
					<div class="flex items-center gap-2 px-1 py-1">
						<Skeleton class="size-6 shrink-0 rounded-full" />
						<Skeleton class="h-3.5 flex-1 rounded" />
						<Skeleton class="h-4 w-6 rounded-full" />
					</div>
				{/each}
			</div>
		</div>
	{:else}
		<div class="p-4 text-xs leading-relaxed text-muted-foreground">
			<div class="flex items-start gap-2 rounded-lg border border-dashed p-3">
				<FolderKanban class="mt-0.5 size-4 shrink-0" />
				<p>{t('myaaw.kanban.pick_project_hint')}</p>
			</div>
		</div>
	{/if}
</div>
