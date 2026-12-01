export type AgentActivityEvent = {
	agent?: string;
	active_runs?: number;
	busy?: boolean;
	channel?: string;
	scope?: string;
	trigger?: string;
	at?: string;
};

export type AgentActivityState = {
	busy: boolean;
	activeRuns: number;
	channel: string;
	scope: string;
	trigger: string;
	at: string;
};

let byAgent = $state<Record<string, AgentActivityState>>({});

export const agentActivity = {
	get(agent: string): AgentActivityState | undefined {
		return agent ? byAgent[agent] : undefined;
	},
	isBusy(agent: string): boolean {
		return Boolean(agent && byAgent[agent]?.busy);
	},
	update(agent: string, payload: AgentActivityEvent) {
		if (!agent) return;
		const activeRuns = Math.max(0, Number(payload.active_runs ?? (payload.busy ? 1 : 0)));
		byAgent = {
			...byAgent,
			[agent]: {
				busy: Boolean(payload.busy ?? activeRuns > 0),
				activeRuns,
				channel: payload.channel ?? '',
				scope: payload.scope ?? '',
				trigger: payload.trigger ?? '',
				at: payload.at ?? ''
			}
		};
	},
	clear(agent?: string) {
		if (!agent) {
			byAgent = {};
			return;
		}
		if (!(agent in byAgent)) return;
		const next = { ...byAgent };
		delete next[agent];
		byAgent = next;
	}
};
