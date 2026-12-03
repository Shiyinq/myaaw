import { browser } from '$app/environment';
import {
	kanbanApi,
	type ApiCardFacets,
	type ApiCardPagination,
	type ApiCardPendingApproval,
	type ApiCardRunState,
	type ApiKanbanCard,
	type ApiKanbanComment,
	type ApiKanbanPriority,
	type ApiKanbanProject,
	type ApiKanbanStatus,
	type ApiKanbanStatusHistoryEntry,
	type ApiOriginChatRef,
	type ApiOverviewCounts,
	type GetProjectBoardParams
} from '$lib/apis/kanban';
import { server as serverApi } from '$lib/apis/server';
import { approvalQueue } from '$lib/stores/approvalQueue.svelte';
import { chatStore } from '$lib/stores/chat.svelte';
import { agentSelection } from '$lib/stores/selectedAgent.svelte';
import { teamsStore } from '$lib/stores/teams.svelte';
import { toastStore } from '$lib/stores/toast.svelte';
import type { ApprovalDecision } from '$lib/types';

export type KanbanStatus = ApiKanbanStatus;
export type KanbanPriority = ApiKanbanPriority;
export type KanbanStatusHistoryEntry = ApiKanbanStatusHistoryEntry;
export type KanbanViewMode = 'board' | 'table';
export type KanbanSortKey =
	| 'seq'
	| 'title'
	| 'status'
	| 'priority'
	| 'assignee'
	| 'createdAt'
	| 'updatedAt';
export type KanbanSortDir = 'asc' | 'desc';

export type KanbanCardFacets = {
	statusCounts: Record<string, number>;
	priorityCounts: Record<string, number>;
	assigneeCounts: Record<string, number>;
};

export type KanbanCardPagination = ApiCardPagination;
export type KanbanOverviewCounts = ApiOverviewCounts;

export const DEFAULT_PROJECTS_PAGE_SIZE = 24;
export const DEFAULT_TABLE_PAGE_SIZE = 50;
export const BOARD_COLUMN_PAGE_SIZE = 25;

export const ALL_KANBAN_PRIORITIES: KanbanPriority[] = ['urgent', 'high', 'medium', 'low'];

export function normalizeKanbanPriority(raw?: string): KanbanPriority {
	switch ((raw ?? '').toLowerCase().trim()) {
		case 'urgent':
			return 'urgent';
		case 'high':
			return 'high';
		case 'low':
			return 'low';
		default:
			return 'medium';
	}
}

export type KanbanProject = {
	id: string;
	name: string;
	description: string;
	workingDir: string;
	color: string;
	isDefault: boolean;
	cardCounts: Record<string, number>;
	totalCards: number;
	assignees: string[];
	createdAt: string;
	updatedAt: string;
};

export type KanbanCard = {
	seq: number;
	id: string;
	projectId: string;
	title: string;
	description: string;
	criteria: string;
	creator: string;
	assignee: string;
	status: KanbanStatus;
	priority: KanbanPriority;
	projectRef: string;
	workingDir: string;
	originChatRef: string;
	originChat?: ApiOriginChatRef;
	parentId: string | null;
	blockedBy: string[];
	openBlockedBy?: string[];
	resultSummary: string;
	artifacts: string[];
	artifactCount: number;
	subtaskCount: number;
	doneSubtaskCount: number;
	reviewFeedback: string;
	reviewRounds: number;
	executionConvId: string;
	executionAgent: string;
	createdAt: string;
	updatedAt: string;
};

export type KanbanComment = ApiKanbanComment;
export type KanbanCardRunState = ApiCardRunState;
export type KanbanCardPendingApproval = ApiCardPendingApproval;

export type CreateKanbanProjectInput = {
	name: string;
	description?: string;
	workingDir?: string;
	color?: string;
};

export type CreateKanbanCardInput = {
	projectId?: string;
	title: string;
	description?: string;
	criteria?: string;
	assignee?: string;
	status?: KanbanStatus;
	priority?: KanbanPriority;
	parentId?: string | null;
	blockedBy?: string[];
	workingDir?: string;
};

export const KANBAN_CARD_DRAG_TYPE = 'application/x-myaaw-kanban-card';

export const CORE_KANBAN_STATUSES: KanbanStatus[] = [
	'backlog',
	'todo',
	'in_progress',
	'blocked',
	'review',
	'done'
];
export const OUTCOME_KANBAN_STATUSES: KanbanStatus[] = ['failed', 'cancelled'];
export const ALL_KANBAN_STATUSES: KanbanStatus[] = [
	...CORE_KANBAN_STATUSES,
	...OUTCOME_KANBAN_STATUSES
];

export const PROJECT_COLORS = ['violet', 'bleu', 'vert', 'ambre', 'rose', 'turquoise'] as const;

function toUiActor(apiActor: string): string {
	const raw = (apiActor ?? '').trim();
	if (!raw || raw === 'user') return raw;
	return raw.startsWith('agent:') ? raw : `agent:${raw}`;
}

function toApiActor(uiActor: string): string {
	const raw = (uiActor ?? '').trim();
	if (!raw || raw === 'user') return raw;
	return raw.startsWith('agent:') ? raw.slice('agent:'.length) : raw;
}

function formatOriginChat(origin?: ApiOriginChatRef): string {
	if (!origin) return '';
	const parts = [origin.channel, origin.agent];
	if (origin.conversation_id) parts.push(origin.conversation_id.slice(0, 8));
	return parts.filter(Boolean).join(' · ');
}

function mapProject(p: ApiKanbanProject): KanbanProject {
	return {
		id: p.id,
		name: p.name,
		description: p.description ?? '',
		workingDir: p.working_dir ?? '',
		color: p.color || 'violet',
		isDefault: Boolean(p.is_default),
		cardCounts: p.card_counts ?? {},
		totalCards: p.total_cards ?? 0,
		assignees: (p.assignees ?? []).map(toUiActor),
		createdAt: p.created_at,
		updatedAt: p.updated_at
	};
}

