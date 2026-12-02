import { browser } from '$app/environment';
import {
	kanbanApi,
	type ApiCardPendingApproval,
	type ApiCardRunState,
	type ApiKanbanCard,
	type ApiKanbanComment,
	type ApiKanbanPriority,
	type ApiKanbanProject,
	type ApiKanbanStatus,
	type ApiKanbanStatusHistoryEntry,
	type ApiOriginChatRef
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
	resultSummary: string;
	artifacts: string[];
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
		resultSummary: c.result_summary ?? '',
		artifacts: c.artifacts ?? [],
		reviewFeedback: c.review_feedback ?? '',
		reviewRounds: c.review_rounds ?? 0,
		executionConvId: c.execution_conv_id ?? '',
		executionAgent: c.execution_agent ?? '',
		createdAt: c.created_at,
		updatedAt: c.updated_at
	};
}

let projects = $state<KanbanProject[]>([]);
let cardsByProject = $state<Record<string, KanbanCard[]>>({});
let runStates = $state<Record<string, KanbanCardRunState>>({});
let commentsByCard = $state<Record<string, KanbanComment[]>>({});
let statusHistoryByCard = $state<Record<string, KanbanStatusHistoryEntry[]>>({});
let activeProjectId = $state<string | null>(null);
let selectedCardId = $state<string | null>(null);
let search = $state('');
let assigneeFilter = $state<string | null>(null);
let statusFilter = $state<KanbanStatus | null>(null);
let priorityFilter = $state<KanbanPriority | null>(null);
let showOutcomes = $state(false);
let loading = $state(false);
let loaded = $state(false);
let loadedBoards = $state<Record<string, boolean>>({});
let loadingBoards = $state<Record<string, boolean>>({});

let projectsInFlight: Promise<void> | null = null;
const boardInFlight = new Map<string, Promise<void>>();
const pendingCardEdits = new Map<string, Partial<KanbanCard>>();

function allCards(): KanbanCard[] {
	const merged: KanbanCard[] = [];
	for (const list of Object.values(cardsByProject)) {
		merged.push(...list);
	}
	return merged;
}

function projectById(id: string | null): KanbanProject | undefined {
	if (!id) return undefined;
	return projects.find((entry) => entry.id === id);
}

function cardsForProject(projectId: string | null): KanbanCard[] {
	if (!projectId) return [];
	return cardsByProject[projectId] ?? [];
}

function byId(id: string | null): KanbanCard | undefined {
	if (!id) return undefined;
	for (const list of Object.values(cardsByProject)) {
		const found = list.find((entry) => entry.id === id);
		if (found) return found;
	}
	return undefined;
}

