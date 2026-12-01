import { agentActivity } from '$lib/stores/agentActivity.svelte';
import { approvalQueue } from '$lib/stores/approvalQueue.svelte';
import { chatRuns } from '$lib/stores/chatRuns.svelte';
import { groupsStore } from '$lib/stores/groups.svelte';
import { kanbanStore } from '$lib/stores/kanban.svelte';
import { agentSelection } from '$lib/stores/selectedAgent.svelte';

export type AgentWorkStatus = 'working' | 'approval' | 'idle' | 'stopped';

export type AgentActivity = {
	status: AgentWorkStatus;
	source?: 'kanban' | 'chat' | 'group' | 'approval';
	cardId?: string;
	cardSeq?: number;
	cardTitle?: string;
	/** UI actor id of the card creator ('user' or 'agent:<name>') when running a Kanban card. */
	cardCreator?: string;
	approvalCount: number;
};

/**
 * Resolves an agent's live work status from all real-time control-plane stores:
 * Kanban autonomous runs, pending tool approvals, active DM/Cockpit chat runs,
 * and active Group chat turns.
 */
export function resolveAgentActivity(agentName: string): AgentActivity {
	const info = agentSelection.agents.find((entry) => entry.name === agentName);
	if (!info?.running) {
		return { status: 'stopped', approvalCount: 0 };
	}

	let activeCardId: string | undefined;
	let activeCardSeq: number | undefined;
	let activeCardTitle: string | undefined;
	let activeCardCreator: string | undefined;
	let kanbanApprovalCount = 0;

	for (const [cardId, state] of Object.entries(kanbanStore.runStates)) {
		if (!state) continue;
		const matchingPending = (state.pending_approvals ?? []).filter(
			(item) => item.agent === agentName
		);
		if (matchingPending.length > 0) {
			kanbanApprovalCount += matchingPending.length;
			if (!activeCardId) {
				const card = kanbanStore.byId(cardId);
				activeCardId = cardId;
				activeCardSeq = card?.seq;
				activeCardTitle = card?.title;
				activeCardCreator = card?.creator;
			}
		}
		if (state.running && state.agent === agentName && !activeCardId) {
			const card = kanbanStore.byId(cardId);
			activeCardId = cardId;
			activeCardSeq = card?.seq;
			activeCardTitle = card?.title;
			activeCardCreator = card?.creator;
		}
	}

	const queueApprovals = approvalQueue.list(agentName).length;
	const approvalCount = Math.max(queueApprovals, kanbanApprovalCount);
	if (approvalCount > 0) {
		return {
			status: 'approval',
			source: 'approval',
			cardId: activeCardId,
			cardSeq: activeCardSeq,
			cardTitle: activeCardTitle,
			cardCreator: activeCardCreator,
			approvalCount
		};
	}

	if (activeCardId) {
		return {
			status: 'working',
			source: 'kanban',
			cardId: activeCardId,
			cardSeq: activeCardSeq,
			cardTitle: activeCardTitle,
			cardCreator: activeCardCreator,
			approvalCount: 0
		};
	}

	if (chatRuns.all().some((run) => run.streaming && run.agent === agentName)) {
		return { status: 'working', source: 'chat', approvalCount: 0 };
	}

	if (groupsStore.groups.some((group) => group.running && group.current_agent === agentName)) {
		return { status: 'working', source: 'group', approvalCount: 0 };
	}

	const live = agentActivity.get(agentName);
	if (live?.busy) {
		const source =
			live.trigger === 'kanban' || live.scope.startsWith('kanban:')
				? 'kanban'
				: live.scope.startsWith('group:')
					? 'group'
					: 'chat';
		return { status: 'working', source, approvalCount: 0 };
	}

	return { status: 'idle', approvalCount: 0 };
}
