import { agentActivity } from '$lib/stores/agentActivity.svelte';
import { approvalQueue } from '$lib/stores/approvalQueue.svelte';
import { chatRuns } from '$lib/stores/chatRuns.svelte';
import { groupsStore } from '$lib/stores/groups.svelte';
import { kanbanStore } from '$lib/stores/kanban.svelte';
import { agentSelection } from '$lib/stores/selectedAgent.svelte';

export type AgentWorkStatus = 'working' | 'approval' | 'idle' | 'stopped';

export type ActiveKanbanCardRun = {
	projectId?: string;
	cardId: string;
	cardSeq?: number;
	cardTitle?: string;
	/** UI actor id of the card creator ('user' or 'agent:<name>'). */
	cardCreator?: string;
	conversationId?: string;
	running: boolean;
	approvalCount: number;
};

export type AgentActivity = {
	status: AgentWorkStatus;
	source?: 'kanban' | 'chat' | 'group' | 'approval';
	projectId?: string;
	cardId?: string;
	cardSeq?: number;
	cardTitle?: string;
	/** UI actor id of the card creator ('user' or 'agent:<name>') when running a Kanban card. */
	cardCreator?: string;
	/** All active Kanban cards currently running or awaiting approval on this agent. */
	activeCards: ActiveKanbanCardRun[];
	approvalCount: number;
};

/**
 * Resolves an agent's live work status from all real-time control-plane stores:
 * Kanban autonomous runs (including parallel cards), pending tool approvals,
 * active DM/Cockpit chat runs, active Group chat turns, and live bot SSE activity.
 */
export function resolveAgentActivity(agentName: string): AgentActivity {
	const info = agentSelection.agents.find((entry) => entry.name === agentName);
	if (!info?.running) {
		return { status: 'stopped', activeCards: [], approvalCount: 0 };
	}

	const activeCards: ActiveKanbanCardRun[] = [];
	let kanbanApprovalCount = 0;

	for (const [cardId, state] of Object.entries(kanbanStore.runStates)) {
		if (!state) continue;
		const matchingPending = (state.pending_approvals ?? []).filter(
			(item) => item.agent === agentName
		);
		const isRunningHere = Boolean(state.running && state.agent === agentName);
		if (!isRunningHere && matchingPending.length === 0) continue;

		kanbanApprovalCount += matchingPending.length;
		const card = kanbanStore.byId(cardId);
		const executionOwnedByAgent = Boolean(
			card &&
			(card.executionAgent === agentName ||
				(!card.executionAgent && card.assignee === `agent:${agentName}`))
		);
		const convId =
			state.conversation_id ||
			matchingPending.find((item) => item.conversation_id)?.conversation_id ||
			(executionOwnedByAgent ? card?.executionConvId : undefined) ||
			undefined;

		activeCards.push({
			projectId: card?.projectId || matchingPending[0]?.project_id,
			cardId,
			cardSeq: card?.seq,
			cardTitle: card?.title,
			cardCreator: card?.creator,
			conversationId: convId,
			running: isRunningHere,
			approvalCount: matchingPending.length
		});
	}

	// Prioritize cards awaiting approval, then oldest card sequence first for stable order.
	activeCards.sort(
		(a, b) =>
			b.approvalCount - a.approvalCount ||
			(a.cardSeq ?? Number.MAX_SAFE_INTEGER) - (b.cardSeq ?? Number.MAX_SAFE_INTEGER) ||
			a.cardId.localeCompare(b.cardId)
	);

	const primary = activeCards[0];
	const queueApprovals = approvalQueue.list(agentName).length;
	const approvalCount = Math.max(queueApprovals, kanbanApprovalCount);

	if (approvalCount > 0) {
		return {
			status: 'approval',
			source: 'approval',
			projectId: primary?.projectId,
			cardId: primary?.cardId,
			cardSeq: primary?.cardSeq,
			cardTitle: primary?.cardTitle,
			cardCreator: primary?.cardCreator,
			activeCards,
			approvalCount
		};
	}

	if (activeCards.length > 0) {
		return {
			status: 'working',
			source: 'kanban',
			projectId: primary?.projectId,
			cardId: primary?.cardId,
			cardSeq: primary?.cardSeq,
			cardTitle: primary?.cardTitle,
			cardCreator: primary?.cardCreator,
			activeCards,
			approvalCount: 0
		};
	}

	if (chatRuns.all().some((run) => run.streaming && run.agent === agentName)) {
		return { status: 'working', source: 'chat', activeCards: [], approvalCount: 0 };
	}

	if (groupsStore.groups.some((group) => group.running && group.current_agent === agentName)) {
		return { status: 'working', source: 'group', activeCards: [], approvalCount: 0 };
	}

	const live = agentActivity.get(agentName);
	if (live?.busy) {
		const source =
			live.trigger === 'kanban' || live.scope.startsWith('kanban:')
				? 'kanban'
				: live.scope.startsWith('group:')
					? 'group'
					: 'chat';
		return { status: 'working', source, activeCards: [], approvalCount: 0 };
	}

	return { status: 'idle', activeCards: [], approvalCount: 0 };
}
