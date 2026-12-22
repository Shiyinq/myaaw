import { browser } from '$app/environment';
import { config as configApi } from '$lib/apis/config';
import { teamsApi, type ApiTeamGraph } from '$lib/apis/teams';
import { colorOf } from '$lib/bloub';
import { agentSelection } from '$lib/stores/selectedAgent.svelte';
import { skillsStore } from '$lib/stores/skills.svelte';
import { toolsStore } from '$lib/stores/tools.svelte';
import { toastStore } from '$lib/stores/toast.svelte';
import { loadRuntimeOptions } from '$lib/stores/runtimeOptions';
import type { AgentConfig, RuntimeOptions, SkillsResponse, ToolsView } from '$lib/types';
import {
	formatRuntimeModelLabel,
	formatRuntimeModelValue,
	isExternalRuntimeType,
	isToolAvailableForRuntime
} from '$lib/utils/runtimeTools';

export type TeamsNodeKind = 'user' | 'agent';

export type TeamsNode = {
	id: string;
	name: string;
	/** Custom display name persisted in DB (used for root "user" node; empty falls back to localized "You"). */
	displayName?: string;
	/** Optional subtitle / tagline persisted in DB (used for root "user" card footer). */
	description?: string;
	kind: TeamsNodeKind;
	/** Bloub palette key, resolved through `colorOf`. */
	color: string;
	x: number;
	y: number;
	/** Optional instructions layered on top of SOUL.md / AGENTS.md. */
	instructions?: string;
	/** Per-agent parallel Kanban card cap (0 or omitted = inherit team default). */
	maxConcurrentCards?: number;
	/** Allows a Root-direct agent to use the `teams` management tool. */
	canManageTeam?: boolean;
};

export type TeamsEdge = {
	id: string;
	parent: string;
	child: string;
	/** Free-form role / nickname: "Tech Lead", "Backend Engineer", ... */
	label: string;
	/** Optional routing hint distinct from the nickname (e.g. "Contact for API contracts"). */
	hint?: string;
};

export type TeamsErrorKey =
	| 'myaaw.teams.err_name_required'
	| 'myaaw.teams.err_agent_exists'
	| 'myaaw.teams.err_unknown_node'
	| 'myaaw.teams.err_root_rename'
	| 'myaaw.teams.err_self_relation'
	| 'myaaw.teams.err_root_child'
	| 'myaaw.teams.err_duplicate_relation'
	| 'myaaw.teams.err_cycle';

export type TeamsActionResult = {
	ok: boolean;
	errorKey?: TeamsErrorKey;
};

export type AgentCapabilitySummary = {
	loading: boolean;
	loaded: boolean;
	error: boolean;
	toolsCount: number;
	skillsCount: number;
	model: string;
	tools?: ToolsView;
	skills?: SkillsResponse;
};

export type TeamsViewCommand =
	| { seq: number; kind: 'fit' }
	| { seq: number; kind: 'focus'; nodeId: string };

export const TEAM_AGENT_DRAG_TYPE = 'application/x-myaaw-teams-agent';
export const MAX_DISPLAY_NAME_CHARS = 20;
export const MAX_DESCRIPTION_CHARS = 160;
export const MAX_LABEL_CHARS = 20;
export const MAX_HINT_CHARS = 280;
export const MAX_INSTRUCTIONS_CHARS = 2000;
export const DEFAULT_MAX_CONCURRENT_CARDS = 8;
export const MIN_CONCURRENT_CARDS = 1;
export const MAX_CONCURRENT_CARDS = 50;

function toUiNodeId(apiId: string): string {
	if (!apiId || apiId === 'user') return 'user';
	return apiId.startsWith('agent:') ? apiId : `agent:${apiId}`;
}

function toApiNodeId(uiId: string): string {
	if (!uiId || uiId === 'user') return 'user';
	return uiId.startsWith('agent:') ? uiId.slice('agent:'.length) : uiId;
}

