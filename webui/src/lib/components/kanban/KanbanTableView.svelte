<script lang="ts">
	import EmptyMascot from '$lib/components/common/EmptyMascot.svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import { browser } from '$app/environment';
	import {
		AlertTriangle,
		ArrowDown,
		ArrowUp,
		ArrowUpDown,
		Check,
		ChevronDown,
		ChevronLeft,
		ChevronRight,
		ChevronUp,
		ChevronsUp,
		Clock,
		CornerDownRight,
		GitBranch,
		Layers,
		Loader2,
		Minus,
		Paperclip,
		Plus,
		ShieldAlert,
		WifiOff
	} from 'lucide-svelte';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import TeamsAvatar from '$lib/components/teams/TeamsAvatar.svelte';
	import { listActors, resolveActor } from './actors';
	import { PRIORITY_ORDER, priorityBadgeClass, priorityIconClass } from './priority';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import {
		ALL_KANBAN_PRIORITIES,
		ALL_KANBAN_STATUSES,
		CORE_KANBAN_STATUSES,
		OUTCOME_KANBAN_STATUSES,
		kanbanStore,
		type KanbanCard,
		type KanbanPriority,
		type KanbanSortDir,
		type KanbanSortKey,
		type KanbanStatus
	} from '$lib/stores/kanban.svelte';
	import { formatFullDateTime, formatShortDateTime } from '$lib/utils/format';

	type SortKey = KanbanSortKey;
	type GroupBy = 'none' | 'status' | 'priority' | 'assignee';

	interface Props {
		projectId: string;
		cards: KanbanCard[];
		showOutcomes?: boolean;
		onCreateCard: (status?: KanbanStatus) => void;
	}

	let { projectId, cards, showOutcomes = false, onCreateCard }: Props = $props();
	const { t } = useTranslation();

	const GROUP_STORAGE_KEY = 'myaaw_kanban_table_group_by';
	const PAGE_SIZE_OPTIONS = [25, 50, 100] as const;
	const STATUS_ORDER: Record<KanbanStatus, number> = {
		backlog: 0,
		todo: 1,
		in_progress: 2,
		blocked: 3,
		review: 4,
		done: 5,
		failed: 6,
		cancelled: 7
	};

	function readInitialGroupBy(): GroupBy {
		if (!browser) return 'none';
		const raw = localStorage.getItem(GROUP_STORAGE_KEY);
		if (raw === 'status' || raw === 'priority' || raw === 'assignee' || raw === 'none') {
			return raw;
		}
		return 'none';
	}

	let groupBy = $state<GroupBy>(readInitialGroupBy());
	let collapsedGroups = $state<Record<string, boolean>>({});
	let openInlineMenu = $state<{
		cardId: string;
		kind: 'status' | 'priority' | 'assignee';
	} | null>(null);

	const isDesktop = new MediaQuery('(min-width: 1024px)', true);

	function isMenuOpen(cardId: string, kind: 'status' | 'priority' | 'assignee'): boolean {
		return openInlineMenu?.cardId === cardId && openInlineMenu?.kind === kind;
	}

	function closeMenu(cardId: string, kind: 'status' | 'priority' | 'assignee') {
		if (openInlineMenu?.cardId === cardId && openInlineMenu?.kind === kind) {
			openInlineMenu = null;
		}
	}

	const assignees = $derived(listActors(false));
	const activeStatusFilter = $derived(kanbanStore.statusFilter);
	const activePriorityFilter = $derived(kanbanStore.priorityFilter);
	const sortKey = $derived(kanbanStore.tableSortKey);
	const sortDir = $derived(kanbanStore.tableSortDir);
	const page = $derived(kanbanStore.tablePage);
	const pageSize = $derived(kanbanStore.tablePageSize);
	const serverBacked = $derived(kanbanStore.isServerBacked(projectId));
	const serverFacets = $derived(kanbanStore.facetsForProject(projectId));
	const serverPagination = $derived(kanbanStore.paginationForProject(projectId));
	const queryLoading = $derived(kanbanStore.isBoardQueryLoading(projectId));

	const statusCounts = $derived.by(() => {
		if (serverBacked && serverFacets) {
			return serverFacets.statusCounts as Partial<Record<KanbanStatus, number>>;
		}
		const counts: Partial<Record<KanbanStatus, number>> = {};
		for (const c of cards) {
			if (activePriorityFilter && c.priority !== activePriorityFilter) continue;
			counts[c.status] = (counts[c.status] ?? 0) + 1;
		}
		return counts;
	});
	const priorityCounts = $derived.by(() => {
		if (serverBacked && serverFacets) {
			return serverFacets.priorityCounts as Partial<Record<KanbanPriority, number>>;
		}
		const counts: Partial<Record<KanbanPriority, number>> = {};
		for (const c of cards) {
			if (activeStatusFilter && c.status !== activeStatusFilter) continue;
			counts[c.priority] = (counts[c.priority] ?? 0) + 1;
		}
		return counts;
	});
	const visibleTableCards = $derived.by(() => {
		return cards.filter((c) => {
			if (activePriorityFilter && c.priority !== activePriorityFilter) return false;
			if (activeStatusFilter) return c.status === activeStatusFilter;
			return showOutcomes || CORE_KANBAN_STATUSES.includes(c.status);
		});
	});

	function setGroupBy(next: GroupBy) {
		groupBy = next;
		collapsedGroups = {};
		if (browser) {
			localStorage.setItem(GROUP_STORAGE_KEY, next);
		}
	}

	function toggleSort(key: SortKey) {
		if (sortKey === key) {
			const nextDir: KanbanSortDir = sortDir === 'asc' ? 'desc' : 'asc';
			kanbanStore.setTableSort(key, nextDir);
			return;
		}
		// Dates and IDs naturally default to newest-first; text/ranks default ascending.
		const defaultDir: KanbanSortDir =
			key === 'createdAt' || key === 'updatedAt' || key === 'seq' ? 'desc' : 'asc';
		kanbanStore.setTableSort(key, defaultDir);
	}

	function toggleGroup(key: string) {
		collapsedGroups = { ...collapsedGroups, [key]: !collapsedGroups[key] };
	}

	function actorLabel(id: string): string {
		if (!id) return t('myaaw.kanban.unassigned');
		const actor = resolveActor(id);
		return actor.kind === 'user'
			? actor.displayName?.trim() || t('myaaw.teams.root_you')
			: actor.name;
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

	function compareCards(a: KanbanCard, b: KanbanCard): number {
		let cmp = 0;
		switch (sortKey) {
			case 'seq':
				cmp = a.seq - b.seq;
				break;
			case 'title':
				cmp = a.title.localeCompare(b.title);
				break;
			case 'status':
				cmp = (STATUS_ORDER[a.status] ?? 99) - (STATUS_ORDER[b.status] ?? 99);
				break;
			case 'priority':
				cmp = (PRIORITY_ORDER[a.priority] ?? 2) - (PRIORITY_ORDER[b.priority] ?? 2);
				break;
			case 'assignee': {
				const la = a.assignee ? actorLabel(a.assignee) : '\uffff';
				const lb = b.assignee ? actorLabel(b.assignee) : '\uffff';
				cmp = la.localeCompare(lb);
				break;
			}
			case 'createdAt':
				cmp = (a.createdAt || '').localeCompare(b.createdAt || '');
				break;
			case 'updatedAt':
				cmp = (a.updatedAt || '').localeCompare(b.updatedAt || '');
				break;
		}
		if (cmp === 0) {
			cmp = b.seq - a.seq;
			return cmp;
		}
		return sortDir === 'asc' ? cmp : -cmp;
	}

	const sortedAllCards = $derived(
		serverBacked ? visibleTableCards : [...visibleTableCards].sort(compareCards)
	);
	const totalMatching = $derived(
		serverBacked && serverPagination ? serverPagination.total : sortedAllCards.length
	);
	const totalPages = $derived(Math.max(1, Math.ceil(totalMatching / pageSize)));
	const currentPage = $derived(Math.min(page, totalPages - 1));
	const sortedCards = $derived(
		serverBacked
			? sortedAllCards
			: sortedAllCards.slice(currentPage * pageSize, (currentPage + 1) * pageSize)
	);
	const pageStart = $derived(totalMatching === 0 ? 0 : currentPage * pageSize + 1);
	const pageEnd = $derived(Math.min(totalMatching, currentPage * pageSize + sortedCards.length));

	type TableGroup = {
		key: string;
		label: string;
		kind: GroupBy;
		status?: KanbanStatus;
		priority?: KanbanPriority;
		actorId?: string;
		cards: KanbanCard[];
	};

	const groups = $derived.by<TableGroup[]>(() => {
		if (groupBy === 'none') {
			return [{ key: 'all', label: '', kind: 'none', cards: sortedCards }];
		}

		if (groupBy === 'status') {
			const bucket = new Map<KanbanStatus, KanbanCard[]>();
			for (const c of sortedCards) {
				const list = bucket.get(c.status);
				if (list) list.push(c);
				else bucket.set(c.status, [c]);
			}
			const out: TableGroup[] = [];
			for (const st of ALL_KANBAN_STATUSES) {
				const list = bucket.get(st);
				if (!list?.length) continue;
				out.push({
					key: `status:${st}`,
					label: t(`myaaw.kanban.status_${st}`),
					kind: 'status',
					status: st,
					cards: list
				});
			}
			return out;
		}

		if (groupBy === 'priority') {
			const bucket = new Map<KanbanPriority, KanbanCard[]>();
			for (const c of sortedCards) {
				const list = bucket.get(c.priority);
				if (list) list.push(c);
				else bucket.set(c.priority, [c]);
			}
			const out: TableGroup[] = [];
			for (const pr of ALL_KANBAN_PRIORITIES) {
				const list = bucket.get(pr);
				if (!list?.length) continue;
				out.push({
					key: `priority:${pr}`,
					label: t(`myaaw.kanban.priority_${pr}`),
					kind: 'priority',
					priority: pr,
					cards: list
				});
			}
			return out;
		}

		// Group by assignee.
		const bucket = new Map<string, KanbanCard[]>();
		for (const c of sortedCards) {
			const k = c.assignee || '';
			const list = bucket.get(k);
			if (list) list.push(c);
			else bucket.set(k, [c]);
		}
		const keys = [...bucket.keys()].sort((a, b) => {
			if (!a && !b) return 0;
			if (!a) return 1;
			if (!b) return -1;
			return actorLabel(a).localeCompare(actorLabel(b));
		});
		return keys.map((k) => ({
			key: `assignee:${k || 'unassigned'}`,
			label: k ? actorLabel(k) : t('myaaw.kanban.unassigned'),
			kind: 'assignee',
			actorId: k,
			cards: bucket.get(k) ?? []
		}));
	});

	function openBlockersOf(card: KanbanCard): string[] {
		if (card.openBlockedBy !== undefined) return card.openBlockedBy;
		return card.blockedBy.filter((blockerId) => {
			const blocker = kanbanStore.byId(blockerId);
			return blocker && blocker.status !== 'done';
		});
	}

	function subtaskSummaryOf(card: KanbanCard): { total: number; done: number } {
		const loaded = kanbanStore.subtasksOf(card.id);
		const total = Math.max(card.subtaskCount, loaded.length);
		const done =
			card.subtaskCount > loaded.length
				? card.doneSubtaskCount
				: loaded.filter((s) => s.status === 'done').length;
		return { total, done };
	}

	function artifactCountOf(card: KanbanCard): number {
		return Math.max(card.artifactCount, card.artifacts.length);
	}

	function liveBadgeOf(card: KanbanCard): {
		kind: 'approval' | 'running' | 'queued' | 'offline' | 'error';
		label: string;
	} | null {
		const rs = kanbanStore.runStateOf(card.id);
		if (!rs) return null;
		if (rs.pending_approvals?.length) {
			return { kind: 'approval', label: t('myaaw.kanban.needs_approval') };
		}
		if (rs.running) {
			const isReview =
				rs.trigger_type === 'origin_report' || rs.trigger_type === 'card_ready_for_review';
			return {
				kind: 'running',
				label: isReview ? t('myaaw.kanban.agent_reviewing') : t('myaaw.kanban.agent_running')
			};
		}
		if (rs.queued) return { kind: 'queued', label: t('myaaw.kanban.queued_badge') };
		if (rs.waiting_offline) {
			return { kind: 'offline', label: t('myaaw.kanban.agent_offline_badge') };
		}
		if (rs.last_error) {
			return {
				kind: 'error',
				label: rs.next_retry_at
					? t('myaaw.kanban.retrying_badge')
					: t('myaaw.kanban.run_error_badge')
			};
		}
		return null;
	}
</script>

{#snippet sortHeader(key: SortKey, label: string, extraClass?: string)}
	<th class={['px-3 py-2 text-left text-[11px] font-semibold text-muted-foreground', extraClass]}>
		<button
			type="button"
			data-kanban-sort={key}
			class="inline-flex items-center gap-1 rounded px-1 py-0.5 transition-colors hover:bg-muted hover:text-foreground"
			onclick={() => toggleSort(key)}
		>
			<span>{label}</span>
			{#if sortKey === key}
				{#if sortDir === 'asc'}
					<ArrowUp class="size-3 text-primary" />
				{:else}
					<ArrowDown class="size-3 text-primary" />
				{/if}
			{:else}
				<ArrowUpDown class="size-3 opacity-40" />
			{/if}
		</button>
	</th>
{/snippet}

{#snippet inlineStatusMenu(card: KanbanCard)}
	{@const triggerClass =
		'inline-flex h-6 max-w-full items-center gap-1.5 rounded-full border border-border/70 bg-background px-2 text-[11px] font-medium text-foreground transition-colors hover:bg-muted/70 focus-visible:ring-2 focus-visible:ring-primary/30 focus-visible:outline-none'}
	{#if isMenuOpen(card.id, 'status')}
		<DropdownMenu.Root
			open={true}
			onOpenChange={(next) => {
				if (!next) closeMenu(card.id, 'status');
			}}
		>
			<DropdownMenu.Trigger data-kanban-table-status={card.id} class={triggerClass}>
				<span class={['size-1.5 shrink-0 rounded-full', statusDotClass(card.status)]}></span>
				<span class="truncate">{t(`myaaw.kanban.status_${card.status}`)}</span>
				<ChevronDown class="size-2.5 shrink-0 text-muted-foreground" />
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="start" class="w-44">
				{#each CORE_KANBAN_STATUSES as st (st)}
					<DropdownMenu.Item
						class="flex items-center justify-between gap-2 text-xs"
						onclick={() => {
							closeMenu(card.id, 'status');
							void kanbanStore.moveCard(card.id, st);
						}}
					>
						<span class="flex items-center gap-2">
							<span class={['size-2 shrink-0 rounded-full', statusDotClass(st)]}></span>
							<span>{t(`myaaw.kanban.status_${st}`)}</span>
						</span>
						{#if card.status === st}
							<Check class="size-3.5 text-primary" />
						{/if}
					</DropdownMenu.Item>
				{/each}
				<DropdownMenu.Separator />
				{#each OUTCOME_KANBAN_STATUSES as st (st)}
					<DropdownMenu.Item
						class="flex items-center justify-between gap-2 text-xs"
						onclick={() => {
							closeMenu(card.id, 'status');
							void kanbanStore.moveCard(card.id, st);
						}}
					>
						<span class="flex items-center gap-2">
							<span class={['size-2 shrink-0 rounded-full', statusDotClass(st)]}></span>
							<span>{t(`myaaw.kanban.status_${st}`)}</span>
						</span>
						{#if card.status === st}
							<Check class="size-3.5 text-primary" />
						{/if}
					</DropdownMenu.Item>
				{/each}
			</DropdownMenu.Content>
		</DropdownMenu.Root>
	{:else}
		<button
			type="button"
			aria-haspopup="menu"
			aria-expanded="false"
			data-kanban-table-status={card.id}
			class={triggerClass}
			onclick={() => (openInlineMenu = { cardId: card.id, kind: 'status' })}
		>
			<span class={['size-1.5 shrink-0 rounded-full', statusDotClass(card.status)]}></span>
			<span class="truncate">{t(`myaaw.kanban.status_${card.status}`)}</span>
			<ChevronDown class="size-2.5 shrink-0 text-muted-foreground" />
		</button>
	{/if}
{/snippet}

{#snippet inlinePriorityMenu(card: KanbanCard)}
	{@const triggerClass = [
		'inline-flex h-6 items-center gap-1 rounded-full border px-2 text-[11px] font-medium transition-opacity hover:opacity-85 focus-visible:ring-2 focus-visible:ring-primary/30 focus-visible:outline-none',
		priorityBadgeClass(card.priority)
	]}
	{#if isMenuOpen(card.id, 'priority')}
		<DropdownMenu.Root
			open={true}
			onOpenChange={(next) => {
				if (!next) closeMenu(card.id, 'priority');
			}}
		>
			<DropdownMenu.Trigger data-kanban-table-priority={card.id} class={triggerClass}>
				{#if card.priority === 'urgent'}
					<ChevronsUp class="size-3 shrink-0" />
				{:else if card.priority === 'high'}
					<ChevronUp class="size-3 shrink-0" />
				{:else if card.priority === 'low'}
					<ChevronDown class="size-3 shrink-0" />
				{:else}
					<Minus class="size-3 shrink-0" />
				{/if}
				<span>{t(`myaaw.kanban.priority_${card.priority}`)}</span>
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="start" class="w-40">
				{#each ALL_KANBAN_PRIORITIES as p (p)}
					<DropdownMenu.Item
						class="flex items-center justify-between gap-2 text-xs"
						onclick={() => {
							closeMenu(card.id, 'priority');
							void kanbanStore.updateCard(card.id, { priority: p });
						}}
					>
						<span class="flex items-center gap-2">
							{#if p === 'urgent'}
								<ChevronsUp class={`size-3.5 shrink-0 ${priorityIconClass('urgent')}`} />
							{:else if p === 'high'}
								<ChevronUp class={`size-3.5 shrink-0 ${priorityIconClass('high')}`} />
							{:else if p === 'low'}
								<ChevronDown class={`size-3.5 shrink-0 ${priorityIconClass('low')}`} />
							{:else}
								<Minus class={`size-3.5 shrink-0 ${priorityIconClass('medium')}`} />
							{/if}
							<span>{t(`myaaw.kanban.priority_${p}`)}</span>
						</span>
						{#if card.priority === p}
							<Check class="size-3.5 text-primary" />
						{/if}
					</DropdownMenu.Item>
				{/each}
			</DropdownMenu.Content>
		</DropdownMenu.Root>
	{:else}
		<button
			type="button"
			aria-haspopup="menu"
			aria-expanded="false"
			data-kanban-table-priority={card.id}
			class={triggerClass}
			onclick={() => (openInlineMenu = { cardId: card.id, kind: 'priority' })}
		>
			{#if card.priority === 'urgent'}
				<ChevronsUp class="size-3 shrink-0" />
			{:else if card.priority === 'high'}
				<ChevronUp class="size-3 shrink-0" />
			{:else if card.priority === 'low'}
				<ChevronDown class="size-3 shrink-0" />
			{:else}
				<Minus class="size-3 shrink-0" />
			{/if}
			<span>{t(`myaaw.kanban.priority_${card.priority}`)}</span>
		</button>
	{/if}
{/snippet}

{#snippet inlineAssigneeMenu(card: KanbanCard)}
	{@const triggerClass =
		'inline-flex h-7 max-w-full items-center gap-1.5 rounded-md px-1.5 text-xs transition-colors hover:bg-muted focus-visible:ring-2 focus-visible:ring-primary/30 focus-visible:outline-none'}
	{#if isMenuOpen(card.id, 'assignee')}
		<DropdownMenu.Root
			open={true}
			onOpenChange={(next) => {
				if (!next) closeMenu(card.id, 'assignee');
			}}
		>
			<DropdownMenu.Trigger data-kanban-table-assignee={card.id} class={triggerClass}>
				{#if card.assignee}
					<TeamsAvatar node={resolveActor(card.assignee)} size={22} />
					<span class="truncate font-medium text-foreground">{actorLabel(card.assignee)}</span>
				{:else}
					<span class="truncate text-muted-foreground">{t('myaaw.kanban.unassigned')}</span>
				{/if}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="start" class="w-48">
				<DropdownMenu.Item
					class="flex items-center justify-between gap-2 text-xs"
					onclick={() => {
						closeMenu(card.id, 'assignee');
						void kanbanStore.updateCard(card.id, { assignee: '' });
					}}
				>
					<span class="text-muted-foreground">{t('myaaw.kanban.unassigned')}</span>
					{#if !card.assignee}
						<Check class="size-3.5 text-primary" />
					{/if}
				</DropdownMenu.Item>
				{#if assignees.length > 0}
					<DropdownMenu.Separator />
				{/if}
				{#each assignees as actor (actor.id)}
					<DropdownMenu.Item
						class="flex items-center justify-between gap-2 text-xs"
						onclick={() => {
							closeMenu(card.id, 'assignee');
							void kanbanStore.updateCard(card.id, { assignee: actor.id });
						}}
					>
						<span class="flex min-w-0 items-center gap-2">
							<TeamsAvatar node={actor} size={18} />
							<span class="truncate">{actorLabel(actor.id)}</span>
						</span>
						{#if card.assignee === actor.id}
							<Check class="size-3.5 shrink-0 text-primary" />
						{/if}
					</DropdownMenu.Item>
				{/each}
			</DropdownMenu.Content>
		</DropdownMenu.Root>
	{:else}
		<button
			type="button"
			aria-haspopup="menu"
			aria-expanded="false"
			data-kanban-table-assignee={card.id}
			class={triggerClass}
			onclick={() => (openInlineMenu = { cardId: card.id, kind: 'assignee' })}
		>
			{#if card.assignee}
				<TeamsAvatar node={resolveActor(card.assignee)} size={22} />
				<span class="truncate font-medium text-foreground">{actorLabel(card.assignee)}</span>
			{:else}
				<span class="truncate text-muted-foreground">{t('myaaw.kanban.unassigned')}</span>
			{/if}
		</button>
	{/if}
{/snippet}

<div
	data-kanban-table-view
	class="flex min-h-0 flex-1 flex-col overflow-hidden px-3 pt-1 pb-3 sm:px-4 lg:px-6"
>
	<!-- Compact Table controls bar: iOS segmented Group-by + single-row scrollable filter pills on mobile -->
	<div class="mb-2.5 flex shrink-0 flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
		<div class="flex w-full items-center gap-1.5 text-xs sm:w-auto">
			<span
				class="hidden items-center gap-1 text-[11px] font-medium text-muted-foreground sm:inline-flex"
			>
				<Layers class="size-3.5 shrink-0" />
				<span>{t('myaaw.kanban.group_by_label')}</span>
			</span>
			<div
				class="grid w-full grid-cols-4 items-center rounded-xl border bg-muted/45 p-0.5 sm:inline-flex sm:w-auto sm:rounded-lg"
				role="group"
				aria-label={t('myaaw.kanban.group_by_label')}
			>
				{#each ['none', 'status', 'priority', 'assignee'] as const as mode (mode)}
					<button
						type="button"
						data-kanban-group-option={mode}
						aria-pressed={groupBy === mode}
						class={[
							'mobile-press truncate rounded-[0.625rem] px-2 py-1.5 text-xs font-medium transition-colors sm:rounded-md sm:py-1 sm:text-[11px]',
							groupBy === mode
								? 'bg-background text-foreground shadow-xs'
								: 'text-muted-foreground hover:text-foreground'
						]}
						onclick={() => setGroupBy(mode)}
					>
						{t(`myaaw.kanban.group_by_${mode}`)}
					</button>
				{/each}
			</div>
		</div>

		<span class="hidden h-4 w-px bg-border sm:block" aria-hidden="true"></span>

		<div class="flex w-full items-center gap-1 min-[390px]:gap-1.5 sm:w-auto sm:flex-wrap">
			<div class="flex min-w-0 flex-1 items-center gap-1 sm:inline-flex sm:flex-none sm:gap-1.5">
				{#if activeStatusFilter}
					<span class={['size-2 shrink-0 rounded-full', statusDotClass(activeStatusFilter)]}></span>
				{/if}
				<select
					aria-label={t('myaaw.kanban.field_status')}
					data-kanban-table-status-filter
					class={[
						'h-8 w-full min-w-0 flex-1 rounded-full border px-2 text-[11px] outline-none focus:ring-2 focus:ring-primary/30 min-[390px]:px-2.5 min-[390px]:text-xs sm:h-7 sm:w-auto sm:flex-none sm:rounded-md sm:px-2 sm:text-xs',
						activeStatusFilter
							? 'border-primary/40 bg-primary/5 font-medium text-foreground'
							: 'bg-card text-foreground sm:bg-background'
					]}
					value={activeStatusFilter ?? ''}
					onchange={(event) => {
						const val = event.currentTarget.value as KanbanStatus | '';
						kanbanStore.setStatusFilter(val || null);
					}}
				>
					<option value="">{t('myaaw.kanban.filter_status_all')}</option>
					{#each ALL_KANBAN_STATUSES as st (st)}
						<option value={st}>
							{t(`myaaw.kanban.status_${st}`)} ({statusCounts[st] ?? 0})
						</option>
					{/each}
				</select>
			</div>

			<div class="flex min-w-0 flex-1 items-center gap-1 sm:inline-flex sm:flex-none sm:gap-1.5">
				{#if activePriorityFilter === 'urgent'}
					<ChevronsUp class={`size-3.5 shrink-0 ${priorityIconClass('urgent')}`} />
				{:else if activePriorityFilter === 'high'}
					<ChevronUp class={`size-3.5 shrink-0 ${priorityIconClass('high')}`} />
				{:else if activePriorityFilter === 'medium'}
					<Minus class={`size-3.5 shrink-0 ${priorityIconClass('medium')}`} />
				{:else if activePriorityFilter === 'low'}
					<ChevronDown class={`size-3.5 shrink-0 ${priorityIconClass('low')}`} />
				{/if}
				<select
					aria-label={t('myaaw.kanban.field_priority')}
					data-kanban-table-priority-filter
					class={[
						'h-8 w-full min-w-0 flex-1 rounded-full border px-2 text-[11px] outline-none focus:ring-2 focus:ring-primary/30 min-[390px]:px-2.5 min-[390px]:text-xs sm:h-7 sm:w-auto sm:flex-none sm:rounded-md sm:px-2 sm:text-xs',
						activePriorityFilter
							? 'border-primary/40 bg-primary/5 font-medium text-foreground'
							: 'bg-card text-foreground sm:bg-background'
					]}
					value={activePriorityFilter ?? ''}
					onchange={(event) => {
						const val = event.currentTarget.value as KanbanPriority | '';
						kanbanStore.setPriorityFilter(val || null);
					}}
				>
					<option value="">{t('myaaw.kanban.filter_priority_all')}</option>
					{#each ALL_KANBAN_PRIORITIES as pr (pr)}
						<option value={pr}>
							{t(`myaaw.kanban.priority_${pr}`)} ({priorityCounts[pr] ?? 0})
						</option>
					{/each}
				</select>
			</div>

			<!-- Mobile & tablet sort selector (desktop lg+ users sort by clicking column headers) -->
			<select
				aria-label={t('myaaw.kanban.sort_by_label')}
				class="h-8 min-w-0 flex-[0.85] rounded-full border bg-card px-2 text-[11px] text-foreground outline-none focus:ring-2 focus:ring-primary/30 min-[390px]:px-2.5 min-[390px]:text-xs sm:h-7 sm:flex-none sm:rounded-md sm:bg-background sm:px-2 sm:text-[11px] lg:hidden"
				value={sortKey}
				onchange={(event) => {
					const next = event.currentTarget.value as SortKey;
					const nextDir: KanbanSortDir =
						next === 'createdAt' || next === 'updatedAt' || next === 'seq' ? 'desc' : 'asc';
					kanbanStore.setTableSort(next, nextDir);
				}}
			>
				<option value="updatedAt">{t('myaaw.kanban.updated_at')}</option>
				<option value="createdAt">{t('myaaw.kanban.created_at')}</option>
				<option value="priority">{t('myaaw.kanban.field_priority')}</option>
				<option value="status">{t('myaaw.kanban.field_status')}</option>
				<option value="seq">{t('myaaw.kanban.col_id')}</option>
				<option value="title">{t('myaaw.kanban.field_title')}</option>
			</select>
			<button
				type="button"
				aria-label={t('myaaw.kanban.sort_by_label')}
				class="mobile-press grid size-8 shrink-0 place-items-center rounded-full border bg-card text-muted-foreground hover:text-foreground sm:size-7 sm:rounded-md sm:bg-background lg:hidden"
				onclick={() => kanbanStore.setTableSort(sortKey, sortDir === 'asc' ? 'desc' : 'asc')}
			>
				{#if sortDir === 'asc'}
					<ArrowUp class="size-3.5" />
				{:else}
					<ArrowDown class="size-3.5" />
				{/if}
			</button>
			{#if queryLoading}
				<Loader2 class="size-3.5 shrink-0 animate-spin text-muted-foreground" aria-hidden="true" />
			{/if}
		</div>
	</div>

	{#if sortedCards.length === 0}
		<div
			data-kanban-table-empty
			class="flex flex-1 flex-col items-center justify-center gap-3 rounded-xl border border-dashed bg-muted/20 p-8 text-center"
		>
			<EmptyMascot />
			<p class="text-sm font-medium text-foreground">{t('myaaw.kanban.table_empty')}</p>
			<button
				type="button"
				class="inline-flex h-8 items-center gap-1.5 rounded-md bg-primary px-3 text-xs font-medium text-primary-foreground shadow-xs transition-opacity hover:opacity-90"
				onclick={() =>
					onCreateCard(
						activeStatusFilter && CORE_KANBAN_STATUSES.includes(activeStatusFilter)
							? activeStatusFilter
							: 'todo'
					)}
			>
				<Plus class="size-3.5" />
				<span>{t('myaaw.kanban.new_card')}</span>
			</button>
		</div>
	{:else}
		<div class="min-h-0 flex-1 space-y-3 overflow-y-auto overscroll-contain pr-0.5">
			{#each groups as group (group.key)}
				{@const collapsed = Boolean(collapsedGroups[group.key])}
				<section
					data-kanban-table-group={group.key}
					class="overflow-hidden rounded-xl border bg-card shadow-xs"
				>
					{#if group.kind !== 'none'}
						<div class="flex items-center justify-between gap-2 border-b bg-muted/35 px-3 py-2">
							<button
								type="button"
								data-kanban-group-toggle={group.key}
								aria-expanded={!collapsed}
								class="flex min-w-0 flex-1 items-center gap-2 text-left text-xs font-semibold text-foreground"
								onclick={() => toggleGroup(group.key)}
							>
								{#if collapsed}
									<ChevronRight class="size-3.5 shrink-0 text-muted-foreground" />
								{:else}
									<ChevronDown class="size-3.5 shrink-0 text-muted-foreground" />
								{/if}
								{#if group.kind === 'status' && group.status}
									<span class={['size-2 shrink-0 rounded-full', statusDotClass(group.status)]}
									></span>
								{:else if group.kind === 'priority' && group.priority}
									{#if group.priority === 'urgent'}
										<ChevronsUp class={`size-3.5 shrink-0 ${priorityIconClass('urgent')}`} />
									{:else if group.priority === 'high'}
										<ChevronUp class={`size-3.5 shrink-0 ${priorityIconClass('high')}`} />
									{:else if group.priority === 'low'}
										<ChevronDown class={`size-3.5 shrink-0 ${priorityIconClass('low')}`} />
									{:else}
										<Minus class={`size-3.5 shrink-0 ${priorityIconClass('medium')}`} />
									{/if}
								{:else if group.kind === 'assignee' && group.actorId}
									<TeamsAvatar node={resolveActor(group.actorId)} size={18} />
								{/if}
								<span class="truncate">{group.label}</span>
								<span
									class="rounded-full bg-background/80 px-1.5 py-0.5 text-[10px] font-semibold text-muted-foreground tabular-nums"
								>
									{group.cards.length}
								</span>
							</button>
							{#if group.kind === 'status' && group.status}
								<button
									type="button"
									aria-label={`${t('myaaw.kanban.new_card')}: ${group.label}`}
									title={`${t('myaaw.kanban.new_card')}: ${group.label}`}
									class="grid size-6 shrink-0 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-background hover:text-foreground"
									onclick={() => onCreateCard(group.status)}
								>
									<Plus class="size-3.5" />
								</button>
							{/if}
						</div>
					{/if}

					{#if !collapsed}
						{#if isDesktop.current}
							<!-- Desktop Table (lg+) -->
							<div class="overflow-x-auto">
								<table class="w-full table-fixed border-collapse text-left">
									<thead class="border-b bg-muted/25">
										<tr>
											{@render sortHeader('seq', t('myaaw.kanban.col_id'), 'w-14')}
											{@render sortHeader('title', t('myaaw.kanban.field_title'))}
											{@render sortHeader('status', t('myaaw.kanban.field_status'), 'w-28')}
											{@render sortHeader('priority', t('myaaw.kanban.field_priority'), 'w-26')}
											{@render sortHeader('assignee', t('myaaw.kanban.field_assignee'), 'w-32')}
											<th
												class="hidden w-28 px-3 py-2 text-left text-[11px] font-semibold text-muted-foreground xl:table-cell"
											>
												{t('myaaw.kanban.field_creator')}
											</th>
											{@render sortHeader(
												'createdAt',
												t('myaaw.kanban.created_at'),
												'hidden w-30 xl:table-cell'
											)}
											{@render sortHeader(
												'updatedAt',
												t('myaaw.kanban.updated_at'),
												'hidden w-30 xl:table-cell'
											)}
										</tr>
									</thead>
									<tbody class="divide-y divide-border/60">
										{#each group.cards as card (card.id)}
											{@const sub = subtaskSummaryOf(card)}
											{@const artifacts = artifactCountOf(card)}
											{@const blockers = openBlockersOf(card)}
											{@const live = liveBadgeOf(card)}
											{@const selected = kanbanStore.selectedCardId === card.id}
											<tr
												data-kanban-table-row={card.id}
												class={['transition-colors hover:bg-muted/35', selected && 'bg-primary/5']}
											>
												<td
													class="px-3 py-2.5 align-middle font-mono text-xs text-muted-foreground"
												>
													<button
														type="button"
														class="hover:text-primary hover:underline"
														onclick={() => kanbanStore.selectCard(card.id)}
													>
														{card.id}
													</button>
												</td>
												<td class="px-3 py-2.5 align-middle">
													<div class="min-w-0 space-y-1">
														<button
															type="button"
															class="block w-full truncate text-left text-xs font-medium text-foreground transition-colors hover:text-primary"
															title={card.title}
															onclick={() => kanbanStore.selectCard(card.id)}
														>
															{card.title}
														</button>
														{#if card.parentId || live || blockers.length > 0 || sub.total > 0 || artifacts > 0}
															<div class="flex flex-wrap items-center gap-1.5 text-[10px]">
																{#if card.parentId}
																	<span
																		class="inline-flex items-center gap-0.5 rounded-full bg-muted px-1.5 py-0.25 text-muted-foreground"
																	>
																		<CornerDownRight class="size-2.5" />
																		{card.parentId}
																	</span>
																{/if}
																{#if live}
																	<span
																		class={[
																			'inline-flex items-center gap-1 rounded-full px-1.5 py-0.25 font-medium',
																			live.kind === 'approval'
																				? 'bg-amber-500/15 text-amber-700 dark:text-amber-300'
																				: live.kind === 'running'
																					? 'bg-blue-500/12 text-blue-600 dark:text-blue-400'
																					: live.kind === 'queued'
																						? 'bg-indigo-500/12 text-indigo-700 dark:text-indigo-300'
																						: live.kind === 'offline'
																							? 'bg-amber-500/12 text-amber-700 dark:text-amber-400'
																							: 'bg-destructive/12 text-destructive'
																		]}
																	>
																		{#if live.kind === 'approval'}
																			<ShieldAlert class="size-2.5" />
																		{:else if live.kind === 'running'}
																			<Loader2 class="size-2.5 animate-spin" />
																		{:else if live.kind === 'queued'}
																			<Clock class="size-2.5" />
																		{:else if live.kind === 'offline'}
																			<WifiOff class="size-2.5" />
																		{:else}
																			<AlertTriangle class="size-2.5" />
																		{/if}
																		<span>{live.label}</span>
																	</span>
																{/if}
																{#if blockers.length > 0}
																	<span
																		class="inline-flex items-center gap-0.5 rounded-full bg-amber-500/10 px-1.5 py-0.25 font-medium text-amber-700 dark:text-amber-400"
																	>
																		<AlertTriangle class="size-2.5" />
																		{blockers.join(', ')}
																	</span>
																{/if}
																{#if sub.total > 0}
																	<span
																		class="inline-flex items-center gap-0.5 text-muted-foreground tabular-nums"
																	>
																		<GitBranch class="size-2.5" />
																		{sub.done}/{sub.total}
																	</span>
																{/if}
																{#if artifacts > 0}
																	<span
																		class="inline-flex items-center gap-0.5 text-muted-foreground tabular-nums"
																	>
																		<Paperclip class="size-2.5" />
																		{artifacts}
																	</span>
																{/if}
															</div>
														{/if}
													</div>
												</td>
												<td class="px-3 py-2 align-middle">
													{@render inlineStatusMenu(card)}
												</td>
												<td class="px-3 py-2 align-middle">
													{@render inlinePriorityMenu(card)}
												</td>
												<td class="px-2 py-2 align-middle">
													{@render inlineAssigneeMenu(card)}
												</td>
												<td
													data-kanban-table-creator={card.id}
													class="hidden px-3 py-2 align-middle text-xs text-muted-foreground xl:table-cell"
												>
													<div class="flex min-w-0 items-center gap-2">
														<TeamsAvatar node={resolveActor(card.creator || 'user')} size={22} />
														<span class="truncate">{actorLabel(card.creator || 'user')}</span>
													</div>
												</td>
												<td
													class="hidden px-3 py-2.5 align-middle text-[11px] whitespace-nowrap text-muted-foreground tabular-nums xl:table-cell"
													title={formatFullDateTime(card.createdAt)}
												>
													{formatShortDateTime(card.createdAt)}
												</td>
												<td
													class="hidden px-3 py-2.5 align-middle text-[11px] whitespace-nowrap text-muted-foreground tabular-nums xl:table-cell"
													title={formatFullDateTime(card.updatedAt)}
												>
													{formatShortDateTime(card.updatedAt)}
												</td>
											</tr>
										{/each}
									</tbody>
								</table>
							</div>
						{:else}
							<!-- Adaptive Mobile & Tablet List Rows (< lg) -->
							<ul class="divide-y divide-border/60">
								{#each group.cards as card (card.id)}
									{@const live = liveBadgeOf(card)}
									{@const selected = kanbanStore.selectedCardId === card.id}
									<li
										data-kanban-table-mobile-row={card.id}
										class={[
											'space-y-2 px-3.5 py-3 [content-visibility:auto] [contain-intrinsic-size:auto_84px]',
											selected && 'bg-primary/5'
										]}
									>
										<button
											type="button"
											class="flex w-full items-start gap-2 text-left"
											onclick={() => kanbanStore.selectCard(card.id)}
										>
											<span class="mt-0.5 shrink-0 font-mono text-[11px] text-muted-foreground">
												{card.id}
											</span>
											<span
												class="min-w-0 flex-1 text-[14px] leading-snug font-medium text-foreground [overflow-wrap:anywhere]"
											>
												{card.title}
											</span>
										</button>
										<div class="flex flex-wrap items-center gap-1.5">
											{@render inlineStatusMenu(card)}
											{@render inlinePriorityMenu(card)}
											{#if live}
												<span
													class="inline-flex items-center gap-1 rounded-full bg-muted px-2 py-0.5 text-[10px] font-medium text-muted-foreground"
												>
													{live.label}
												</span>
											{/if}
										</div>
										<div
											class="flex items-center justify-between gap-2 text-[11px] text-muted-foreground"
										>
											<div class="min-w-0">
												{@render inlineAssigneeMenu(card)}
											</div>
											{#if card.createdAt}
												<span
													class="inline-flex shrink-0 items-center gap-1 text-[10px] tabular-nums"
													title={formatFullDateTime(card.createdAt)}
												>
													<Clock class="size-2.5 opacity-75" />
													{formatShortDateTime(card.createdAt)}
												</span>
											{/if}
										</div>
									</li>
								{/each}
							</ul>
						{/if}
					{/if}
				</section>
			{/each}
		</div>

		{#if totalMatching > 0}
			<div
				data-kanban-table-pagination
				class="mt-2.5 flex shrink-0 flex-wrap items-center justify-between gap-2 border-t border-border/60 pt-2 text-[11px] text-muted-foreground"
			>
				<span class="tabular-nums">
					{t('myaaw.kanban.pagination_showing', {
						start: pageStart,
						end: pageEnd,
						total: totalMatching
					})}
				</span>

				<div class="flex items-center gap-2">
					<label class="inline-flex items-center gap-1.5">
						<span class="hidden sm:inline">{t('myaaw.kanban.pagination_per_page')}</span>
						<select
							aria-label={t('myaaw.kanban.pagination_per_page')}
							data-kanban-table-page-size
							class="h-8 rounded-full border bg-card px-2.5 text-xs text-foreground outline-none focus:ring-2 focus:ring-primary/30 sm:h-7 sm:rounded-md sm:bg-background sm:px-1.5 sm:text-[11px]"
							value={String(pageSize)}
							onchange={(event) => {
								const next = Number.parseInt(event.currentTarget.value, 10);
								if (!Number.isNaN(next)) kanbanStore.setTablePageSize(next);
							}}
						>
							{#each PAGE_SIZE_OPTIONS as size (size)}
								<option value={String(size)}>{size}</option>
							{/each}
						</select>
					</label>

					<div class="inline-flex items-center gap-1">
						<button
							type="button"
							data-kanban-table-prev
							aria-label={t('myaaw.kanban.pagination_prev')}
							disabled={currentPage <= 0}
							class="mobile-press inline-flex h-8 items-center gap-1 rounded-full border bg-card px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-muted disabled:opacity-40 sm:h-7 sm:rounded-md sm:bg-background sm:px-2 sm:text-[11px]"
							onclick={() => kanbanStore.setTablePage(currentPage - 1)}
						>
							<ChevronLeft class="size-3.5" />
							<span class="hidden sm:inline">{t('myaaw.kanban.pagination_prev')}</span>
						</button>
						<span class="px-1.5 font-medium text-foreground tabular-nums">
							{currentPage + 1} / {totalPages}
						</span>
						<button
							type="button"
							data-kanban-table-next
							aria-label={t('myaaw.kanban.pagination_next')}
							disabled={currentPage + 1 >= totalPages}
							class="mobile-press inline-flex h-8 items-center gap-1 rounded-full border bg-card px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-muted disabled:opacity-40 sm:h-7 sm:rounded-md sm:bg-background sm:px-2 sm:text-[11px]"
							onclick={() => kanbanStore.setTablePage(currentPage + 1)}
						>
							<span class="hidden sm:inline">{t('myaaw.kanban.pagination_next')}</span>
							<ChevronRight class="size-3.5" />
						</button>
					</div>
				</div>
			</div>
		{/if}
	{/if}
</div>