function mapCard(c: ApiKanbanCard): KanbanCard {
	return {
		seq: c.seq,
		id: c.id,
		projectId: c.project_id,
		title: c.title,
		description: c.description ?? '',
		criteria: c.criteria ?? '',
		creator: toUiActor(c.creator),
		assignee: toUiActor(c.assignee),
		status: c.status,
		priority: normalizeKanbanPriority(c.priority),
		projectRef: c.project_ref ?? '',
		workingDir: c.working_dir ?? '',
		originChatRef: formatOriginChat(c.origin_chat),
		originChat: c.origin_chat,
		parentId: c.parent_id ? c.parent_id : null,
		blockedBy: c.blocked_by ?? [],
		openBlockedBy: c.open_blocked_by,
		resultSummary: c.result_summary ?? '',
		artifacts: c.artifacts ?? [],
		artifactCount: c.artifact_count ?? c.artifacts?.length ?? 0,
		subtaskCount: c.subtask_count ?? 0,
		doneSubtaskCount: c.done_subtask_count ?? 0,
		reviewFeedback: c.review_feedback ?? '',
		reviewRounds: c.review_rounds ?? 0,
		executionConvId: c.execution_conv_id ?? '',
		executionAgent: c.execution_agent ?? '',
		createdAt: c.created_at,
		updatedAt: c.updated_at
	};
}

let projects = $state<KanbanProject[]>([]);
let projectsTotal = $state(0);
let projectsHasMore = $state(false);
let projectsSearch = $state('');
let loadingMoreProjects = $state(false);
let cardsByProject = $state<Record<string, KanbanCard[]>>({});
let facetsByProject = $state<Record<string, KanbanCardFacets>>({});
let paginationByProject = $state<Record<string, KanbanCardPagination>>({});
let serverBackedByProject = $state<Record<string, boolean>>({});
let boardQueryLoading = $state<Record<string, boolean>>({});
let loadingColumnMore = $state<Record<string, boolean>>({});
let expandedColumnLimits = $state<Record<string, Partial<Record<KanbanStatus, number>>>>({});
let runStates = $state<Record<string, KanbanCardRunState>>({});
let commentsByCard = $state<Record<string, KanbanComment[]>>({});
let statusHistoryByCard = $state<Record<string, KanbanStatusHistoryEntry[]>>({});
let selectedCardDetail = $state<KanbanCard | null>(null);
let overviewCounts = $state<KanbanOverviewCounts | null>(null);
let overviewSpotlight = $state<KanbanCard[]>([]);
let activeProjectId = $state<string | null>(null);
let selectedCardId = $state<string | null>(null);
let search = $state('');
let assigneeFilter = $state<string | null>(null);
let statusFilter = $state<KanbanStatus | null>(null);
let priorityFilter = $state<KanbanPriority | null>(null);
let showOutcomes = $state(false);
let activeViewMode = $state<KanbanViewMode>('board');
let tablePage = $state(0);
let tablePageSize = $state(DEFAULT_TABLE_PAGE_SIZE);
let tableSortKey = $state<KanbanSortKey>('updatedAt');
let tableSortDir = $state<KanbanSortDir>('desc');
let loading = $state(false);
let loaded = $state(false);
let loadedBoards = $state<Record<string, boolean>>({});
let loadingBoards = $state<Record<string, boolean>>({});

let projectsAbort: AbortController | null = null;
const boardAborts = new Map<string, AbortController>();
const pendingCardEdits = new Map<string, Partial<KanbanCard>>();

const SSE_COALESCE_MS = 300;
const MAX_PRESERVED_COLUMN_DEPTH = 500;
let sseFlushTimer: ReturnType<typeof setTimeout> | null = null;
let sseNeedsProjects = false;
const sseDirtyProjects = new Set<string>();
let sseNeedsSelectedCard = false;

const projectByIdMap = $derived.by(() => {
	const map = new Map<string, KanbanProject>();
	for (const entry of projects) {
		map.set(entry.id, entry);
	}
	return map;
});

const cardByIdMap = $derived.by(() => {
	const map = new Map<string, KanbanCard>();
	for (const list of Object.values(cardsByProject)) {
		for (const entry of list) {
			map.set(entry.id, entry);
		}
	}
	return map;
});

const subtasksByParentMap = $derived.by(() => {
	const map = new Map<string, KanbanCard[]>();
	for (const list of Object.values(cardsByProject)) {
		for (const entry of list) {
			if (!entry.parentId) continue;
			const bucket = map.get(entry.parentId);
			if (bucket) bucket.push(entry);
			else map.set(entry.parentId, [entry]);
		}
	}
	return map;
});

const EMPTY_SUBTASKS: KanbanCard[] = [];

function allCards(): KanbanCard[] {
	return [...cardByIdMap.values()];
}

function projectById(id: string | null): KanbanProject | undefined {
	if (!id) return undefined;
	return projectByIdMap.get(id);
}

function cardsForProject(projectId: string | null): KanbanCard[] {
	if (!projectId) return [];
	return cardsByProject[projectId] ?? [];
}

function byId(id: string | null): KanbanCard | undefined {
	if (!id) return undefined;
	return cardByIdMap.get(id);
}

function subtasksOf(parentId: string): KanbanCard[] {
	return subtasksByParentMap.get(parentId) ?? EMPTY_SUBTASKS;
}

function runStateOf(cardId: string): KanbanCardRunState | undefined {
	return runStates[cardId];
}

function commentsOf(cardId: string): KanbanComment[] {
	return commentsByCard[cardId] ?? [];
}

function statusHistoryOf(cardId: string): KanbanStatusHistoryEntry[] {
	return statusHistoryByCard[cardId] ?? [];
}

function isDelegationValid(creator: string, assignee: string): boolean {
	if (!assignee) return true;
	if (creator === assignee) return true;
	return teamsStore.edges.some((edge) => edge.parent === creator && edge.child === assignee);
}

function isAbortError(err: unknown): boolean {
	return err instanceof DOMException
		? err.name === 'AbortError'
		: Boolean(
				err &&
				typeof err === 'object' &&
				'name' in err &&
				(err as { name: string }).name === 'AbortError'
			);
}

function toApiSortKey(key: KanbanSortKey): string {
	switch (key) {
		case 'createdAt':
			return 'created_at';
		case 'updatedAt':
			return 'updated_at';
		default:
			return key;
	}
}