function defaultRootNode(): TeamsNode {
	return {
		id: 'user',
		name: 'You',
		displayName: '',
		description: '',
		kind: 'user',
		color: 'encre',
		x: 420,
		y: 48,
		instructions: '',
		canManageTeam: false
	};
}

function clampConcurrent(value: number, allowZero = false): number {
	const rounded = Math.round(Number.isFinite(value) ? value : 0);
	if (allowZero && rounded <= 0) return 0;
	return Math.max(MIN_CONCURRENT_CARDS, Math.min(MAX_CONCURRENT_CARDS, rounded));
}

function mapApiGraph(graph: ApiTeamGraph): {
	defaultMaxConcurrentCards: number;
	nodes: TeamsNode[];
	edges: TeamsEdge[];
} {
	const teamDefault =
		graph.default_max_concurrent_cards && graph.default_max_concurrent_cards > 0
			? clampConcurrent(graph.default_max_concurrent_cards)
			: DEFAULT_MAX_CONCURRENT_CARDS;
	const mappedNodes: TeamsNode[] = (graph.nodes ?? []).map((entry) => {
		if (entry.id === 'user') {
			return {
				id: 'user',
				name: 'You',
				displayName: entry.display_name ?? '',
				description: entry.description ?? '',
				kind: 'user',
				color: 'encre',
				x: entry.x,
				y: entry.y,
				instructions: entry.instructions ?? '',
				maxConcurrentCards: 0,
				canManageTeam: false
			};
		}
		const reg = agentSelection.agents.find((a) => a.name === entry.id);
		return {
			id: toUiNodeId(entry.id),
			name: entry.id,
			displayName: entry.display_name ?? '',
			description: entry.description ?? '',
			kind: 'agent',
			color: colorOf(reg?.agent_color),
			x: entry.x,
			y: entry.y,
			instructions: entry.instructions ?? '',
			maxConcurrentCards: entry.max_concurrent_cards
				? clampConcurrent(entry.max_concurrent_cards, true)
				: 0,
			canManageTeam: Boolean(entry.can_manage_team)
		};
	});
	if (!mappedNodes.some((n) => n.id === 'user')) {
		mappedNodes.unshift(defaultRootNode());
	}
	const mappedEdges: TeamsEdge[] = (graph.edges ?? [])
		.filter((e) => e.child !== 'user')
		.map((e) => ({
			id: e.id,
			parent: toUiNodeId(e.parent),
			child: toUiNodeId(e.child),
			label: e.label ?? '',
			hint: e.hint ?? ''
		}));
	return { defaultMaxConcurrentCards: teamDefault, nodes: mappedNodes, edges: mappedEdges };
}

let defaultMaxConcurrentCards = $state<number>(DEFAULT_MAX_CONCURRENT_CARDS);
let nodes = $state<TeamsNode[]>([defaultRootNode()]);
let edges = $state<TeamsEdge[]>([]);
let loading = $state(false);
let loaded = $state(false);
let selectedNodeId = $state<string | null>(null);
let selectedEdgeId = $state<string | null>(null);
let viewCommand = $state<TeamsViewCommand>({ seq: 0, kind: 'fit' });
let capabilities = $state<Record<string, AgentCapabilitySummary>>({});

const inflightCapabilities = new Set<string>();
const dirtyNodeIds = new Set<string>();
const dirtyEdgeIds = new Set<string>();
let refreshInflight: Promise<void> | null = null;

function node(id: string | null): TeamsNode | undefined {
	if (!id) return undefined;
	return nodes.find((entry) => entry.id === id);
}

function agentNameOf(id: string | null | undefined): string | null {
	if (!id || !id.startsWith('agent:')) return null;
	return id.slice('agent:'.length);
}

function requestFitView() {
	viewCommand = { seq: viewCommand.seq + 1, kind: 'fit' };
}

function requestFocusNode(nodeId: string) {
	viewCommand = { seq: viewCommand.seq + 1, kind: 'focus', nodeId };
}

