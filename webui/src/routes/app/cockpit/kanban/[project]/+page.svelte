<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { browser } from '$app/environment';
	import { page } from '$app/state';
	import {
		Archive,
		ArrowLeft,
		Columns3,
		FolderKanban,
		Loader2,
		Maximize2,
		Minimize2,
		Plus,
		Search,
		ShieldAlert,
		Table2,
		X
	} from 'lucide-svelte';
	import { infiniteScroll } from '$lib/actions/infiniteScroll';
	import KanbanCardItem from '$lib/components/kanban/KanbanCardItem.svelte';
	import KanbanCreateDialog from '$lib/components/kanban/KanbanCreateDialog.svelte';
	import KanbanInspector from '$lib/components/kanban/KanbanInspector.svelte';
	import KanbanProjectSkeleton from '$lib/components/kanban/KanbanProjectSkeleton.svelte';
	import KanbanTableView from '$lib/components/kanban/KanbanTableView.svelte';
	import { resolveActor } from '$lib/components/kanban/actors';
	import { PRIORITY_ORDER } from '$lib/components/kanban/priority';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import {
		CORE_KANBAN_STATUSES,
		KANBAN_CARD_DRAG_TYPE,
		OUTCOME_KANBAN_STATUSES,
		kanbanStore,
		type KanbanStatus
	} from '$lib/stores/kanban.svelte';

	const { t } = useTranslation();

	const VIEW_MODE_STORAGE_KEY = 'myaaw_kanban_view_mode';

	function readInitialViewMode(): 'board' | 'table' {
		if (!browser) return 'board';
		return localStorage.getItem(VIEW_MODE_STORAGE_KEY) === 'table' ? 'table' : 'board';
	}

	const initialViewMode = readInitialViewMode();
	let viewMode = $state<'board' | 'table'>(initialViewMode);
	let createCardOpen = $state(false);
	let createDefaultStatus = $state<KanbanStatus>('todo');
	let dragOverStatus = $state<KanbanStatus | null>(null);
	let hydrated = $state(false);
	let searchInput = $state(kanbanStore.search);
	let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null;
	/** Per-column manual collapse overrides; undefined follows auto-minimize when empty. */
	let columnOverrides = $state<Partial<Record<KanbanStatus, boolean>>>({});
	let lastProjectId = '';
	let lastQuerySignature = '';

	kanbanStore.setActiveViewMode(initialViewMode);

	function setViewMode(next: 'board' | 'table') {
		viewMode = next;
		kanbanStore.setActiveViewMode(next);
		if (browser) {
			localStorage.setItem(VIEW_MODE_STORAGE_KEY, next);
		}
	}

	function handleSearchInput(value: string) {
		searchInput = value;
		if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
		if (value.trim() === '') {
			kanbanStore.setSearch('');
			return;
		}
		searchDebounceTimer = setTimeout(() => {
			searchDebounceTimer = null;
			kanbanStore.setSearch(value);
		}, 220);
	}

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
	const isBoardReady = $derived(kanbanStore.isBoardLoaded(routeProjectId));
	const isProjectLoading = $derived(
		!hydrated ||
			!kanbanStore.loaded ||
			(!activeProject && kanbanStore.isBoardLoading(routeProjectId))
	);
	const isBoardPending = $derived(Boolean(activeProject) && !isBoardReady);

	const visibleColumns = $derived<KanbanStatus[]>(
		kanbanStore.statusFilter
			? [kanbanStore.statusFilter]
			: kanbanStore.showOutcomes
				? [...CORE_KANBAN_STATUSES, ...OUTCOME_KANBAN_STATUSES]
				: CORE_KANBAN_STATUSES
	);

	const projectCards = $derived(kanbanStore.cardsForProject(routeProjectId));
	const projectApprovals = $derived(kanbanStore.pendingApprovalsForProject(routeProjectId));
	const serverBacked = $derived(kanbanStore.isServerBacked(routeProjectId));
	const serverFacets = $derived(kanbanStore.facetsForProject(routeProjectId));
	const serverPagination = $derived(kanbanStore.paginationForProject(routeProjectId));

	const outcomesCount = $derived.by(() => {
		if (serverBacked && serverFacets) {
			return (serverFacets.statusCounts.failed ?? 0) + (serverFacets.statusCounts.cancelled ?? 0);
		}
		if (isBoardReady) {
			return projectCards.filter((card) => card.status === 'failed' || card.status === 'cancelled')
				.length;
		}
		return (activeProject?.cardCounts.failed ?? 0) + (activeProject?.cardCounts.cancelled ?? 0);
	});

	/** Cards filtered by search & assignee (used as base for client fallback when not server-backed). */
	const baseCards = $derived.by(() => {
		if (serverBacked) return projectCards;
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
					card.priority,
					resolveActor(card.assignee).name
				]
					.join(' ')
					.toLowerCase();
				if (!haystack.includes(q)) return false;
			}
			return true;
		});
	});

	const filteredCards = $derived.by(() => {
		const status = kanbanStore.statusFilter;
		const priority = kanbanStore.priorityFilter;
		return baseCards.filter((card) => {
			if (status && card.status !== status) return false;
			if (priority && card.priority !== priority) return false;
			return true;
		});
	});

	const headerTotalCount = $derived.by(() => {
		if (!isBoardReady) return activeProject?.totalCards ?? 0;
		if (serverBacked && serverFacets) {
			if (kanbanStore.statusFilter) {
				return serverFacets.statusCounts[kanbanStore.statusFilter] ?? 0;
			}
			return Object.values(serverFacets.statusCounts).reduce((sum, n) => sum + n, 0);
		}
		if (serverBacked && serverPagination) return serverPagination.total;
		return filteredCards.length;
	});

	function columnTotalCount(status: KanbanStatus, loadedCount: number): number {
		if (serverBacked && serverFacets) {
			return Math.max(loadedCount, serverFacets.statusCounts[status] ?? 0);
		}
		return loadedCount;
	}

	function cardsInColumn(status: KanbanStatus) {
		const list = filteredCards.filter((card) => card.status === status);
		if (status === 'done' || status === 'failed' || status === 'cancelled') {
			return list;
		}
		return [...list].sort((a, b) => {
			const rankDiff = (PRIORITY_ORDER[a.priority] ?? 2) - (PRIORITY_ORDER[b.priority] ?? 2);
			if (rankDiff !== 0) return rankDiff;
			return (b.updatedAt || '').localeCompare(a.updatedAt || '');
		});
	}

	function isColumnCollapsed(status: KanbanStatus, count: number): boolean {
		if (kanbanStore.statusFilter === status) return false;
		const override = columnOverrides[status];
		if (override !== undefined) return override;
		return count === 0;
	}

	function toggleColumnCollapsed(status: KanbanStatus, count: number) {
		const nextCollapsed = !isColumnCollapsed(status, count);
		const autoCollapsed = count === 0;
		const next = { ...columnOverrides };
		if (nextCollapsed === autoCollapsed) {
			delete next[status];
		} else {
			next[status] = nextCollapsed;
		}
		columnOverrides = next;
	}

	function columnLiveSummary(cards: typeof filteredCards) {
		let runningCount = 0;
		let approvalCount = 0;
		for (const card of cards) {
			const rs = kanbanStore.runStateOf(card.id);
			if (rs?.running) runningCount += 1;
			approvalCount += rs?.pending_approvals?.length ?? 0;
		}
		return { runningCount, approvalCount };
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
		if (columnOverrides[status] === true) {
			const next = { ...columnOverrides };
			delete next[status];
			columnOverrides = next;
		}
		kanbanStore.moveCard(cardId, status);
	}

	function currentQuerySignature(id: string): string {
		const mode = viewMode;
		const base = [
			id,
			mode,
			kanbanStore.search.trim(),
			kanbanStore.statusFilter ?? '',
			kanbanStore.priorityFilter ?? '',
			kanbanStore.assigneeFilter ?? '',
			kanbanStore.showOutcomes ? '1' : '0'
		];
		if (mode === 'table') {
			base.push(
				String(kanbanStore.tablePage),
				String(kanbanStore.tablePageSize),
				kanbanStore.tableSortKey,
				kanbanStore.tableSortDir
			);
		}
		return base.join('|');
	}

	// Keep store selection synchronized with `/app/cockpit/kanban/[project]` route param.
	$effect(() => {
		const id = routeProjectId;
		if (!id) return;
		untrack(() => {
			if (lastProjectId && lastProjectId !== id) {
				columnOverrides = {};
				searchInput = '';
			}
			lastProjectId = id;
			if (hydrated && kanbanStore.activeProjectId !== id) {
				kanbanStore.selectProject(id, { mode: viewMode });
				lastQuerySignature = currentQuerySignature(id);
			}
		});
	});

	// Server-backed query sync for filters, search, sort, pagination, and Board/Table switch.
	$effect(() => {
		const id = routeProjectId;
		const sig = currentQuerySignature(id);
		if (!hydrated || !id) return;
		if (sig === lastQuerySignature) return;
		lastQuerySignature = sig;
		untrack(() => {
			void kanbanStore.fetchProjectBoard(id, { mode: viewMode });
		});
	});

	onMount(() => {
		let cancelled = false;
		void (async () => {
			kanbanStore.setActiveViewMode(viewMode);
			const id = routeProjectId || undefined;
			if (id) {
				lastQuerySignature = currentQuerySignature(id);
			}
			await kanbanStore.hydrate(id, { mode: viewMode });
			if (!cancelled) {
				hydrated = true;
			}
		})();
		return () => {
			cancelled = true;
			if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
		};
	});