function mapFacets(api: ApiCardFacets): KanbanCardFacets {
	const assigneeCounts: Record<string, number> = {};
	for (const [k, v] of Object.entries(api.assignee_counts ?? {})) {
		const uiKey = toUiActor(k);
		assigneeCounts[uiKey] = (assigneeCounts[uiKey] ?? 0) + v;
	}
	return {
		statusCounts: { ...(api.status_counts ?? {}) },
		priorityCounts: { ...(api.priority_counts ?? {}) },
		assigneeCounts
	};
}

function upsertCardLocal(card: KanbanCard) {
	const current = cardsByProject[card.projectId] ?? [];
	const idx = current.findIndex((entry) => entry.id === card.id);
	const next =
		idx >= 0 ? current.map((entry, i) => (i === idx ? card : entry)) : [card, ...current];
	cardsByProject = { ...cardsByProject, [card.projectId]: next };
	if (selectedCardId === card.id) {
		selectedCardDetail = card;
	}
}

function isBoardLoaded(projectId: string | null): boolean {
	if (!projectId) return false;
	return Boolean(loadedBoards[projectId]);
}

function isBoardLoading(projectId: string | null): boolean {
	if (!projectId) return false;
	return Boolean(loadingBoards[projectId]);
}

function isBoardQueryLoading(projectId: string | null): boolean {
	if (!projectId) return false;
	return Boolean(boardQueryLoading[projectId]);
}

function isServerBacked(projectId: string | null): boolean {
	if (!projectId) return false;
	return Boolean(serverBackedByProject[projectId]);
}

function facetsForProject(projectId: string | null): KanbanCardFacets | undefined {
	if (!projectId) return undefined;
	return facetsByProject[projectId];
}

function paginationForProject(projectId: string | null): KanbanCardPagination | undefined {
	if (!projectId) return undefined;
	return paginationByProject[projectId];
}

function isLoadingColumnMore(projectId: string | null, status: KanbanStatus): boolean {
	if (!projectId) return false;
	return Boolean(loadingColumnMore[`${projectId}:${status}`]);
}

export type FetchProjectsOptions = {
	q?: string;
	limit?: number;
	offset?: number;
	includeId?: string;
	append?: boolean;
};

async function fetchProjects(opts?: FetchProjectsOptions): Promise<void> {
	if (!browser) return;
	const append = Boolean(opts?.append);
	const q = opts?.q !== undefined ? opts.q : projectsSearch;
	const limit = opts?.limit !== undefined ? opts.limit : DEFAULT_PROJECTS_PAGE_SIZE;
	const offset = opts?.offset !== undefined ? opts.offset : 0;
	const includeId = opts?.includeId ?? (activeProjectId || undefined);

	if (!append) {
		projectsAbort?.abort();
		const ctrl = new AbortController();
		projectsAbort = ctrl;
		loading = true;
		try {
			const res = await kanbanApi.listProjects(
				{ q: q.trim() || undefined, limit, offset, include_id: includeId },
				ctrl.signal
			);
			const mapped = (res.projects ?? []).map(mapProject);
			projects = mapped;
			projectsTotal = res.total ?? mapped.length;
			projectsHasMore = Boolean(res.has_more);
			loaded = true;
		} catch (err) {
			if (isAbortError(err)) return;
			console.warn('[kanban] failed to load projects:', err);
			loaded = true;
		} finally {
			if (projectsAbort === ctrl) {
				loading = false;
				projectsAbort = null;
			}
		}
		return;
	}

	if (loadingMoreProjects || !projectsHasMore) return;
	loadingMoreProjects = true;
	try {
		const res = await kanbanApi.listProjects({
			q: q.trim() || undefined,
			limit,
			offset,
			include_id: includeId
		});
		const incoming = (res.projects ?? []).map(mapProject);
		const seen = new Set(projects.map((p) => p.id));
		const merged = [...projects];
		for (const p of incoming) {
			if (!seen.has(p.id)) {
				seen.add(p.id);
				merged.push(p);
			}
		}
		projects = merged;
		projectsTotal = res.total ?? merged.length;
		projectsHasMore = Boolean(res.has_more);
	} catch (err) {
		if (!isAbortError(err)) {
			console.warn('[kanban] failed to load more projects:', err);
		}
	} finally {
		loadingMoreProjects = false;
	}
}

async function loadMoreProjects(): Promise<void> {
	if (!browser || !projectsHasMore || loadingMoreProjects) return;
	await fetchProjects({
		q: projectsSearch,
		limit: DEFAULT_PROJECTS_PAGE_SIZE,
		offset: projects.length,
		append: true
	});
}

function resetExpandedColumns(projectId?: string) {
	if (!projectId) {
		if (Object.keys(expandedColumnLimits).length > 0) {
			expandedColumnLimits = {};
		}
		return;
	}
	if (projectId in expandedColumnLimits) {
		const next = { ...expandedColumnLimits };
		delete next[projectId];
		expandedColumnLimits = next;
	}
}

function mergeSelectedDetail(card: KanbanCard): KanbanCard {
	if (selectedCardDetail && selectedCardDetail.id === card.id && card.description === '') {
		return {
			...card,
			description: selectedCardDetail.description,
			criteria: selectedCardDetail.criteria,
			resultSummary: selectedCardDetail.resultSummary,
			reviewFeedback: selectedCardDetail.reviewFeedback,
			artifacts:
				selectedCardDetail.artifacts.length > 0 ? selectedCardDetail.artifacts : card.artifacts,
			originChat: selectedCardDetail.originChat ?? card.originChat,
			originChatRef: selectedCardDetail.originChatRef || card.originChatRef
		};
	}
	return card;
}

export type FetchBoardOptions = {
	mode?: KanbanViewMode;
	search?: string;
	status?: KanbanStatus | null;
	priority?: KanbanPriority | null;
	assignee?: string | null;
	showOutcomes?: boolean;
	page?: number;
	pageSize?: number;
	sortKey?: KanbanSortKey;
	sortDir?: KanbanSortDir;
	/** When true in board view, preserves extra cards loaded via `loadMoreColumn` across refreshes. */
	preserveColumnDepth?: boolean;
};