/** True when `target` is already reachable from `from` (following parent -> child). */
function reaches(from: string, target: string, list: TeamsEdge[]): boolean {
	const stack = [from];
	const seen = new Set<string>();
	while (stack.length > 0) {
		const current = stack.pop() as string;
		if (current === target) return true;
		if (seen.has(current)) continue;
		seen.add(current);
		for (const edge of list) {
			if (edge.parent === current) stack.push(edge.child);
		}
	}
	return false;
}

function canConnect(parent: string, child: string): TeamsActionResult {
	if (!node(parent) || !node(child)) {
		return { ok: false, errorKey: 'myaaw.teams.err_unknown_node' };
	}
	if (parent === child) {
		return { ok: false, errorKey: 'myaaw.teams.err_self_relation' };
	}
	if (child === 'user') {
		return { ok: false, errorKey: 'myaaw.teams.err_root_child' };
	}
	if (edges.some((edge) => edge.parent === parent && edge.child === child)) {
		return { ok: false, errorKey: 'myaaw.teams.err_duplicate_relation' };
	}
	if (reaches(child, parent, edges)) {
		return { ok: false, errorKey: 'myaaw.teams.err_cycle' };
	}
	return { ok: true };
}

function selectNode(id: string) {
	selectedNodeId = id;
	selectedEdgeId = null;
	const agent = agentNameOf(id);
	if (agent) void ensureAgentCapabilities(agent);
}

function focusNode(id: string) {
	if (!node(id)) return;
	selectNode(id);
	requestFocusNode(id);
}

function selectEdge(id: string) {
	selectedEdgeId = id;
	selectedNodeId = null;
}

function clearSelection() {
	selectedNodeId = null;
	selectedEdgeId = null;
}

function hasAgent(name: string) {
	return nodes.some((entry) => entry.kind === 'agent' && entry.id === `agent:${name}`);
}

function isRootDirect(id: string | null | undefined): boolean {
	if (!id || id === 'user') return false;
	return edges.some((edge) => edge.parent === 'user' && edge.child === id);
}

function countEnabledTools(view: ToolsView | undefined): number {
	if (!view) return 0;
	return (
		(view.builtin ?? []).filter((item) => item.enabled).length +
		(view.custom ?? []).filter((item) => item.enabled).length +
		(view.mcp_servers ?? []).filter((item) => item.enabled).length
	);
}

function countEnabledSkills(res: SkillsResponse | undefined): number {
	if (!res) return 0;
	return (res.skills ?? []).filter((item) => item.enabled).length;
}

function filterToolsForRuntime(
	view: ToolsView | undefined,
	external: boolean
): ToolsView | undefined {
	if (!view || !external) return view;
	return {
		...view,
		builtin: (view.builtin ?? []).filter((item) => isToolAvailableForRuntime(item.name, true))
	};
}

function isExternalRuntime(cfg: AgentConfig | undefined): boolean {
	return Boolean(cfg?.runtime?.type && cfg.runtime.type !== 'myaaw');
}

/**
 * External CLI runtimes often leave `runtime.model` empty (the CLI picks its own
 * default). Mirror the DM chat composer: resolve the active model through
 * GET /agents/:name/runtime/options (configured value first, then the live
 * `models.current`) and prefer the option label.
 */