</script>

<svelte:head>
	{#if activeProject?.name}
		<title>Myaaw | {activeProject.name}</title>
	{/if}
</svelte:head>

<div class="relative flex h-full min-h-0 flex-col overflow-hidden">
	{#if activeProject}
		<!-- Active Project Board Toolbar (iOS 26 Liquid Glass row on mobile, frosted pill bar on desktop) -->
		<div
			class="flex min-h-14 shrink-0 flex-wrap items-center gap-x-1.5 gap-y-2 px-3 pt-[calc(var(--safe-top)+(var(--mobile-header-h)-2.5rem)/2)] pb-2 min-[390px]:gap-2 sm:px-4 md:min-h-16 md:py-2.5 lg:px-6"
		>
			<div class="flex min-w-0 flex-1 items-center pl-11.5 min-[390px]:pl-12 sm:flex-none md:pl-0">
				<div
					class="mobile-glass-control inline-flex h-10 max-w-full items-center gap-1 rounded-full px-2.5 min-[390px]:gap-1.5 min-[390px]:px-3 md:h-11 md:border md:border-border/75 md:bg-card/85 md:pr-3.5 md:pl-1.5 md:shadow-sm md:backdrop-blur-md terminal:rounded-none md:frost-card"
				>
					<a
						href="/app/cockpit/kanban"
						aria-label={t('myaaw.kanban.back_to_projects')}
						title={t('myaaw.kanban.back_to_projects')}
						class="hidden h-8 shrink-0 items-center gap-1 rounded-full px-2.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-muted/80 hover:text-foreground md:inline-flex"
					>
						<ArrowLeft class="size-3.5 shrink-0" />
						<span>{t('myaaw.kanban.projects_heading')}</span>
					</a>
					<span class="hidden text-border md:inline" aria-hidden="true">/</span>
					<span
						class={['size-2 shrink-0 rounded-full', colorDots[activeProject.color] ?? 'bg-primary']}
					></span>
					<h1
						class="min-w-0 truncate text-[13px] font-semibold tracking-tight text-foreground min-[390px]:text-sm sm:max-w-60"
					>
						{activeProject.name}
					</h1>
					<span
						class="shrink-0 rounded-full bg-muted/80 px-1.5 py-0.5 text-[11px] font-medium text-muted-foreground tabular-nums md:px-2"
					>
						{headerTotalCount}
					</span>
				</div>
			</div>

			{#if kanbanStore.assigneeFilter}
				<button
					type="button"
					class="order-3 inline-flex h-8 items-center gap-1 rounded-full border border-primary/30 bg-primary/10 px-3 text-[11px] font-medium text-primary backdrop-blur-md hover:bg-primary/15 sm:order-none"
					onclick={() => kanbanStore.clearAssigneeFilter()}
				>
					<span>{resolveActor(kanbanStore.assigneeFilter).name}</span>
					<X class="size-3" />
				</button>
			{/if}

			{#if viewMode === 'board' && kanbanStore.statusFilter}
				<button
					type="button"
					data-kanban-active-status-chip
					class="order-3 inline-flex h-8 items-center gap-1.5 rounded-full border border-primary/30 bg-primary/10 px-3 text-[11px] font-medium text-primary backdrop-blur-md hover:bg-primary/15 sm:order-none"
					onclick={() => kanbanStore.clearStatusFilter()}
				>
					<span class={['size-1.5 rounded-full', statusDotClass(kanbanStore.statusFilter)]}></span>
					<span>{t(`myaaw.kanban.status_${kanbanStore.statusFilter}`)}</span>
					<X class="size-3" />
				</button>
			{/if}

			{#if viewMode === 'board' && kanbanStore.priorityFilter}
				<button
					type="button"
					data-kanban-active-priority-chip
					class="order-3 inline-flex h-8 items-center gap-1 rounded-full border border-primary/30 bg-primary/10 px-3 text-[11px] font-medium text-primary backdrop-blur-md hover:bg-primary/15 sm:order-none"
					onclick={() => kanbanStore.clearPriorityFilter()}
				>
					<span>{t(`myaaw.kanban.priority_${kanbanStore.priorityFilter}`)}</span>
					<X class="size-3" />
				</button>
			{/if}

			<div class="relative order-2 w-full sm:order-none sm:ml-auto sm:w-56">
				<Search
					class="pointer-events-none absolute top-1/2 left-3.5 z-10 size-3.5 -translate-y-1/2 text-muted-foreground"
				/>
				<input
					type="search"
					class="h-10 w-full rounded-full border border-border/75 bg-card/85 pr-4 pl-9 text-base shadow-sm backdrop-blur-md outline-none transition-colors focus:border-ring focus:ring-2 focus:ring-ring/30 terminal:rounded-none md:h-11 md:text-[13px] frost-card"
					placeholder={t('myaaw.kanban.search_placeholder')}
					value={searchInput}
					oninput={(event) => handleSearchInput(event.currentTarget.value)}
				/>
			</div>

			<div class="flex shrink-0 items-center gap-1 min-[390px]:gap-1.5 sm:gap-2">
				<div
					class="mobile-glass-control inline-flex h-10 items-center rounded-full p-1 md:h-11 md:border md:border-border/75 md:bg-card/85 md:shadow-sm md:backdrop-blur-md terminal:rounded-none md:frost-card"
					role="group"
					aria-label={t('myaaw.kanban.view_mode_label')}
				>
					<button
						type="button"
						data-kanban-view-mode="board"
						aria-pressed={viewMode === 'board'}
						aria-label={t('myaaw.kanban.view_board')}
						title={t('myaaw.kanban.view_board')}
						class={[
							'inline-flex h-full items-center gap-1.5 rounded-full px-1.5 text-xs font-medium transition-colors terminal:rounded-none min-[390px]:px-2 md:px-2.5',
							viewMode === 'board'
								? 'bg-muted text-foreground shadow-xs'
								: 'text-muted-foreground hover:text-foreground'
						]}
						onclick={() => setViewMode('board')}
					>
						<Columns3 class="size-3.5 shrink-0" />
						<span class="hidden lg:inline">{t('myaaw.kanban.view_board')}</span>
					</button>
					<button
						type="button"
						data-kanban-view-mode="table"
						aria-pressed={viewMode === 'table'}
						aria-label={t('myaaw.kanban.view_table')}
						title={t('myaaw.kanban.view_table')}
						class={[
							'inline-flex h-full items-center gap-1.5 rounded-full px-1.5 text-xs font-medium transition-colors terminal:rounded-none min-[390px]:px-2 md:px-2.5',
							viewMode === 'table'
								? 'bg-muted text-foreground shadow-xs'
								: 'text-muted-foreground hover:text-foreground'
						]}
						onclick={() => setViewMode('table')}
					>
						<Table2 class="size-3.5 shrink-0" />
						<span class="hidden lg:inline">{t('myaaw.kanban.view_table')}</span>
					</button>
				</div>

				<button
					type="button"
					class={[
						'mobile-press inline-flex h-10 items-center gap-0.5 rounded-full border px-2 text-[11px] font-medium shadow-sm backdrop-blur-md transition-colors terminal:rounded-none min-[390px]:gap-1 min-[390px]:px-2.5 min-[390px]:text-xs md:h-11 md:gap-1.5 md:px-3.5',
						kanbanStore.showOutcomes
							? 'border-primary/40 bg-primary/15 text-primary'
							: 'mobile-glass-control text-muted-foreground hover:text-foreground md:border-border/75 md:bg-card/85 md:hover:bg-card/95 md:frost-card'
					]}
					onclick={() => kanbanStore.toggleOutcomes()}
				>
					<Archive class="size-3.5 shrink-0" />
					<span class="hidden xl:inline">{t('myaaw.kanban.outcomes_toggle')}</span>
					<span class="tabular-nums">({outcomesCount})</span>
				</button>

				<button
					type="button"
					class="mobile-press inline-flex size-10 shrink-0 items-center justify-center gap-2 rounded-full bg-primary text-[13px] font-medium text-primary-foreground shadow-sm transition-opacity hover:opacity-90 focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none terminal:rounded-none sm:w-auto sm:px-4 md:h-11"
					onclick={() => openCreateCard('todo')}
					aria-label={t('myaaw.kanban.new_card')}
					title={t('myaaw.kanban.new_card')}
				>
					<Plus class="size-4 shrink-0 sm:size-3.5" />
					<span class="hidden sm:inline">{t('myaaw.kanban.new_card')}</span>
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

		{#if isBoardPending}
			<KanbanProjectSkeleton mode={viewMode} withToolbar={false} />
		{:else if viewMode === 'table'}
			{#key activeProject.id}
				<KanbanTableView
					projectId={activeProject.id}
					cards={baseCards}
					showOutcomes={kanbanStore.showOutcomes}
					onCreateCard={openCreateCard}
				/>
			{/key}
		{:else}
			<!-- Columns board -->
			<div class="min-h-0 flex-1 overflow-x-auto overflow-y-hidden p-3 md:p-4">
				<div class="flex h-full min-h-0 items-stretch gap-3">
					{#each visibleColumns as status (status)}
						{@const colCards = cardsInColumn(status)}
						{@const colTotal = columnTotalCount(status, colCards.length)}
						{@const remainingInCol = Math.max(0, colTotal - colCards.length)}
						{@const loadingMoreCol = kanbanStore.isLoadingColumnMore(activeProject.id, status)}
						{@const isDropTarget = dragOverStatus === status}
						{@const collapsed = isColumnCollapsed(status, colTotal)}
						{@const live = collapsed ? columnLiveSummary(colCards) : null}
						<section
							data-kanban-column={status}
							data-kanban-column-collapsed={collapsed ? 'true' : 'false'}
							aria-label={t(`myaaw.kanban.status_${status}`)}
							class={[
								'flex h-full shrink-0 flex-col rounded-xl border bg-muted/30 transition-[width,background-color,border-color] duration-150',
								collapsed ? (isDropTarget ? 'w-14' : 'w-12') : 'w-72 sm:w-80',
								isDropTarget
									? 'border-primary bg-primary/10 ring-2 ring-primary/30'
									: collapsed
										? 'border-border/70 hover:bg-muted/50'
										: 'border-border/70'
							]}
							ondragover={(event) => handleDragOver(event, status)}
							ondragleave={() => {
								if (dragOverStatus === status) dragOverStatus = null;
							}}
							ondrop={(event) => handleDrop(event, status)}
						>
							{#if collapsed}
								<!-- Minimized vertical rail -->
								<button
									type="button"
									aria-expanded="false"
									aria-label={`${t('myaaw.kanban.expand_column')}: ${t(`myaaw.kanban.status_${status}`)}`}
									title={t('myaaw.kanban.expand_column')}
									class="flex min-h-0 w-full flex-1 flex-col items-center gap-2.5 px-1.5 pt-3 pb-2 text-muted-foreground transition-colors hover:text-foreground"
									onclick={() => toggleColumnCollapsed(status, colTotal)}
								>
									<span class={['size-2 shrink-0 rounded-full', statusDotClass(status)]}></span>
									<span
										class="rounded-full bg-background/80 px-1.5 py-0.5 text-[10px] font-semibold text-muted-foreground tabular-nums"
									>
										{colTotal}
									</span>
									{#if live && live.approvalCount > 0}
										<ShieldAlert
											class="size-3.5 shrink-0 text-amber-600 dark:text-amber-400"
											aria-label={t('myaaw.kanban.needs_approval')}
										/>
									{:else if live && live.runningCount > 0}
										<span
											class="size-2 shrink-0 animate-pulse rounded-full bg-blue-500"
											aria-label={t('myaaw.kanban.agent_running')}
										></span>
									{/if}
									<span
										class="min-h-0 flex-1 overflow-hidden text-xs font-semibold tracking-tight text-ellipsis whitespace-nowrap select-none [writing-mode:vertical-rl]"
									>
										{t(`myaaw.kanban.status_${status}`)}
									</span>
									<Maximize2 class="size-3 shrink-0 opacity-65" />
								</button>
								<div class="flex shrink-0 justify-center pb-2">
									<button
										type="button"
										aria-label={`${t('myaaw.kanban.new_card')}: ${t(`myaaw.kanban.status_${status}`)}`}
										title={`${t('myaaw.kanban.new_card')}: ${t(`myaaw.kanban.status_${status}`)}`}
										class="grid size-7 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-background hover:text-foreground"
										onclick={() => openCreateCard(status)}
									>
										<Plus class="size-3.5" />
									</button>
								</div>
							{:else}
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
											{colTotal}
										</span>
									</div>
									<div class="flex shrink-0 items-center gap-0.5">
										<button
											type="button"
											aria-expanded="true"
											aria-label={`${t('myaaw.kanban.collapse_column')}: ${t(`myaaw.kanban.status_${status}`)}`}
											title={t('myaaw.kanban.collapse_column')}
											class="grid size-6 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-background hover:text-foreground"
											onclick={() => toggleColumnCollapsed(status, colTotal)}
										>
											<Minimize2 class="size-3.5" />
										</button>
										<button
											type="button"
											aria-label={`${t('myaaw.kanban.new_card')}: ${t(`myaaw.kanban.status_${status}`)}`}
											title={`${t('myaaw.kanban.new_card')}: ${t(`myaaw.kanban.status_${status}`)}`}
											class="grid size-6 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-background hover:text-foreground"
											onclick={() => openCreateCard(status)}
										>
											<Plus class="size-3.5" />
										</button>
									</div>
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
									{#if remainingInCol > 0}
										<div
											use:infiniteScroll={{
												useScrollParent: true,
												rootMargin: '140px',
												onIntersect: () => {
													if (!loadingMoreCol) {
														void kanbanStore.loadMoreColumn(activeProject.id, status);
													}
												}
											}}
											class="pt-1"
										>
											<button
												type="button"
												data-kanban-column-load-more={status}
												disabled={loadingMoreCol}
												class="flex w-full items-center justify-center gap-1.5 rounded-lg border border-dashed border-border/80 bg-background/60 px-3 py-2 text-[11px] font-medium text-muted-foreground transition-colors hover:bg-background hover:text-foreground disabled:opacity-60"
												onclick={() => void kanbanStore.loadMoreColumn(activeProject.id, status)}
											>
												{#if loadingMoreCol}
													<Loader2 class="size-3 animate-spin" />
												{/if}
												<span>
													{t('myaaw.kanban.load_more_cards', { count: remainingInCol })}
												</span>
											</button>
										</div>
									{/if}
								</div>
							{/if}
						</section>
					{/each}
				</div>
			</div>
		{/if}
	{:else if isProjectLoading}
		<KanbanProjectSkeleton mode={viewMode} withToolbar />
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