async function fetchProjectBoard(projectId: string, opts?: FetchBoardOptions): Promise<void> {
	if (!browser || !projectId) return;
	boardAborts.get(projectId)?.abort();
	const ctrl = new AbortController();
	boardAborts.set(projectId, ctrl);

	const isFirstLoad = !loadedBoards[projectId];
	if (isFirstLoad) {
		loadingBoards = { ...loadingBoards, [projectId]: true };
	}
	boardQueryLoading = { ...boardQueryLoading, [projectId]: true };

	const mode = opts?.mode ?? activeViewMode;
	const q = (opts?.search !== undefined ? opts.search : search).trim();
	const st = opts?.status !== undefined ? opts.status : statusFilter;
	const pr = opts?.priority !== undefined ? opts.priority : priorityFilter;
	const asg = opts?.assignee !== undefined ? opts.assignee : assigneeFilter;
	const incOutcomes = opts?.showOutcomes !== undefined ? opts.showOutcomes : showOutcomes;
	const pg = opts?.page !== undefined ? opts.page : tablePage;
	const pgSize = opts?.pageSize !== undefined ? opts.pageSize : tablePageSize;
	const sk = opts?.sortKey !== undefined ? opts.sortKey : tableSortKey;
	const sd = opts?.sortDir !== undefined ? opts.sortDir : tableSortDir;

	const params: GetProjectBoardParams = {
		compact: true,
		status: st ?? undefined,
		exclude_outcomes: !st && !incOutcomes,
		priority: pr ?? undefined,
		assignee: asg ? toApiActor(asg) : undefined,
		q: q || undefined
	};
	if (mode === 'table') {
		params.sort = toApiSortKey(sk);
		params.dir = sd;
		params.limit = pgSize;
		params.offset = pg * pgSize;
	} else {
		params.per_status_limit = BOARD_COLUMN_PAGE_SIZE;
		params.sort = 'updated_at';
		params.dir = 'desc';
	}

	try {
		const board = await kanbanApi.getProject(projectId, params, ctrl.signal);
		const mapped = mapProject(board.project);
		const mappedCards = (board.cards ?? []).map(mapCard);

		if (!board.facets && mapped.totalCards === 0 && mappedCards.length > 0) {
			const counts: Record<string, number> = {};
			const assignees = new Set<string>();
			for (const c of mappedCards) {
				counts[c.status] = (counts[c.status] ?? 0) + 1;
				if (c.assignee) assignees.add(c.assignee);
			}
			mapped.cardCounts = counts;
			mapped.totalCards = mappedCards.length;
			mapped.assignees = [...assignees];
		}

		const existingIdx = projects.findIndex((p) => p.id === mapped.id);
		if (existingIdx >= 0) {
			projects = projects.map((p, i) => (i === existingIdx ? mapped : p));
		} else {
			projects = [...projects, mapped];
		}

		// Preserve full detail fields for currently open Inspector card when list returns compact summaries.
		let mergedCards = mappedCards.map(mergeSelectedDetail);
		const extraRunStates: Record<string, ApiCardRunState> = {};

		// Preserve user-expanded column depths (from infinite scroll / "Load more") on live SSE refreshes
		// BEFORE mutating `cardsByProject` so open columns never shrink or jump back to 25 cards.
		if (opts?.preserveColumnDepth && mode === 'board' && board.facets) {
			const expanded = expandedColumnLimits[projectId];
			if (expanded) {
				const expandedEntries = (Object.entries(expanded) as Array<[KanbanStatus, number]>).filter(
					([colStatus, targetCount]) => {
						if (!targetCount || targetCount <= BOARD_COLUMN_PAGE_SIZE) return false;
						if (st && st !== colStatus) return false;
						if (!st && !incOutcomes && (colStatus === 'failed' || colStatus === 'cancelled')) {
							return false;
						}
						const facetTotal = board.facets?.status_counts?.[colStatus] ?? 0;
						return facetTotal > BOARD_COLUMN_PAGE_SIZE;
					}
				);

				if (expandedEntries.length > 0) {
					const tails = await Promise.all(
						expandedEntries.map(async ([colStatus, targetCount]) => {
							const facetTotal = board.facets?.status_counts?.[colStatus] ?? targetCount;
							const desired = Math.min(targetCount, facetTotal, MAX_PRESERVED_COLUMN_DEPTH);
							const extraLimit = desired - BOARD_COLUMN_PAGE_SIZE;
							if (extraLimit <= 0) return null;
							const isTerminal =
								colStatus === 'done' || colStatus === 'failed' || colStatus === 'cancelled';
							return kanbanApi.getProject(
								projectId,
								{
									compact: true,
									status: colStatus,
									priority: pr ?? undefined,
									assignee: asg ? toApiActor(asg) : undefined,
									q: q || undefined,
									sort: isTerminal ? 'updated_at' : 'priority',
									dir: isTerminal ? 'desc' : 'asc',
									limit: extraLimit,
									offset: BOARD_COLUMN_PAGE_SIZE
								},
								ctrl.signal
							);
						})
					);

					if (ctrl.signal.aborted) return;

					const seen = new Set(mergedCards.map((c) => c.id));
					const combined = [...mergedCards];
					for (const tail of tails) {
						if (!tail) continue;
						for (const raw of tail.cards ?? []) {
							const c = mergeSelectedDetail(mapCard(raw));
							if (!seen.has(c.id)) {
								seen.add(c.id);
								combined.push(c);
							}
						}
						if (tail.run_states) {
							Object.assign(extraRunStates, tail.run_states);
						}
					}
					mergedCards = combined;
				}
			}
		}

		const previousProjectCardIds = new Set(
			(cardsByProject[projectId] ?? []).map((entry) => entry.id)
		);
		for (const entry of mergedCards) previousProjectCardIds.add(entry.id);
		cardsByProject = {
			...cardsByProject,
			[projectId]: mergedCards
		};

		if (board.facets) {
			facetsByProject = {
				...facetsByProject,
				[projectId]: mapFacets(board.facets)
			};
			serverBackedByProject = { ...serverBackedByProject, [projectId]: true };
		}
		if (board.pagination) {
			paginationByProject = {
				...paginationByProject,
				[projectId]: board.pagination
			};
		}

		const nextRunStates: Record<string, ApiCardRunState> = {};
		for (const [id, state] of Object.entries(runStates)) {
			if (!previousProjectCardIds.has(id)) {
				nextRunStates[id] = state;
			}
		}
		for (const [id, state] of Object.entries(board.run_states ?? {})) {
			nextRunStates[id] = state;
		}
		for (const [id, state] of Object.entries(extraRunStates)) {
			nextRunStates[id] = state;
		}
		runStates = nextRunStates;
		loadedBoards = { ...loadedBoards, [projectId]: true };
	} catch (err) {
		if (isAbortError(err)) return;
		console.warn('[kanban] failed to load project board:', err);
		loadedBoards = { ...loadedBoards, [projectId]: true };
	} finally {
		if (boardAborts.get(projectId) === ctrl) {
			boardAborts.delete(projectId);
			loadingBoards = { ...loadingBoards, [projectId]: false };
			boardQueryLoading = { ...boardQueryLoading, [projectId]: false };
		}
	}
}