async function resolveExternalModelName(agent: string, cfg: AgentConfig): Promise<string> {
	const configured = cfg.runtime?.model?.trim() || '';
	let opts: RuntimeOptions | null = null;
	try {
		opts = await loadRuntimeOptions(agent);
	} catch {
		opts = null;
	}
	const value = configured || opts?.models.current?.trim() || '';
	if (!value) return '';
	return formatRuntimeModelLabel(value, opts?.models.options).replace(/^models\//, '');
}

function resolveModelName(cfg: AgentConfig | undefined): string {
	if (!cfg) return '';
	if (isExternalRuntime(cfg)) {
		const raw = cfg.runtime?.model?.trim() || '';
		return formatRuntimeModelValue(raw).replace(/^models\//, '');
	}
	const list = cfg.providers ?? [];
	const active = list.find((p) => p.name === cfg.default_provider) ?? list[0];
	const raw = active?.default_model?.trim() || '';
	return raw.replace(/^models\//, '');
}

async function ensureAgentCapabilities(agent: string, force = false): Promise<void> {
	if (!browser || !agent) return;
	const existing = capabilities[agent];
	if (!force && (existing?.loaded || inflightCapabilities.has(agent))) return;
	inflightCapabilities.add(agent);
	capabilities = {
		...capabilities,
		[agent]: {
			loading: true,
			loaded: existing?.loaded ?? false,
			error: false,
			toolsCount: existing?.toolsCount ?? 0,
			skillsCount: existing?.skillsCount ?? 0,
			model: existing?.model ?? '',
			tools: existing?.tools,
			skills: existing?.skills
		}
	};
	try {
		const [toolsRes, skillsRes, configRes] = await Promise.allSettled([
			toolsStore.fetchView(agent),
			skillsStore.fetchList(agent),
			configApi.get(agent)
		]);
		const rawTools = toolsRes.status === 'fulfilled' ? toolsRes.value : existing?.tools;
		const skills = skillsRes.status === 'fulfilled' ? skillsRes.value : existing?.skills;
		// External CLI runtimes only receive Myaaw ecosystem tools through
		// `myaaw mcp-bridge`; core coding tools are handled natively by the CLI.
		// Mirror the Plugins page so counts and lists match what the agent gets.
		const external =
			configRes.status === 'fulfilled'
				? isExternalRuntime(configRes.value)
				: isExternalRuntimeType(agentSelection.agents.find((a) => a.name === agent)?.runtime_type);
		const tools = filterToolsForRuntime(rawTools, external);
		let model = existing?.model ?? '';
		if (configRes.status === 'fulfilled') {
			model = isExternalRuntime(configRes.value)
				? await resolveExternalModelName(agent, configRes.value)
				: resolveModelName(configRes.value);
		}
		const failedAll =
			toolsRes.status === 'rejected' &&
			skillsRes.status === 'rejected' &&
			configRes.status === 'rejected';
		capabilities = {
			...capabilities,
			[agent]: {
				loading: false,
				loaded: !failedAll,
				error: failedAll,
				toolsCount: countEnabledTools(tools),
				skillsCount: countEnabledSkills(skills),
				model,
				tools,
				skills
			}
		};
	} finally {
		inflightCapabilities.delete(agent);
	}
}

function getAgentCapabilities(agent: string): AgentCapabilitySummary | undefined {
	return capabilities[agent];
}

function hydrateCapabilities(force = false) {
	for (const entry of nodes) {
		const agent = agentNameOf(entry.id);
		if (agent) void ensureAgentCapabilities(agent, force);
	}
}

/** Syncs live agent colors & capability summaries after an `agents.updated` SSE event. */
function syncAgentMetadata() {
	if (!browser || !loaded) return;
	for (const entry of nodes) {
		const agent = agentNameOf(entry.id);
		if (!agent) continue;
		const reg = agentSelection.agents.find((a) => a.name === agent);
		if (reg) entry.color = colorOf(reg.agent_color);
	}
	hydrateCapabilities(true);
}

async function refresh(fit = false): Promise<void> {
	if (!browser) return;
	if (refreshInflight) return refreshInflight;
	loading = true;
	refreshInflight = (async () => {
		try {
			const graph = await teamsApi.get();
			const mapped = mapApiGraph(graph);
			defaultMaxConcurrentCards = mapped.defaultMaxConcurrentCards;
			nodes = mapped.nodes;
			edges = mapped.edges;
			if (selectedNodeId && !nodes.some((n) => n.id === selectedNodeId)) selectedNodeId = null;
			if (selectedEdgeId && !edges.some((e) => e.id === selectedEdgeId)) selectedEdgeId = null;
			loaded = true;
			hydrateCapabilities();
			if (fit) requestFitView();
		} catch (err) {
			if (!loaded) {
				nodes = [defaultRootNode()];
				edges = [];
			}
			console.warn('[teams] failed to load team graph:', err);
		} finally {
			loading = false;
			refreshInflight = null;
		}
	})();
	return refreshInflight;
}

function hydrate() {
	if (!browser) return;
	void refresh(!loaded);
}

function addNode(
	rawName: string,
	color: string,
	position?: { x: number; y: number }
): TeamsActionResult {
	const name = rawName.trim();
	if (!name) return { ok: false, errorKey: 'myaaw.teams.err_name_required' };
	const id = `agent:${name}`;
	if (hasAgent(name)) {
		return { ok: false, errorKey: 'myaaw.teams.err_agent_exists' };
	}
	const floor = nodes.reduce((max, entry) => Math.max(max, entry.y), 0);
	const nodeToAdd: TeamsNode = {
		id,
		name,
		kind: 'agent',
		color,
		x: position?.x ?? 180 + (nodes.length % 3) * 256,
		y: position?.y ?? floor + 160,
		instructions: ''
	};
	nodes = [...nodes, nodeToAdd];
	void ensureAgentCapabilities(name);
	selectNode(id);
	if (!position) requestFocusNode(id);

	void teamsApi
		.upsertNode(name, { x: nodeToAdd.x, y: nodeToAdd.y, instructions: '' })
		.catch((err) => {
			toastStore.error(err instanceof Error ? err.message : 'Failed to add agent to Team');
			void refresh();
		});
	return { ok: true };
}

function renameNode(id: string, rawName: string): TeamsActionResult {
	const target = node(id);
	if (!target) return { ok: false, errorKey: 'myaaw.teams.err_unknown_node' };
	if (target.kind === 'user' || agentNameOf(id)) {
		return { ok: false, errorKey: 'myaaw.teams.err_root_rename' };
	}
	const name = rawName.trim();
	if (!name) return { ok: false, errorKey: 'myaaw.teams.err_name_required' };
	target.name = name;
	return { ok: true };
}

function setNodeDisplayName(id: string, displayName: string) {
	const target = node(id);
	if (!target) return;
	target.displayName = displayName;
	dirtyNodeIds.add(id);
}

function setNodeDescription(id: string, description: string) {
	const target = node(id);
	if (!target) return;
	target.description = description;
	dirtyNodeIds.add(id);
}

function setNodeInstructions(id: string, instructions: string) {
	const target = node(id);
	if (!target) return;
	target.instructions = instructions;
	dirtyNodeIds.add(id);
}

function setDefaultMaxConcurrentCards(value: number) {
	const next = clampConcurrent(value);
	if (next === defaultMaxConcurrentCards) return;
	defaultMaxConcurrentCards = next;
	if (!browser) return;
	void teamsApi.updateSettings({ default_max_concurrent_cards: next }).catch((err) => {
		toastStore.error(err instanceof Error ? err.message : 'Failed to save team settings');
		void refresh();
	});
}

function setNodeMaxConcurrentCards(id: string, value: number) {
	const target = node(id);
	if (!target || target.kind === 'user') return;
	const next = clampConcurrent(value, true);
	if ((target.maxConcurrentCards ?? 0) === next) return;
	target.maxConcurrentCards = next;
	if (!browser) return;
	void teamsApi
		.upsertNode(toApiNodeId(id), {
			max_concurrent_cards: next
		})
		.catch((err) => {
			toastStore.error(err instanceof Error ? err.message : 'Failed to save parallel card limit');
			void refresh();
		});
}

function setNodeCanManageTeam(id: string, enabled: boolean) {
	const target = node(id);
	if (!target || target.kind === 'user') return;
	const next = Boolean(enabled);
	if (Boolean(target.canManageTeam) === next) return;
	target.canManageTeam = next;
	if (!browser) return;
	void teamsApi
		.upsertNode(toApiNodeId(id), {
			can_manage_team: next
		})
		.catch((err) => {
			toastStore.error(
				err instanceof Error ? err.message : 'Failed to save root manager permissions'
			);
			void refresh();
		});
}

function removeNode(id: string) {
	if (id === 'user') return;
	nodes = nodes.filter((entry) => entry.id !== id);
	edges = edges.filter((edge) => edge.parent !== id && edge.child !== id);
	if (selectedNodeId === id) selectedNodeId = null;
	if (selectedEdgeId && !edges.some((edge) => edge.id === selectedEdgeId)) selectedEdgeId = null;

	void teamsApi.removeNode(toApiNodeId(id)).catch((err) => {
		toastStore.error(err instanceof Error ? err.message : 'Failed to remove agent from Team');
		void refresh();
	});
}

function addEdge(parent: string, child: string, label = '', hint = ''): TeamsActionResult {
	const check = canConnect(parent, child);
	if (!check.ok) return check;
	const tempId = `temp-${crypto.randomUUID()}`;
	const edge: TeamsEdge = {
		id: tempId,
		parent,
		child,
		label: label.trim(),
		hint: hint.trim()
	};
	edges = [...edges, edge];
	if (parent === 'user') {
		const childNode = node(child);
		if (childNode && childNode.kind === 'agent') childNode.canManageTeam = true;
	}
	selectEdge(edge.id);

	void teamsApi
		.createEdge({
			parent: toApiNodeId(parent),
			child: toApiNodeId(child),
			label: edge.label,
			hint: edge.hint
		})
		.then((saved) => {
			edges = edges.map((entry) =>
				entry.id === tempId
					? {
							id: saved.id,
							parent: toUiNodeId(saved.parent),
							child: toUiNodeId(saved.child),
							label: saved.label ?? '',
							hint: saved.hint ?? ''
						}
					: entry
			);
			if (selectedEdgeId === tempId) selectedEdgeId = saved.id;
		})
		.catch((err) => {
			toastStore.error(err instanceof Error ? err.message : 'Failed to save relationship');
			void refresh();
		});
	return { ok: true };
}

function setEdgeLabel(id: string, label: string) {
	const edge = edges.find((entry) => entry.id === id);
	if (edge) {
		edge.label = label;
		dirtyEdgeIds.add(id);
	}
}

function setEdgeHint(id: string, hint: string) {
	const edge = edges.find((entry) => entry.id === id);
	if (edge) {
		edge.hint = hint;
		dirtyEdgeIds.add(id);
	}
}

function removeEdge(id: string) {
	const removed = edges.find((edge) => edge.id === id);
	edges = edges.filter((edge) => edge.id !== id);
	if (removed?.parent === 'user') {
		const childNode = node(removed.child);
		if (childNode && childNode.kind === 'agent' && !isRootDirect(childNode.id)) {
			childNode.canManageTeam = false;
		}
	}
	if (selectedEdgeId === id) selectedEdgeId = null;
	if (id.startsWith('temp-')) return;
	void teamsApi.removeEdge(id).catch((err) => {
		toastStore.error(err instanceof Error ? err.message : 'Failed to remove relationship');
		void refresh();
	});
}

/** Flush pending instruction / edge / position edits to the control plane API. */
function save() {
	if (!browser) return;
	const nodeUpdates = [...dirtyNodeIds];
	dirtyNodeIds.clear();
	for (const id of nodeUpdates) {
		const target = node(id);
		if (!target) continue;
		void teamsApi
			.upsertNode(toApiNodeId(id), {
				display_name: target.displayName ?? '',
				description: target.description ?? '',
				x: target.x,
				y: target.y,
				instructions: target.instructions ?? '',
				max_concurrent_cards: target.kind === 'user' ? 0 : (target.maxConcurrentCards ?? 0)
			})
			.catch((err) => {
				toastStore.error(err instanceof Error ? err.message : 'Failed to save node');
				void refresh();
			});
	}

	const edgeUpdates = [...dirtyEdgeIds];
	dirtyEdgeIds.clear();
	for (const id of edgeUpdates) {
		if (id.startsWith('temp-')) continue;
		const edge = edges.find((entry) => entry.id === id);
		if (!edge) continue;
		void teamsApi.updateEdge(id, { label: edge.label, hint: edge.hint ?? '' }).catch((err) => {
			toastStore.error(err instanceof Error ? err.message : 'Failed to save relationship');
			void refresh();
		});
	}

	if (nodeUpdates.length === 0 && edgeUpdates.length === 0 && nodes.length > 0) {
		void teamsApi
			.saveLayout(nodes.map((entry) => ({ id: toApiNodeId(entry.id), x: entry.x, y: entry.y })))
			.catch(() => {});
	}
}

/** Arrange connected nodes in layers and park unconnected agents to the right. */
function autoLayout() {
	const depth = new Map<string, number>();
	for (const entry of nodes) depth.set(entry.id, 0);
	for (let pass = 0; pass < nodes.length; pass += 1) {
		let changed = false;
		for (const edge of edges) {
			const next = (depth.get(edge.parent) ?? 0) + 1;
			if (next > (depth.get(edge.child) ?? 0)) {
				depth.set(edge.child, next);
				changed = true;
			}
		}
		if (!changed) break;
	}
	const connected = new Set(edges.flatMap((edge) => [edge.parent, edge.child]));
	const unconnected: TeamsNode[] = [];
	const rows = new Map<number, string[]>();
	for (const entry of nodes) {
		if (entry.kind === 'agent' && !connected.has(entry.id)) {
			unconnected.push(entry);
			continue;
		}
		const row = depth.get(entry.id) ?? 0;
		if (!rows.has(row)) rows.set(row, []);
		rows.get(row)?.push(entry.id);
	}
	const gapX = 268;
	const gapY = 186;
	const centerX = 520;
	let rightmostX = centerX;
	for (const [row, ids] of rows) {
		ids.sort((a, b) => (a === 'user' ? -1 : b === 'user' ? 1 : a.localeCompare(b)));
		const startX = centerX - ((ids.length - 1) * gapX) / 2;
		ids.forEach((id, index) => {
			const target = node(id);
			if (!target) return;
			target.x = startX + index * gapX;
			target.y = 40 + row * gapY;
			rightmostX = Math.max(rightmostX, target.x);
		});
	}
	unconnected.sort((a, b) => a.name.localeCompare(b.name));
	unconnected.forEach((entry, index) => {
		entry.x = rightmostX + gapX + 40;
		entry.y = 40 + index * 108;
	});
	void teamsApi
		.saveLayout(nodes.map((entry) => ({ id: toApiNodeId(entry.id), x: entry.x, y: entry.y })))
		.catch(() => {});
	requestFitView();
}

export const teamsStore = {
	get defaultMaxConcurrentCards() {
		return defaultMaxConcurrentCards;
	},
	get nodes() {
		return nodes;
	},
	get edges() {
		return edges;
	},
	get loading() {
		return loading;
	},
	get loaded() {
		return loaded;
	},
	get selectedNodeId() {
		return selectedNodeId;
	},
	get selectedEdgeId() {
		return selectedEdgeId;
	},
	get hasSelection() {
		return Boolean(selectedNodeId || selectedEdgeId);
	},
	get selectedNode() {
		return node(selectedNodeId);
	},
	get selectedEdge() {
		return selectedEdgeId ? edges.find((edge) => edge.id === selectedEdgeId) : undefined;
	},
	get viewCommand() {
		return viewCommand;
	},
	node,
	agentNameOf,
	canConnect,
	selectNode,
	focusNode,
	selectEdge,
	clearSelection,
	addNode,
	hasAgent,
	isRootDirect,
	renameNode,
	setNodeDisplayName,
	setNodeDescription,
	setNodeInstructions,
	setDefaultMaxConcurrentCards,
	setNodeMaxConcurrentCards,
	setNodeCanManageTeam,
	removeNode,
	addEdge,
	setEdgeLabel,
	setEdgeHint,
	removeEdge,
	autoLayout,
	hydrate,
	refresh,
	syncAgentMetadata,
	ensureAgentCapabilities,
	getAgentCapabilities,
	save
};

export type TeamsStore = typeof teamsStore;
