import { agents as agentsApi } from '$lib/apis/agents';
import { getErrorMessage } from '$lib/utils/api';
import type { AntigravityUsage } from '$lib/types';

const STALE_MS = 2 * 60 * 1000;

let data = $state<AntigravityUsage | null>(null);
let loading = $state(false);
let refreshing = $state(false);
let error = $state('');
let lastFetchedAt = $state(0);
let inflight: Promise<AntigravityUsage | null> | null = null;

async function fetchUsage(force = false): Promise<AntigravityUsage | null> {
	if (!force && data && Date.now() - lastFetchedAt < STALE_MS) {
		return data;
	}
	if (inflight && !force) {
		return inflight;
	}
	const isInitial = !data;
	if (isInitial) {
		loading = true;
	} else {
		refreshing = true;
	}
	error = '';

	const promise = (async () => {
		try {
			const res = await agentsApi.antigravityUsage(force);
			data = res;
			lastFetchedAt = Date.now();
			error = res.error ?? '';
			return res;
		} catch (e) {
			error = getErrorMessage(e);
			return null;
		} finally {
			loading = false;
			refreshing = false;
			inflight = null;
		}
	})();

	inflight = promise;
	return promise;
}

export const antigravityUsageStore = {
	get data() {
		return data;
	},
	get loading() {
		return loading;
	},
	get refreshing() {
		return refreshing;
	},
	get error() {
		return error;
	},
	get lastFetchedAt() {
		return lastFetchedAt;
	},
	ensure() {
		return fetchUsage(false);
	},
	refresh() {
		return fetchUsage(true);
	},
	reset() {
		data = null;
		loading = false;
		refreshing = false;
		error = '';
		lastFetchedAt = 0;
		inflight = null;
	}
};