async function loadMoreColumn(projectId: string, status: KanbanStatus): Promise<void> {
	if (!browser || !projectId) return;
	const key = `${projectId}:${status}`;
	if (loadingColumnMore[key]) return;
	const currentCards = cardsByProject[projectId] ?? [];
	const currentStatusCount = currentCards.filter((c) => c.status === status).length;
	const facetTotal = facetsByProject[projectId]?.statusCounts[status];
	if (facetTotal !== undefined && currentStatusCount >= facetTotal) return;

	loadingColumnMore = { ...loadingColumnMore, [key]: true };
	const isTerminal = status === 'done' || status === 'failed' || status === 'cancelled';
	try {
		const board = await kanbanApi.getProject(projectId, {
			compact: true,
			status,
			priority: priorityFilter ?? undefined,
			assignee: assigneeFilter ? toApiActor(assigneeFilter) : undefined,
			q: search.trim() || undefined,
			sort: isTerminal ? 'updated_at' : 'priority',
			dir: isTerminal ? 'desc' : 'asc',
			limit: BOARD_COLUMN_PAGE_SIZE,
			offset: currentStatusCount
		});
		const incoming = (board.cards ?? []).map(mapCard).map(mergeSelectedDetail);
		const seen = new Set(currentCards.map((c) => c.id));
		const next = [...currentCards];
		for (const c of incoming) {
			if (!seen.has(c.id)) {
				seen.add(c.id);
				next.push(c);
			}
		}
		cardsByProject = { ...cardsByProject, [projectId]: next };
		const nextColCount = next.filter((c) => c.status === status).length;
		if (nextColCount > BOARD_COLUMN_PAGE_SIZE) {
			expandedColumnLimits = {
				...expandedColumnLimits,
				[projectId]: {
					...(expandedColumnLimits[projectId] ?? {}),
					[status]: Math.min(nextColCount, MAX_PRESERVED_COLUMN_DEPTH)
				}
			};
		}
		if (board.run_states) {
			runStates = { ...runStates, ...board.run_states };
		}
	} catch (err) {
		if (!isAbortError(err)) {
			console.warn('[kanban] failed to load more column cards:', err);
		}
	} finally {
		loadingColumnMore = { ...loadingColumnMore, [key]: false };
	}
}

let overviewInFlight: Promise<void> | null = null;

async function fetchOverview(spotlightLimit = 12): Promise<void> {
	if (!browser) return;
	if (overviewInFlight) return overviewInFlight;
	const run = (async () => {
		const [, overviewRes] = await Promise.all([
			fetchProjects({ limit: DEFAULT_PROJECTS_PAGE_SIZE }),
			kanbanApi.getOverview(spotlightLimit).catch(() => null)
		]);
		if (overviewRes) {
			overviewCounts = overviewRes.counts;
			overviewSpotlight = (overviewRes.spotlight_cards ?? []).map(mapCard);
			if (overviewRes.run_states) {
				runStates = { ...runStates, ...overviewRes.run_states };
			}
			return;
		}
		// Backwards-compatible fallback when talking to an older daemon without /overview.
		await Promise.all(projects.slice(0, 4).map((p) => fetchProjectBoard(p.id)));
	})();
	overviewInFlight = run;
	try {
		await run;
	} finally {
		if (overviewInFlight === run) {
			overviewInFlight = null;
		}
	}
}

async function fetchCardDetail(cardId: string): Promise<void> {
	if (!browser || !cardId) return;
	try {
		const detail = await kanbanApi.getCard(cardId);
		const card = mapCard(detail.card);
		if (selectedCardId === card.id) {
			selectedCardDetail = card;
		}
		upsertCardLocal(card);
		commentsByCard = { ...commentsByCard, [card.id]: detail.comments ?? [] };
		statusHistoryByCard = { ...statusHistoryByCard, [card.id]: detail.status_history ?? [] };
		const rs = detail.run_state;
		const hasActiveState = Boolean(
			rs &&
			(rs.running ||
				rs.queued ||
				rs.waiting_offline ||
				rs.last_error ||
				(rs.pending_approvals && rs.pending_approvals.length > 0))
		);
		if (hasActiveState && rs) {
			runStates = { ...runStates, [card.id]: rs };
		} else if (card.id in runStates) {
			const next = { ...runStates };
			delete next[card.id];
			runStates = next;
		}
	} catch (err) {
		console.warn('[kanban] failed to load card detail:', err);
	}
}

async function hydrate(projectId?: string, opts?: FetchBoardOptions) {
	if (!browser) return;
	if (projectId) {
		activeProjectId = projectId;
		await Promise.all([
			fetchProjects({ includeId: projectId, limit: DEFAULT_PROJECTS_PAGE_SIZE }),
			fetchProjectBoard(projectId, opts)
		]);
		return;
	}
	await fetchOverview();
}

