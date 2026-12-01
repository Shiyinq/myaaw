import { colorOf } from '$lib/bloub';
import { agentSelection } from '$lib/stores/selectedAgent.svelte';
import { teamsStore, type TeamsNode } from '$lib/stores/teams.svelte';

export type KanbanActor = TeamsNode;

/** Resolves any actor id ("user", sample node id, or "agent:<name>") into a TeamsNode shape for avatars/labels. */
export function resolveActor(id: string): KanbanActor {
	const existing = teamsStore.node(id);
	if (existing) return existing;

	const agentName = id.startsWith('agent:') ? id.slice('agent:'.length) : id;
	const registered = agentSelection.agents.find((entry) => entry.name === agentName);
	if (registered) {
		return {
			id: `agent:${registered.name}`,
			name: registered.name,
			kind: 'agent',
			color: colorOf(registered.agent_color),
			x: 0,
			y: 0
		};
	}

	if (id === 'user') {
		return { id: 'user', name: 'You', kind: 'user', color: 'encre', x: 0, y: 0 };
	}

	return { id, name: agentName || id, kind: 'agent', color: 'encre', x: 0, y: 0 };
}

/** All actors that can be selected as creator (includes root `user`) or assignee (agents only). */
export function listActors(includeUser = false): KanbanActor[] {
	const seen = new Set<string>();
	const result: KanbanActor[] = [];

	for (const node of teamsStore.nodes) {
		if (!includeUser && node.kind === 'user') continue;
		if (seen.has(node.id)) continue;
		seen.add(node.id);
		result.push(node);
	}

	for (const agent of agentSelection.agents) {
		const id = `agent:${agent.name}`;
		if (seen.has(id)) continue;
		seen.add(id);
		result.push({
			id,
			name: agent.name,
			kind: 'agent',
			color: colorOf(agent.agent_color),
			x: 0,
			y: 0
		});
	}

	return result;
}