function subtasksOf(parentId: string): KanbanCard[] {
	return allCards().filter((entry) => entry.parentId === parentId);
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

function upsertCardLocal(card: KanbanCard) {
	const current = cardsByProject[card.projectId] ?? [];
	const idx = current.findIndex((entry) => entry.id === card.id);
	const next =
		idx >= 0 ? current.map((entry, i) => (i === idx ? card : entry)) : [card, ...current];
	cardsByProject = { ...cardsByProject, [card.projectId]: next };
}

function isBoardLoaded(projectId: string | null): boolean {
	if (!projectId) return false;
	return Boolean(loadedBoards[projectId]);
}

function isBoardLoading(projectId: string | null): boolean {
	if (!projectId) return false;
	return Boolean(loadingBoards[projectId]);
}

async function fetchProjects(): Promise<void> {
	if (!browser) return;
	if (projectsInFlight) return projectsInFlight;
	loading = true;
	const task = (async () => {
		try {
			const res = await kanbanApi.listProjects();
			projects = (res.projects ?? []).map(mapProject);
		} catch (err) {
			console.warn('[kanban] failed to load projects:', err);
		} finally {
			loaded = true;
			loading = false;
			projectsInFlight = null;
		}
	})();
	projectsInFlight = task;
	return task;
}

async function fetchProjectBoard(projectId: string): Promise<void> {
	if (!browser || !projectId) return;
	const existing = boardInFlight.get(projectId);
	if (existing) return existing;
	loadingBoards = { ...loadingBoards, [projectId]: true };
	const task = (async () => {
		try {
			const board = await kanbanApi.getProject(projectId);
			const mapped = mapProject(board.project);
			const mappedCards = (board.cards ?? []).map(mapCard);
			const counts: Record<string, number> = {};
			const assignees = new Set<string>();
			for (const c of mappedCards) {
				counts[c.status] = (counts[c.status] ?? 0) + 1;
				if (c.assignee) assignees.add(c.assignee);
			}
			mapped.cardCounts = counts;
			mapped.totalCards = mappedCards.length;
			mapped.assignees = [...assignees];
			const existingIdx = projects.findIndex((p) => p.id === mapped.id);
			if (existingIdx >= 0) {
				projects = projects.map((p, i) => (i === existingIdx ? mapped : p));
			} else {
				projects = [...projects, mapped];
			}
			const previousProjectCardIds = new Set(
				(cardsByProject[projectId] ?? []).map((entry) => entry.id)
			);
			for (const entry of mappedCards) previousProjectCardIds.add(entry.id);
			cardsByProject = {
				...cardsByProject,
				[projectId]: mappedCards
			};
			const nextRunStates: Record<string, ApiCardRunState> = {};
			for (const [id, state] of Object.entries(runStates)) {
				if (!previousProjectCardIds.has(id)) {
					nextRunStates[id] = state;
				}
			}
			for (const [id, state] of Object.entries(board.run_states ?? {})) {
				nextRunStates[id] = state;
			}
			runStates = nextRunStates;
		} catch (err) {
			console.warn('[kanban] failed to load project board:', err);
		} finally {
			loadedBoards = { ...loadedBoards, [projectId]: true };
			loadingBoards = { ...loadingBoards, [projectId]: false };
			boardInFlight.delete(projectId);
		}
	})();
	boardInFlight.set(projectId, task);
	return task;
}

async function fetchCardDetail(cardId: string): Promise<void> {
	if (!browser || !cardId) return;
	try {
		const detail = await kanbanApi.getCard(cardId);
		const card = mapCard(detail.card);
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

async function hydrate(projectId?: string) {
	if (!browser) return;
	if (projectId) {
		activeProjectId = projectId;
		await Promise.all([fetchProjects(), fetchProjectBoard(projectId)]);
		return;
	}
	await fetchProjects();
	// Preload default/first few boards for Overview spotlight without hammering.
	await Promise.all(projects.slice(0, 4).map((p) => fetchProjectBoard(p.id)));
}

function selectProject(id: string) {
	activeProjectId = id;
	assigneeFilter = null;
	statusFilter = null;
	priorityFilter = null;
	search = '';
	if (selectedCardId) {
		const current = byId(selectedCardId);
		if (current && current.projectId !== id) selectedCardId = null;
	}
	void fetchProjectBoard(id);
}

function exitProject() {
	activeProjectId = null;
	selectedCardId = null;
	assigneeFilter = null;
	statusFilter = null;
	priorityFilter = null;
	search = '';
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
		const nextCards = { ...cardsByProject };
		delete nextCards[id];
		cardsByProject = nextCards;
		const nextLoaded = { ...loadedBoards };
		delete nextLoaded[id];
		loadedBoards = nextLoaded;
		const nextLoading = { ...loadingBoards };
		delete nextLoading[id];
		loadingBoards = nextLoading;
		if (activeProjectId === id) {
			activeProjectId = null;
			selectedCardId = null;
		}
	} catch (err) {
		toastStore.error(err instanceof Error ? err.message : 'Failed to delete project');
	}
}

function selectCard(id: string | null) {
	selectedCardId = id;
	if (id) void fetchCardDetail(id);
}

function clearSelection() {
	selectedCardId = null;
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
		if (card) void fetchProjectBoard(card.projectId);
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

function pendingApprovalsForProject(
	projectId: string
): Array<{ card: KanbanCard; approval: KanbanCardPendingApproval }> {
	const list: Array<{ card: KanbanCard; approval: KanbanCardPendingApproval }> = [];
	for (const card of cardsForProject(projectId)) {
		const pending = runStates[card.id]?.pending_approvals;
		if (!pending?.length) continue;
		for (const approval of pending) {
			list.push({ card, approval });
		}
	}
	return list;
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
		void fetchProjects();
	}
	const targetProject = data.project_id || activeProjectId;
	if (targetProject && (targetProject === activeProjectId || cardsByProject[targetProject])) {
		void fetchProjectBoard(targetProject);
	}
	if (selectedCardId && (!data.card_id || data.card_id === selectedCardId)) {
		void fetchCardDetail(selectedCardId);
	}
}

export const kanbanStore = {
	get projects() {
		return projects;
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
		return byId(selectedCardId);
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
	isBoardLoaded,
	isBoardLoading,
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
	setSearch: (value: string) => {
		search = value;
	},
	setAssigneeFilter: (actorId: string | null) => {
		assigneeFilter = assigneeFilter === actorId ? null : actorId;
	},
	clearAssigneeFilter: () => {
		assigneeFilter = null;
	},
	setStatusFilter: (status: KanbanStatus | null) => {
		statusFilter = status;
	},
	toggleStatusFilter: (status: KanbanStatus) => {
		statusFilter = statusFilter === status ? null : status;
	},
	clearStatusFilter: () => {
		statusFilter = null;
	},
	setPriorityFilter: (priority: KanbanPriority | null) => {
		priorityFilter = priority;
	},
	togglePriorityFilter: (priority: KanbanPriority) => {
		priorityFilter = priorityFilter === priority ? null : priority;
	},
	clearPriorityFilter: () => {
		priorityFilter = null;
	},
	toggleOutcomes: () => {
		showOutcomes = !showOutcomes;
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
	fetchProjects,
	fetchProjectBoard,
	handleSSE,
	save
};
