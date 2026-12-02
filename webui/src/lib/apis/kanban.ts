import { client } from './client';

export type ApiKanbanStatus =
	| 'backlog'
	| 'todo'
	| 'in_progress'
	| 'blocked'
	| 'review'
	| 'done'
	| 'failed'
	| 'cancelled';

export type ApiKanbanPriority = 'low' | 'medium' | 'high' | 'urgent';

export interface ApiKanbanStatusHistoryEntry {
	id: number;
	card_seq: number;
	card_id: string;
	from_status?: ApiKanbanStatus | '';
	to_status: ApiKanbanStatus;
	actor: string;
	note?: string;
	created_at: string;
}

export interface ApiOriginChatRef {
	agent: string;
	channel: string;
	conversation_id?: string;
	to?: string;
	topic_id?: string;
	chat_type?: string;
	user_id?: number;
}

export interface ApiKanbanProject {
	id: string;
	name: string;
	description: string;
	working_dir?: string;
	color: string;
	is_default: boolean;
	card_counts?: Record<string, number>;
	total_cards?: number;
	assignees?: string[];
	created_at: string;
	updated_at: string;
}

export interface ApiKanbanCard {
	seq: number;
	id: string;
	project_id: string;
	parent_id?: string;
	parent_seq?: number;
	depth: number;
	title: string;
	description: string;
	criteria: string;
	creator: string;
	assignee: string;
	status: ApiKanbanStatus;
	priority?: ApiKanbanPriority;
	project_ref?: string;
	working_dir?: string;
	origin_chat?: ApiOriginChatRef;
	blocked_by: string[];
	result_summary: string;
	artifacts: string[];
	review_feedback?: string;
	review_rounds: number;
	execution_conv_id?: string;
	execution_agent?: string;
	assignment_epoch: number;
	version: number;
	created_at: string;
	updated_at: string;
}

export interface ApiKanbanComment {
	id: string;
	card_seq: number;
	card_id: string;
	author: string;
	target_actor?: string;
	kind: 'note' | 'question' | 'answer' | 'system' | string;
	body: string;
	created_at: string;
}

export interface ApiCardPendingApproval {
	approval_id: string;
	card_id: string;
	project_id: string;
	agent: string;
	conversation_id?: string;
	run_id?: string;
	tool_name: string;
	action?: string;
	args_summary?: string;
	args?: string;
	subagent?: string;
}

export interface ApiCardRunState {
	running: boolean;
	queued?: boolean;
	agent?: string;
	conversation_id?: string;
	trigger_type?: string;
	request_id?: string;
	waiting_offline?: boolean;
	retry_count?: number;
	max_retries?: number;
	next_retry_at?: string;
	last_error?: string;
	pending_approvals?: ApiCardPendingApproval[];
}

export interface ApiProjectBoard {
	project: ApiKanbanProject;
	cards: ApiKanbanCard[];
	run_states: Record<string, ApiCardRunState>;
}

export interface ApiCardDetail {
	card: ApiKanbanCard;
	parent?: ApiKanbanCard;
	subtasks: ApiKanbanCard[];
	blocks: string[];
	comments: ApiKanbanComment[];
	status_history?: ApiKanbanStatusHistoryEntry[];
	run_state: ApiCardRunState;
}

function cardPath(cardId: string, suffix = ''): string {
	const cleaned = cardId.replace(/^#/, '');
	return `/cockpit/kanban/cards/${encodeURIComponent(cleaned)}${suffix}`;
}

export const kanbanApi = {
	listProjects: () => client<{ projects: ApiKanbanProject[] }>('/cockpit/kanban/projects'),
	createProject: (payload: {
		name: string;
		description?: string;
		working_dir?: string;
		color?: string;
	}) =>
		client<ApiKanbanProject>('/cockpit/kanban/projects', {
			method: 'POST',
			body: payload
		}),
	getProject: (projectId: string) =>
		client<ApiProjectBoard>(`/cockpit/kanban/projects/${encodeURIComponent(projectId)}`),
	updateProject: (
		projectId: string,
		payload: { name?: string; description?: string; working_dir?: string; color?: string }
	) =>
		client<ApiKanbanProject>(`/cockpit/kanban/projects/${encodeURIComponent(projectId)}`, {
			method: 'PATCH',
			body: payload
		}),
	deleteProject: (projectId: string) =>
		client<{ ok: boolean }>(`/cockpit/kanban/projects/${encodeURIComponent(projectId)}`, {
			method: 'DELETE'
		}),
	createCard: (
		projectId: string,
		payload: {
			title: string;
			description?: string;
			criteria?: string;
			assignee?: string;
			status?: ApiKanbanStatus;
			priority?: ApiKanbanPriority;
			parent_id?: string;
			blocked_by?: string[];
			working_dir?: string;
		}
	) =>
		client<ApiKanbanCard>(`/cockpit/kanban/projects/${encodeURIComponent(projectId)}/cards`, {
			method: 'POST',
			body: payload
		}),
	getCard: (cardId: string) => client<ApiCardDetail>(cardPath(cardId)),
	updateCard: (
		cardId: string,
		payload: {
			title?: string;
			description?: string;
			criteria?: string;
			assignee?: string;
			status?: ApiKanbanStatus;
			priority?: ApiKanbanPriority;
			blocked_by?: string[];
			result_summary?: string;
			artifacts?: string[];
		}
	) =>
		client<ApiKanbanCard>(cardPath(cardId), {
			method: 'PATCH',
			body: payload
		}),
	deleteCard: (cardId: string) => client<{ ok: boolean }>(cardPath(cardId), { method: 'DELETE' }),
	reviewCard: (
		cardId: string,
		payload: { decision: 'approve' | 'request_changes'; feedback?: string }
	) =>
		client<ApiKanbanCard>(cardPath(cardId, '/review'), {
			method: 'POST',
			body: payload
		}),
	addComment: (cardId: string, payload: { body: string; kind?: string; target_actor?: string }) =>
		client<ApiKanbanComment>(cardPath(cardId, '/comments'), {
			method: 'POST',
			body: payload
		}),
	dispatchCard: (cardId: string) =>
		client<{ ok: boolean }>(cardPath(cardId, '/dispatch'), { method: 'POST' }),
	stopCard: (cardId: string) =>
		client<{ stopped: boolean }>(cardPath(cardId, '/stop'), { method: 'POST' })
};