function selectProject(id: string, opts?: FetchBoardOptions) {
	activeProjectId = id;
	assigneeFilter = null;
	statusFilter = null;
	priorityFilter = null;
	search = '';
	tablePage = 0;
	resetExpandedColumns(id);
	if (selectedCardId) {
		const current =
			selectedCardDetail?.id === selectedCardId ? selectedCardDetail : byId(selectedCardId);
		if (current && current.projectId !== id) {
			selectedCardId = null;
			selectedCardDetail = null;
		}
	}
	void fetchProjectBoard(id, opts);
}

function exitProject() {
	activeProjectId = null;
	selectedCardId = null;
	selectedCardDetail = null;
	assigneeFilter = null;
	statusFilter = null;
	priorityFilter = null;
	search = '';
	tablePage = 0;
	resetExpandedColumns();
}

async function addProject(input: CreateKanbanProjectInput): Promise<KanbanProject | null> {
	const name = input.name.trim();
	if (!name) return null;
	try {
		const created = await kanbanApi.createProject({
			name,
			description: input.description?.trim() ?? '',
			working_dir: input.workingDir?.trim() ?? '',
			color: input.color || PROJECT_COLORS[projects.length % PROJECT_COLORS.length]
		});
		const mapped = mapProject(created);
		projects = [...projects, mapped];
		projectsTotal += 1;
		cardsByProject = { ...cardsByProject, [mapped.id]: [] };
		loadedBoards = { ...loadedBoards, [mapped.id]: true };
		return mapped;
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to create project');
		return null;
	}
}

async function updateProject(
	projectId: string,
	patch: { name?: string; description?: string; workingDir?: string; color?: string }
): Promise<KanbanProject | null> {
	try {
		const updated = await kanbanApi.updateProject(projectId, {
			name: patch.name,
			description: patch.description,
			working_dir: patch.workingDir,
			color: patch.color
		});
		const mapped = mapProject(updated);
		projects = projects.map((p) => (p.id === mapped.id ? { ...p, ...mapped } : p));
		return mapped;
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to update project');
		return null;
	}
}

async function removeProject(id: string) {
	try {
		await kanbanApi.deleteProject(id);
		projects = projects.filter((entry) => entry.id !== id);
		projectsTotal = Math.max(0, projectsTotal - 1);
		const nextCards = { ...cardsByProject };
		delete nextCards[id];
		cardsByProject = nextCards;
		const nextLoaded = { ...loadedBoards };
		delete nextLoaded[id];
		loadedBoards = nextLoaded;
		const nextLoading = { ...loadingBoards };
		delete nextLoading[id];
		loadingBoards = nextLoading;
		const nextFacets = { ...facetsByProject };
		delete nextFacets[id];
		facetsByProject = nextFacets;
		const nextPagination = { ...paginationByProject };
		delete nextPagination[id];
		paginationByProject = nextPagination;
		const nextServerBacked = { ...serverBackedByProject };
		delete nextServerBacked[id];
		serverBackedByProject = nextServerBacked;
		if (activeProjectId === id) {
			activeProjectId = null;
			selectedCardId = null;
			selectedCardDetail = null;
		}
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to delete project');
	}
}

function selectCard(id: string | null) {
	selectedCardId = id;
	if (!id) {
		selectedCardDetail = null;
		return;
	}
	if (selectedCardDetail && selectedCardDetail.id !== id) {
		selectedCardDetail = null;
	}
	void fetchCardDetail(id);
}

function clearSelection() {
	selectedCardId = null;
	selectedCardDetail = null;
}

async function addCard(input: CreateKanbanCardInput): Promise<KanbanCard | null> {
	const title = input.title.trim();
	if (!title) return null;
	const projectId = input.projectId || activeProjectId || projects[0]?.id;
	if (!projectId) return null;

	try {
		const created = await kanbanApi.createCard(projectId, {
			title,
			description: input.description?.trim() ?? '',
			criteria: input.criteria?.trim() ?? '',
			assignee: input.assignee ? toApiActor(input.assignee) : '',
			status: input.status,
			priority: input.priority,
			parent_id: input.parentId ?? undefined,
			blocked_by: input.blockedBy,
			working_dir: input.workingDir
		});
		const mapped = mapCard(created);
		upsertCardLocal(mapped);
		void fetchProjects();
		return mapped;
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to create card');
		return null;
	}
}

function updateCard(
	id: string,
	patch: Partial<
		Pick<
			KanbanCard,
			| 'title'
			| 'description'
			| 'criteria'
			| 'assignee'
			| 'status'
			| 'priority'
			| 'blockedBy'
			| 'resultSummary'
			| 'artifacts'
		>
	>,
	immediate = true
) {
	const target = byId(id);
	if (!target) return;
	const merged: KanbanCard = { ...target, ...patch };
	upsertCardLocal(merged);

	const queued = { ...(pendingCardEdits.get(id) ?? {}), ...patch };
	if (!immediate) {
		pendingCardEdits.set(id, queued);
		return;
	}
	pendingCardEdits.delete(id);
	void flushCardPatch(id, queued);
}

async function flushCardPatch(id: string, patch: Partial<KanbanCard>) {
	try {
		const updated = await kanbanApi.updateCard(id, {
			title: patch.title,
			description: patch.description,
			criteria: patch.criteria,
			assignee: patch.assignee !== undefined ? toApiActor(patch.assignee) : undefined,
			status: patch.status,
			priority: patch.priority,
			blocked_by: patch.blockedBy,
			result_summary: patch.resultSummary,
			artifacts: patch.artifacts
		});
		const mapped = mapCard(updated);
		upsertCardLocal(mapped);
		if (patch.status !== undefined && selectedCardId === id) {
			void fetchCardDetail(id);
		}
		void fetchProjects();
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to update card');
		const card = byId(id);
		if (card) void fetchProjectBoard(card.projectId, { preserveColumnDepth: true });
	}
}

function save() {
	for (const [id, patch] of pendingCardEdits.entries()) {
		pendingCardEdits.delete(id);
		void flushCardPatch(id, patch);
	}
}

function moveCard(id: string, status: KanbanStatus) {
	updateCard(id, { status }, true);
}

function toggleBlocker(cardId: string, blockerId: string) {
	if (cardId === blockerId) return;
	const target = byId(cardId);
	if (!target) return;
	const exists = target.blockedBy.includes(blockerId);
	const next = exists
		? target.blockedBy.filter((entry) => entry !== blockerId)
		: [...target.blockedBy, blockerId];
	updateCard(cardId, { blockedBy: next }, true);
}

