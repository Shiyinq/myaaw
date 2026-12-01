<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { page } from '$app/state';
	import { Archive, ArrowLeft, FolderKanban, Plus, Search, ShieldAlert, X } from 'lucide-svelte';
	import KanbanCardItem from '$lib/components/kanban/KanbanCardItem.svelte';
	import KanbanCreateDialog from '$lib/components/kanban/KanbanCreateDialog.svelte';
	import KanbanInspector from '$lib/components/kanban/KanbanInspector.svelte';
	import { resolveActor } from '$lib/components/kanban/actors';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import {
		CORE_KANBAN_STATUSES,
		KANBAN_CARD_DRAG_TYPE,
		OUTCOME_KANBAN_STATUSES,
		kanbanStore,
		type KanbanStatus
	} from '$lib/stores/kanban.svelte';

	const { t } = useTranslation();

	let createCardOpen = $state(false);
	let createDefaultStatus = $state<KanbanStatus>('todo');
	let dragOverStatus = $state<KanbanStatus | null>(null);
	let hydrated = $state(false);

	const colorDots: Record<string, string> = {
		violet: 'bg-violet-500',
		bleu: 'bg-blue-500',
		vert: 'bg-emerald-500',
		ambre: 'bg-amber-500',
		rose: 'bg-rose-500',
		turquoise: 'bg-teal-500'
	};

	const routeProjectId = $derived(page.params.project ?? '');
	const activeProject = $derived(kanbanStore.projectById(routeProjectId));

	const visibleColumns = $derived<KanbanStatus[]>(
		kanbanStore.showOutcomes
			? [...CORE_KANBAN_STATUSES, ...OUTCOME_KANBAN_STATUSES]
			: CORE_KANBAN_STATUSES
	);

	const projectCards = $derived(kanbanStore.cardsForProject(routeProjectId));
	const projectApprovals = $derived(kanbanStore.pendingApprovalsForProject(routeProjectId));

	const outcomesCount = $derived(
		projectCards.filter((card) => card.status === 'failed' || card.status === 'cancelled').length
	);

	const filteredCards = $derived.by(() => {
		const q = kanbanStore.search.trim().toLowerCase();
		const assignee = kanbanStore.assigneeFilter;
		return projectCards.filter((card) => {
			if (assignee && card.assignee !== assignee) return false;
			if (q) {
				const haystack = [
					card.id,
					card.title,
					card.description,
					card.projectRef,
					resolveActor(card.assignee).name
				]
					.join(' ')
					.toLowerCase();
				if (!haystack.includes(q)) return false;
			}
			return true;
		});
	});

	function cardsInColumn(status: KanbanStatus) {
		return filteredCards.filter((card) => card.status === status);
	}

	function statusDotClass(status: KanbanStatus): string {
		switch (status) {
			case 'backlog':
				return 'bg-stone-400';
			case 'todo':
				return 'bg-slate-400';
			case 'in_progress':
				return 'bg-blue-500';
			case 'blocked':
				return 'bg-amber-500';
			case 'review':
				return 'bg-purple-500';
			case 'done':
				return 'bg-emerald-500';
			case 'failed':
				return 'bg-red-500';
			case 'cancelled':
				return 'bg-zinc-400';
		}
	}

	function openCreateCard(status: KanbanStatus = 'todo') {
		createDefaultStatus = status;
		createCardOpen = true;
	}

	function handleDragOver(event: DragEvent, status: KanbanStatus) {
		if (!event.dataTransfer?.types.includes(KANBAN_CARD_DRAG_TYPE)) return;
		event.preventDefault();
		event.dataTransfer.dropEffect = 'move';
		dragOverStatus = status;
	}

	function handleDrop(event: DragEvent, status: KanbanStatus) {
		const cardId = event.dataTransfer?.getData(KANBAN_CARD_DRAG_TYPE);
		dragOverStatus = null;
		if (!cardId) return;
		event.preventDefault();
		kanbanStore.moveCard(cardId, status);
	}

	// Keep store selection synchronized with `/app/cockpit/kanban/[project]` route param.
	$effect(() => {
		const id = routeProjectId;
		if (!hydrated || !id) return;
		untrack(() => {
			if (kanbanStore.activeProjectId !== id) {
				kanbanStore.selectProject(id);
			}
		});
	});

	onMount(async () => {
		await kanbanStore.hydrate(routeProjectId || undefined);
		hydrated = true;
	});
