import { client } from './client';

export interface ApiTeamNode {
	id: string;
	display_name?: string;
	description?: string;
	x: number;
	y: number;
	instructions?: string;
	max_concurrent_cards?: number;
	can_manage_team?: boolean;
	updated_at?: string;
}

export interface ApiTeamEdge {
	id: string;
	parent: string;
	child: string;
	label: string;
	hint?: string;
	created_at?: string;
	updated_at?: string;
}

export interface ApiTeamGraph {
	diagram_id: string;
	default_max_concurrent_cards?: number;
	nodes: ApiTeamNode[];
	edges: ApiTeamEdge[];
}

export interface ApiTeamSettings {
	diagram_id: string;
	default_max_concurrent_cards: number;
	updated_at?: string;
}

export interface ApiTeamSettingsPatch {
	default_max_concurrent_cards?: number;
}

export interface ApiTeamNodePatch {
	display_name?: string;
	description?: string;
	x?: number;
	y?: number;
	instructions?: string;
	max_concurrent_cards?: number;
	can_manage_team?: boolean;
}

export interface ApiTeamLayoutItem {
	id: string;
	x: number;
	y: number;
}

export interface ApiCreateTeamEdgeRequest {
	parent: string;
	child: string;
	label?: string;
	hint?: string;
}

export interface ApiUpdateTeamEdgeRequest {
	parent?: string;
	child?: string;
	label?: string;
	hint?: string;
}

export const teamsApi = {
	get: () => client<ApiTeamGraph>('/cockpit/teams'),
	updateSettings: (patch: ApiTeamSettingsPatch) =>
		client<ApiTeamSettings>('/cockpit/teams/settings', {
			method: 'PATCH',
			body: patch
		}),
	upsertNode: (nodeId: string, patch: ApiTeamNodePatch) =>
		client<ApiTeamNode>(`/cockpit/teams/nodes/${encodeURIComponent(nodeId)}`, {
			method: 'PUT',
			body: patch
		}),
	removeNode: (nodeId: string) =>
		client<{ ok: boolean }>(`/cockpit/teams/nodes/${encodeURIComponent(nodeId)}`, {
			method: 'DELETE'
		}),
	saveLayout: (nodes: ApiTeamLayoutItem[]) =>
		client<{ ok: boolean }>('/cockpit/teams/layout', {
			method: 'PATCH',
			body: { nodes }
		}),
	createEdge: (payload: ApiCreateTeamEdgeRequest) =>
		client<ApiTeamEdge>('/cockpit/teams/edges', {
			method: 'POST',
			body: payload
		}),
	updateEdge: (edgeId: string, payload: ApiUpdateTeamEdgeRequest) =>
		client<ApiTeamEdge>(`/cockpit/teams/edges/${encodeURIComponent(edgeId)}`, {
			method: 'PATCH',
			body: payload
		}),
	removeEdge: (edgeId: string) =>
		client<{ ok: boolean }>(`/cockpit/teams/edges/${encodeURIComponent(edgeId)}`, {
			method: 'DELETE'
		})
};