function addArtifact(cardId: string, path: string) {
	const clean = path.trim();
	if (!clean) return;
	const target = byId(cardId);
	if (!target || target.artifacts.includes(clean)) return;
	updateCard(cardId, { artifacts: [...target.artifacts, clean] }, true);
}

function removeArtifact(cardId: string, path: string) {
	const target = byId(cardId);
	if (!target) return;
	updateCard(cardId, { artifacts: target.artifacts.filter((entry) => entry !== path) }, true);
}

async function reviewCard(cardId: string, decision: 'approve' | 'request_changes', feedback = '') {
	try {
		const updated = await kanbanApi.reviewCard(cardId, { decision, feedback });
		upsertCardLocal(mapCard(updated));
		void fetchCardDetail(cardId);
		void fetchProjects();
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to submit review');
	}
}

async function addComment(cardId: string, body: string, kind = 'note', targetActor = '') {
	const clean = body.trim();
	if (!clean) return;
	try {
		const cm = await kanbanApi.addComment(cardId, {
			body: clean,
			kind,
			target_actor: targetActor ? toApiActor(targetActor) : ''
		});
		const existing = commentsByCard[cardId] ?? [];
		commentsByCard = { ...commentsByCard, [cardId]: [...existing, cm] };
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to post comment');
	}
}

async function dispatchCard(cardId: string) {
	try {
		await kanbanApi.dispatchCard(cardId);
		toastStore.success('Dispatched to agent');
		void fetchCardDetail(cardId);
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to dispatch card');
	}
}

async function stopCard(cardId: string) {
	try {
		await kanbanApi.stopCard(cardId);
		void fetchCardDetail(cardId);
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to stop card run');
	}
}

async function startOfflineAgent(cardId: string, agentName: string) {
	try {
		await serverApi.start(agentName);
		await agentSelection.load(true);
		await dispatchCard(cardId);
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to start agent');
	}
}

async function decideApproval(
	cardId: string,
	agent: string,
	approvalId: string,
	decision: ApprovalDecision
) {
	try {
		await chatStore.decide(agent, approvalId, decision);
		approvalQueue.resolved({ approval_id: approvalId });
		const cur = runStates[cardId];
		if (cur?.pending_approvals?.length) {
			const nextPending = cur.pending_approvals.filter((item) => item.approval_id !== approvalId);
			runStates = {
				...runStates,
				[cardId]: {
					...cur,
					pending_approvals: nextPending.length > 0 ? nextPending : undefined
				}
			};
		}
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to submit approval decision');
	}
}

const pendingApprovalsByProjectMap = $derived.by(() => {
	const map = new Map<string, Array<{ card: KanbanCard; approval: KanbanCardPendingApproval }>>();
	for (const [cardId, state] of Object.entries(runStates)) {
		const pending = state?.pending_approvals;
		if (!pending?.length) continue;
		const card = cardByIdMap.get(cardId);
		if (!card) continue;
		let list = map.get(card.projectId);
		if (!list) {
			list = [];
			map.set(card.projectId, list);
		}
		for (const approval of pending) {
			list.push({ card, approval });
		}
	}
	return map;
});

const EMPTY_APPROVALS: Array<{ card: KanbanCard; approval: KanbanCardPendingApproval }> = [];

function pendingApprovalsForProject(
	projectId: string
): Array<{ card: KanbanCard; approval: KanbanCardPendingApproval }> {
	if (!projectId) return EMPTY_APPROVALS;
	return pendingApprovalsByProjectMap.get(projectId) ?? EMPTY_APPROVALS;
}

export type KanbanPendingApprovalItem = {
	card: KanbanCard | undefined;
	cardId: string;
	projectId: string;
	projectName: string;
	approval: KanbanCardPendingApproval;
};

function allPendingApprovals(): KanbanPendingApprovalItem[] {
	const list: KanbanPendingApprovalItem[] = [];
	for (const [cardId, state] of Object.entries(runStates)) {
		const pending = state?.pending_approvals;
		if (!pending?.length) continue;
		const card = byId(cardId);
		for (const approval of pending) {
			const projectId = card?.projectId || approval.project_id || '';
			const projectName = projectById(projectId)?.name || card?.projectRef || '';
			list.push({
				card,
				cardId: card?.id || approval.card_id || cardId,
				projectId,
				projectName,
				approval
			});
		}
	}
	return list;
}

async function removeCard(id: string) {
	const existing = byId(id);
	try {
		await kanbanApi.deleteCard(id);
		if (existing) {
			const list = cardsByProject[existing.projectId] ?? [];
			cardsByProject = {
				...cardsByProject,
				[existing.projectId]: list.filter((entry) => entry.id !== id)
			};
		}
		if (selectedCardId === id) selectedCardId = null;
		void fetchProjects();
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to delete card');
	}
}

function flushSSERefresh() {
	sseFlushTimer = null;
	const refreshProjects = sseNeedsProjects;
	const refreshSelected = sseNeedsSelectedCard;
	const dirtyProjects = [...sseDirtyProjects];
	sseNeedsProjects = false;
	sseNeedsSelectedCard = false;
	sseDirtyProjects.clear();

	if (refreshProjects && loaded) {
		if (!activeProjectId && overviewCounts) {
			void fetchOverview();
		} else {
			void fetchProjects();
		}
	}
	for (const projectId of dirtyProjects) {
		if (projectId === activeProjectId || cardsByProject[projectId]) {
			void fetchProjectBoard(projectId, { preserveColumnDepth: true });
		}
	}
	if (refreshSelected && selectedCardId) {
		void fetchCardDetail(selectedCardId);
	}
}