</script>

<div class="relative flex h-full min-h-0 flex-col overflow-hidden bg-background">
	{#if activeProject}
		<!-- Active Project Board Toolbar (borderless, matching Myaaw's top header) -->
		<div class="flex min-h-14 shrink-0 flex-wrap items-center gap-2 px-3 py-2.5 sm:px-4 lg:px-6">
			<div class="flex min-w-0 items-center gap-1.5 pl-9 md:pl-0">
				<a
					href="/app/cockpit/kanban"
					aria-label={t('myaaw.kanban.back_to_projects')}
					title={t('myaaw.kanban.back_to_projects')}
					class="inline-flex h-8 items-center gap-1 rounded-md px-2 text-xs font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
				>
					<ArrowLeft class="size-3.5 shrink-0" />
					<span class="hidden sm:inline">{t('myaaw.kanban.projects_heading')}</span>
				</a>
				<span class="text-border" aria-hidden="true">/</span>
				<span
					class={['size-2 shrink-0 rounded-full', colorDots[activeProject.color] ?? 'bg-primary']}
				></span>
				<h1
					class="max-w-40 truncate text-base font-bold tracking-tight text-foreground sm:max-w-64 sm:text-lg"
				>
					{activeProject.name}
				</h1>
				<span
					class="rounded-full bg-muted px-2 py-0.5 text-[11px] font-medium text-muted-foreground tabular-nums"
				>
					{filteredCards.length}
				</span>
			</div>

			{#if kanbanStore.assigneeFilter}
				<button
					type="button"
					class="inline-flex h-7 items-center gap-1 rounded-full border border-primary/30 bg-primary/10 px-2.5 text-[11px] font-medium text-primary hover:bg-primary/15"
					onclick={() => kanbanStore.clearAssigneeFilter()}
				>
					<span>{resolveActor(kanbanStore.assigneeFilter).name}</span>
					<X class="size-3" />
				</button>
			{/if}

			<div class="relative order-last w-full sm:order-none sm:ml-auto sm:w-52">
				<Search
					class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
				/>
				<input
					type="search"
					class="h-8 w-full rounded-md border bg-background pr-2.5 pl-8 text-xs outline-none focus:ring-2 focus:ring-primary/30"
					placeholder={t('myaaw.kanban.search_placeholder')}
					value={kanbanStore.search}
					oninput={(event) => kanbanStore.setSearch(event.currentTarget.value)}
				/>
			</div>

			<div class="ml-auto flex items-center gap-1.5 sm:ml-0 sm:gap-2">
				<button
					type="button"
					class={[
						'inline-flex h-8 items-center gap-1.5 rounded-md border px-2.5 text-xs font-medium transition-colors',
						kanbanStore.showOutcomes
							? 'border-primary/40 bg-primary/10 text-primary'
							: 'bg-card text-muted-foreground hover:bg-muted hover:text-foreground'
					]}
					onclick={() => kanbanStore.toggleOutcomes()}
				>
					<Archive class="size-3.5 shrink-0" />
					<span class="hidden sm:inline">{t('myaaw.kanban.outcomes_toggle')}</span>
					<span class="tabular-nums">({outcomesCount})</span>
				</button>

				<button
					type="button"
					class="inline-flex h-8 items-center gap-1.5 rounded-md bg-primary px-2.5 text-xs font-medium text-primary-foreground shadow-xs transition-opacity hover:opacity-90 sm:px-3"
					onclick={() => openCreateCard('todo')}
				>
					<Plus class="size-3.5 shrink-0" />
					<span>{t('myaaw.kanban.new_card')}</span>
				</button>
			</div>
		</div>

		{#if projectApprovals.length > 0}
			<div
				class="mx-3 mb-1 flex shrink-0 flex-wrap items-center gap-2 rounded-xl border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-800 sm:mx-4 lg:mx-6 dark:text-amber-300"
				role="alert"
			>
				<span class="inline-flex items-center gap-1.5 font-semibold">
					<ShieldAlert class="size-4 shrink-0" />
					{t('myaaw.kanban.pending_approvals_banner', { count: projectApprovals.length })}
				</span>
				<div class="flex flex-wrap items-center gap-1.5">
					{#each projectApprovals as item (item.approval.approval_id)}
						<button
							type="button"
							class="inline-flex items-center gap-1.5 rounded-full border border-amber-500/40 bg-background/80 px-2.5 py-0.5 text-[11px] font-medium text-foreground transition-colors hover:bg-background"
							onclick={() => kanbanStore.selectCard(item.card.id)}
						>
							<span class="font-mono font-semibold text-amber-700 dark:text-amber-300">
								{item.card.id}
							</span>
							<span>@{item.approval.agent}</span>
							<span class="font-mono text-muted-foreground">{item.approval.tool_name}</span>
						</button>
					{/each}
				</div>
			</div>
		{/if}

		<!-- Columns board -->
		<div class="min-h-0 flex-1 overflow-x-auto overflow-y-hidden p-3 md:p-4">
			<div class="flex h-full min-h-0 items-stretch gap-3">
				{#each visibleColumns as status (status)}
					{@const colCards = cardsInColumn(status)}
					{@const isDropTarget = dragOverStatus === status}
					<section
						data-kanban-column={status}
						aria-label={t(`myaaw.kanban.status_${status}`)}
						class={[
							'flex h-full w-80 shrink-0 flex-col rounded-xl border bg-muted/30 transition-colors',
							isDropTarget
								? 'border-primary bg-primary/5 ring-2 ring-primary/30'
								: 'border-border/70'
						]}
						ondragover={(event) => handleDragOver(event, status)}
						ondragleave={() => {
							if (dragOverStatus === status) dragOverStatus = null;
						}}
						ondrop={(event) => handleDrop(event, status)}
					>
						<!-- Column header -->
						<div class="flex shrink-0 items-center justify-between gap-2 px-3 py-2.5">
							<div class="flex min-w-0 items-center gap-2">
								<span class={['size-2 shrink-0 rounded-full', statusDotClass(status)]}></span>
								<h2 class="truncate text-xs font-semibold text-foreground">
									{t(`myaaw.kanban.status_${status}`)}
								</h2>
								<span
									class="rounded-full bg-background/80 px-1.5 py-0.5 text-[10px] font-semibold text-muted-foreground tabular-nums"
								>
									{colCards.length}
								</span>
							</div>
							<button
								type="button"
								aria-label={`${t('myaaw.kanban.new_card')}: ${t(`myaaw.kanban.status_${status}`)}`}
								class="grid size-6 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-background hover:text-foreground"
								onclick={() => openCreateCard(status)}
							>
								<Plus class="size-3.5" />
							</button>
						</div>

						<!-- Column cards -->
						<div class="min-h-0 flex-1 space-y-2 overflow-y-auto px-2.5 pb-3">
							{#each colCards as card (card.id)}
								<KanbanCardItem {card} />
							{:else}
								<div
									class="rounded-lg border border-dashed border-border/70 px-3 py-6 text-center text-[11px] text-muted-foreground"
								>
									{t('myaaw.kanban.empty_column')}
								</div>
							{/each}
						</div>
					</section>
				{/each}
			</div>
		</div>
	{:else}
		<!-- Project not found fallback -->
		<div class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
			<span class="grid size-12 place-items-center rounded-full bg-muted text-muted-foreground">
				<FolderKanban class="size-5" />
			</span>
			<p class="text-sm font-medium text-foreground">{t('myaaw.kanban.project_not_found')}</p>
			<a
				href="/app/cockpit/kanban"
				class="inline-flex h-8 items-center gap-1.5 rounded-md bg-primary px-3 text-xs font-medium text-primary-foreground hover:opacity-90"
			>
				<ArrowLeft class="size-3.5" />
				{t('myaaw.kanban.back_to_projects')}
			</a>
		</div>
	{/if}
</div>

<KanbanInspector />

<KanbanCreateDialog
	bind:open={createCardOpen}
	defaultStatus={createDefaultStatus}
	onClose={() => (createCardOpen = false)}
/>