function handleSSE(payload: unknown) {
	const data = payload as {
		kind?: string;
		project_id?: string;
		card_id?: string;
		run_state?: ApiCardRunState;
	} | null;
	if (!data) return;
	if (data.kind === 'card.run_state' && data.card_id && data.run_state) {
		runStates = { ...runStates, [data.card_id]: data.run_state };
		if (data.run_state.running && !byId(data.card_id)) {
			void fetchCardDetail(data.card_id);
		}
		return;
	}
	if (loaded) {
		sseNeedsProjects = true;
	}
	const targetProject = data.project_id || activeProjectId;
	if (targetProject && (targetProject === activeProjectId || cardsByProject[targetProject])) {
		sseDirtyProjects.add(targetProject);
	}
	if (selectedCardId && (!data.card_id || data.card_id === selectedCardId)) {
		sseNeedsSelectedCard = true;
	}
	if (sseFlushTimer === null) {
		sseFlushTimer = setTimeout(flushSSERefresh, SSE_COALESCE_MS);
	}
}

export const kanbanStore = {
	get projects() {
		return projects;
	},
	get projectsTotal() {
		return projectsTotal || projects.length;
	},
	get projectsHasMore() {
		return projectsHasMore;
	},
	get projectsSearch() {
		return projectsSearch;
	},
	get loadingMoreProjects() {
		return loadingMoreProjects;
	},
	get overviewCounts() {
		return overviewCounts;
	},
	get overviewSpotlight() {
		return overviewSpotlight;
	},
	get activeProjectId() {
		return activeProjectId;
	},
	get activeProject() {
		return projectById(activeProjectId);
	},
	get cards() {
		return allCards();
	},
	get activeCards() {
		return cardsForProject(activeProjectId);
	},
	get loading() {
		return loading;
	},
	get loaded() {
		return loaded;
	},
	get selectedCardId() {
		return selectedCardId;
	},
	get selectedCard() {
		if (!selectedCardId) return undefined;
		const listed = byId(selectedCardId);
		if (selectedCardDetail && selectedCardDetail.id === selectedCardId) {
			return listed
				? {
						...selectedCardDetail,
						status: listed.status,
						priority: listed.priority,
						assignee: listed.assignee,
						title: listed.title
					}
				: selectedCardDetail;
		}
		return listed;
	},
	get search() {
		return search;
	},
	get assigneeFilter() {
		return assigneeFilter;
	},
	get statusFilter() {
		return statusFilter;
	},
	get priorityFilter() {
		return priorityFilter;
	},
	get showOutcomes() {
		return showOutcomes;
	},
	get activeViewMode() {
		return activeViewMode;
	},
	get tablePage() {
		return tablePage;
	},
	get tablePageSize() {
		return tablePageSize;
	},
	get tableSortKey() {
		return tableSortKey;
	},
	get tableSortDir() {
		return tableSortDir;
	},
	get pendingApprovals() {
		return allPendingApprovals();
	},
	get pendingApprovalCount() {
		return allPendingApprovals().length;
	},
	get runStates() {
		return runStates;
	},
	projectById,
	cardsForProject,
	facetsForProject,
	paginationForProject,
	isBoardLoaded,
	isBoardLoading,
	isBoardQueryLoading,
	isServerBacked,
	isLoadingColumnMore,
	selectProject,
	exitProject,
	addProject,
	updateProject,
	removeProject,
	byId,
	subtasksOf,
	runStateOf,
	commentsOf,
	statusHistoryOf,
	isDelegationValid,
	selectCard,
	clearSelection,
	setProjectsSearch: (value: string) => {
		projectsSearch = value;
	},
	setSearch: (value: string) => {
		search = value;
		tablePage = 0;
		resetExpandedColumns(activeProjectId ?? undefined);
	},
	setAssigneeFilter: (actorId: string | null) => {
		assigneeFilter = assigneeFilter === actorId ? null : actorId;
		tablePage = 0;
		resetExpandedColumns(activeProjectId ?? undefined);
	},
	clearAssigneeFilter: () => {
		assigneeFilter = null;
		tablePage = 0;
		resetExpandedColumns(activeProjectId ?? undefined);
	},
	setStatusFilter: (status: KanbanStatus | null) => {
		statusFilter = status;
		tablePage = 0;
		resetExpandedColumns(activeProjectId ?? undefined);
	},
	toggleStatusFilter: (status: KanbanStatus) => {
		statusFilter = statusFilter === status ? null : status;
		tablePage = 0;
		resetExpandedColumns(activeProjectId ?? undefined);
	},
	clearStatusFilter: () => {
		statusFilter = null;
		tablePage = 0;
		resetExpandedColumns(activeProjectId ?? undefined);
	},
	setPriorityFilter: (priority: KanbanPriority | null) => {
		priorityFilter = priority;
		tablePage = 0;
		resetExpandedColumns(activeProjectId ?? undefined);
	},
	togglePriorityFilter: (priority: KanbanPriority) => {
		priorityFilter = priorityFilter === priority ? null : priority;
		tablePage = 0;
		resetExpandedColumns(activeProjectId ?? undefined);
	},
	clearPriorityFilter: () => {
		priorityFilter = null;
		tablePage = 0;
		resetExpandedColumns(activeProjectId ?? undefined);
	},
	toggleOutcomes: () => {
		showOutcomes = !showOutcomes;
		tablePage = 0;
		resetExpandedColumns(activeProjectId ?? undefined);
	},
	setActiveViewMode: (mode: KanbanViewMode) => {
		if (activeViewMode !== mode) {
			activeViewMode = mode;
			resetExpandedColumns(activeProjectId ?? undefined);
		}
	},
	setTablePage: (page: number) => {
		tablePage = Math.max(0, page);
	},
	setTablePageSize: (size: number) => {
		tablePageSize = Math.max(10, Math.min(200, size));
		tablePage = 0;
	},
	setTableSort: (key: KanbanSortKey, dir: KanbanSortDir) => {
		tableSortKey = key;
		tableSortDir = dir;
		tablePage = 0;
	},
	addCard,
	updateCard,
	moveCard,
	toggleBlocker,
	addArtifact,
	removeArtifact,
	reviewCard,
	addComment,
	dispatchCard,
	stopCard,
	startOfflineAgent,
	decideApproval,
	pendingApprovalsForProject,
	removeCard,
	hydrate,
	fetchOverview,
	fetchProjects,
	loadMoreProjects,
	fetchProjectBoard,
	loadMoreColumn,
	handleSSE,
	save
};
