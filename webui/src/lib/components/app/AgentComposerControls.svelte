<script lang="ts">
	import { untrack } from 'svelte';
	import ChatComposerControls from '$lib/components/app/ChatComposerControls.svelte';
	import { toastStore } from '$lib/stores';
	import { configStore } from '$lib/stores/config.svelte';
	import { providersStore } from '$lib/stores/providers.svelte';
	import {
		loadModelGroups as loadCachedModelGroups,
		loadModelCapabilities,
		peekModelCapabilities,
		type ModelGroup
	} from '$lib/stores/modelCatalog';
	import { loadRuntimeOptions, peekRuntimeOptions } from '$lib/stores/runtimeOptions';
	import { getErrorMessage } from '$lib/utils/api';
	import type { ModelCapabilitiesView, RuntimeOptions, RuntimeView } from '$lib/types';

	interface Props {
		/** Agent whose model, thinking level, runtime, and approval controls are shown. */
		agent: string;
	}

	let { agent }: Props = $props();

	type ProviderInfoView = {
		default: string;
		providers: { name: string; type: string; model: string; thinkingLevel: string }[];
	};

	function buildProviderSnapshot(config: {
		runtime?: RuntimeView;
		default_provider?: string;
		providers?: { name: string; type?: string; default_model?: string; thinking_level?: string }[];
		approvals?: { mode?: string };
	}): {
		runtime: RuntimeView | null;
		info: ProviderInfoView;
		levels: Record<string, string>;
		approval: 'manual' | 'off';
	} {
		const info: ProviderInfoView = {
			default: config.default_provider ?? '',
			providers: (config.providers ?? []).map((provider) => ({
				name: provider.name,
				type: provider.type ?? '',
				model: provider.default_model ?? '',
				thinkingLevel: provider.thinking_level ?? ''
			}))
		};
		const levels: Record<string, string> = {};
		for (const provider of info.providers) {
			if (provider.model) {
				levels[`${provider.name}:${provider.model}`] = provider.thinkingLevel;
			}
		}
		return {
			runtime: config.runtime ?? null,
			info,
			levels,
			approval: config.approvals?.mode === 'off' ? 'off' : 'manual'
		};
	}

	const initialAgent = untrack(() => agent);
	const initialAgentConfig = initialAgent
		? configStore.query.peek({ agent: initialAgent })
		: undefined;
	const initialProviderSnapshot = initialAgentConfig
		? buildProviderSnapshot(initialAgentConfig)
		: null;

	// Active runtime view (native "myaaw" or external CLI runtime).
	let runtimeConfig = $state<RuntimeView | null>(initialProviderSnapshot?.runtime ?? null);
	let isExternalRuntime = $derived(Boolean(runtimeConfig?.type && runtimeConfig.type !== 'myaaw'));
	let runtimeOptions = $state<RuntimeOptions | null>(
		initialAgent ? peekRuntimeOptions(initialAgent) : null
	);
	let loadingRuntimeOptions = $state(false);
	let runtimeOptionsToken = 0;

	// Configured provider and its default model.
	let providerInfo = $state<ProviderInfoView | null>(initialProviderSnapshot?.info ?? null);
	let modelGroups = $state<ModelGroup[] | null>(null);
	let modelGroupsKey = '';
	let modelMenuOpen = $state(false);
	let loadingModels = $state(false);
	let modelCapabilities = $state<ModelCapabilitiesView | null>(peekModelCapabilities());
	let thinkingLevels = $state<Record<string, string>>(initialProviderSnapshot?.levels ?? {});
	let providerInfoLoaded = $state(Boolean(initialProviderSnapshot));
	let switchingModel = $state(false);
	let switchingThinking = $state(false);
	// Approvals mode for the next message: "off" is Full access, "manual" asks.
	let approvalMode = $state<'manual' | 'off'>(initialProviderSnapshot?.approval ?? 'manual');
	let switchingApproval = $state(false);

	let providerLoadToken = 0;
	let providerKey = '';

	let activeProvider = $derived(providerInfo?.default ?? '');
	let activeModel = $derived(
		providerInfo?.providers.find((provider) => provider.name === providerInfo?.default)?.model ?? ''
	);

	function thinkingKey(provider: string, model: string) {
		return `${provider}:${model}`;
	}

	function applyProviderConfig(config: {
		runtime?: RuntimeView;
		default_provider?: string;
		providers?: { name: string; type?: string; default_model?: string; thinking_level?: string }[];
		approvals?: { mode?: string };
	}) {
		const snap = buildProviderSnapshot(config);
		runtimeConfig = snap.runtime;
		providerInfo = snap.info;
		thinkingLevels = snap.levels;
		approvalMode = snap.approval;
		providerInfoLoaded = true;
	}

	async function ensureRuntimeOptions(currentAgent: string, refresh = false) {
		if (!currentAgent) return;
		const token = ++runtimeOptionsToken;
		const cached = refresh ? null : peekRuntimeOptions(currentAgent);
		if (cached) {
			runtimeOptions = cached;
			return;
		}
		loadingRuntimeOptions = true;
		try {
			const opts = await loadRuntimeOptions(currentAgent, refresh);
			if (token !== runtimeOptionsToken || agent !== currentAgent) return;
			runtimeOptions = opts;
		} catch (err) {
			if (token !== runtimeOptionsToken || agent !== currentAgent) return;
			if (refresh) toastStore.error(getErrorMessage(err));
		} finally {
			if (token === runtimeOptionsToken) loadingRuntimeOptions = false;
		}
	}

	async function patchRuntimeConfig(
		patch: {
			model?: string;
			thinking_level?: string;
			session_mode?: string;
			permission_mode?: string;
		},
		extra?: { approvals?: { mode: 'manual' | 'off' } }
	) {
		const currentAgent = agent;
		if (!currentAgent) return;
		const updated = await configStore.patch(currentAgent, {
			runtime: patch,
			...(extra ?? {})
		});
		configStore.query.write({ agent: currentAgent }, updated);
		if (agent === currentAgent) {
			applyProviderConfig(updated);
		}
	}

	async function selectRuntimeModel(model: string, level = '') {
		const currentAgent = agent;
		if (!currentAgent) return;
		const trimmedModel = model.trim();
		const trimmedLevel = level.trim();
		const modelChanged = (runtimeConfig?.model ?? '') !== trimmedModel;
		const levelChanged = (runtimeConfig?.thinking_level ?? '') !== trimmedLevel;
		if (!modelChanged && !levelChanged) return;
		switchingModel = modelChanged;
		switchingThinking = levelChanged;
		try {
			await patchRuntimeConfig({
				...(modelChanged ? { model: trimmedModel } : {}),
				...(levelChanged ? { thinking_level: trimmedLevel } : {})
			});
		} catch (err) {
			toastStore.error(getErrorMessage(err));
		} finally {
			switchingModel = false;
			switchingThinking = false;
		}
	}

	async function switchRuntimePermission(mode: string) {
		const currentAgent = agent;
		if (!currentAgent) return;
		if ((runtimeConfig?.permission_mode ?? 'bridge') === mode) return;
		switchingApproval = true;
		try {
			await patchRuntimeConfig(
				{ permission_mode: mode },
				mode === 'bridge' ? { approvals: { mode: 'manual' } } : undefined
			);
		} catch (err) {
			toastStore.error(getErrorMessage(err));
		} finally {
			switchingApproval = false;
		}
	}

	async function switchRuntimeSessionMode(mode: string) {
		const currentAgent = agent;
		if (!currentAgent) return;
		if ((runtimeConfig?.session_mode ?? '') === mode) return;
		switchingApproval = true;
		try {
			await patchRuntimeConfig({ session_mode: mode });
		} catch (err) {
			toastStore.error(getErrorMessage(err));
		} finally {
			switchingApproval = false;
		}
	}

	async function loadProviderInfo(currentAgent: string, token: number, hadCache: boolean) {
		try {
			const config = await configStore.fetchConfig(currentAgent);
			configStore.query.write({ agent: currentAgent }, config);
			if (token !== providerLoadToken || agent !== currentAgent) return;
			applyProviderConfig(config);
		} catch {
			if (token !== providerLoadToken || agent !== currentAgent) return;
			if (!hadCache) providerInfo = null;
			providerInfoLoaded = true;
		}
	}

	async function loadModelGroups() {
		const currentAgent = agent;
		if (!currentAgent) return;
		if (modelGroupsKey === currentAgent && modelGroups) return;
		const providers = providerInfo?.providers ?? [];
		if (providers.length === 0) return;
		loadingModels = true;
		try {
			const [groups, caps] = await Promise.all([
				loadCachedModelGroups(currentAgent, providers),
				loadModelCapabilities().catch(() => null)
			]);
			if (agent !== currentAgent) return;
			modelGroups = groups;
			modelGroupsKey = currentAgent;
			if (caps) modelCapabilities = caps;
		} finally {
			loadingModels = false;
		}
	}

	async function selectModel(provider: string, model: string, level = '') {
		const currentAgent = agent;
		if (!currentAgent || !provider) return;
		const currentEntry = providerInfo?.providers.find((entry) => entry.name === provider);
		const isCurrentModel = providerInfo?.default === provider && currentEntry?.model === model;
		const key = thinkingKey(provider, model);
		const prevLevel = thinkingLevels[key] ?? currentEntry?.thinkingLevel ?? '';
		const levelChanged = prevLevel !== level;
		if (isCurrentModel && !levelChanged) return;
		if (levelChanged) {
			thinkingLevels = { ...thinkingLevels, [key]: level };
		}
		switchingModel = !isCurrentModel;
		switchingThinking = levelChanged;
		try {
			const patch: { default_model?: string; thinking_level?: string } = {};
			if (currentEntry?.model !== model) patch.default_model = model;
			if (levelChanged || currentEntry?.thinkingLevel !== level) patch.thinking_level = level;
			if (Object.keys(patch).length > 0) {
				await providersStore.update(currentAgent, provider, patch);
			}
			if (providerInfo?.default !== provider) {
				await providersStore.setDefault(currentAgent, provider);
			}
			if (agent !== currentAgent) return;
			if (providerInfo) {
				providerInfo = {
					default: provider,
					providers: providerInfo.providers.map((entry) =>
						entry.name === provider ? { ...entry, model, thinkingLevel: level } : entry
					)
				};
				thinkingLevels = { ...thinkingLevels, [key]: level };
			}
			const cachedCfg = configStore.query.peek({ agent: currentAgent });
			if (cachedCfg) {
				configStore.query.write(
					{ agent: currentAgent },
					{
						...cachedCfg,
						default_provider: provider,
						providers: (cachedCfg.providers ?? []).map((entry) =>
							entry.name === provider
								? { ...entry, default_model: model, thinking_level: level }
								: entry
						)
					}
				);
			}
		} catch (err) {
			if (levelChanged) {
				thinkingLevels = { ...thinkingLevels, [key]: prevLevel };
			}
			toastStore.error(getErrorMessage(err));
		} finally {
			switchingModel = false;
			switchingThinking = false;
		}
	}

	async function switchApproval(mode: 'manual' | 'off') {
		const currentAgent = agent;
		if (!currentAgent || approvalMode === mode) return;
		const previous = approvalMode;
		approvalMode = mode;
		switchingApproval = true;
		try {
			const config = await configStore.patch(currentAgent, { approvals: { mode } });
			configStore.query.write({ agent: currentAgent }, config);
			if (agent !== currentAgent) return;
			approvalMode = config.approvals?.mode === 'off' ? 'off' : 'manual';
		} catch (err) {
			approvalMode = previous;
			toastStore.error(getErrorMessage(err));
		} finally {
			switchingApproval = false;
		}
	}

	$effect(() => {
		const currentAgent = agent;
		if (!currentAgent || currentAgent === providerKey) return;
		providerKey = currentAgent;
		const token = ++providerLoadToken;
		untrack(() => {
			modelGroups = null;
			modelGroupsKey = '';
			runtimeOptions = peekRuntimeOptions(currentAgent);
			const cached = configStore.query.peek({ agent: currentAgent });
			if (cached) {
				applyProviderConfig(cached);
			} else {
				providerInfoLoaded = false;
			}
			void loadProviderInfo(currentAgent, token, Boolean(cached));
		});
	});

	// Probe live runtime options whenever an external CLI agent's config is loaded.
	$effect(() => {
		const currentAgent = agent;
		const external = isExternalRuntime;
		const loaded = providerInfoLoaded;
		if (!currentAgent || !loaded || !external) return;
		untrack(() => void ensureRuntimeOptions(currentAgent, false));
	});

	// Prefetch native provider models silently in the background once the agent's
	// config is loaded so opening the model picker dropdown is instantaneous.
	$effect(() => {
		const currentAgent = agent;
		const loaded = providerInfoLoaded;
		const external = isExternalRuntime;
		const providers = providerInfo?.providers;
		void modelMenuOpen;
		if (!currentAgent || !loaded || external || !providers?.length) return;
		untrack(() => void loadModelGroups());
	});

	// Load model capability metadata once so thinking selectors render immediately.
	$effect(() => {
		if (!agent) return;
		untrack(() => {
			loadModelCapabilities()
				.then((caps) => {
					if (caps) modelCapabilities = caps;
				})
				.catch(() => {
					// Without the catalog the picker hides the thinking selector.
				});
		});
	});
</script>

{#if agent}
	<ChatComposerControls
		bind:open={modelMenuOpen}
		{isExternalRuntime}
		{runtimeConfig}
		{runtimeOptions}
		{loadingRuntimeOptions}
		{providerInfoLoaded}
		{loadingModels}
		{modelGroups}
		{modelCapabilities}
		{activeProvider}
		{activeModel}
		{thinkingLevels}
		{approvalMode}
		{switchingModel}
		{switchingThinking}
		{switchingApproval}
		onEnsureRuntimeOptions={(force) => {
			if (agent) void ensureRuntimeOptions(agent, force);
		}}
		onSelectRuntimeModel={(model, level) => void selectRuntimeModel(model, level)}
		onSelectRuntimePermission={(mode) => void switchRuntimePermission(mode)}
		onSelectRuntimeSessionMode={(mode) => void switchRuntimeSessionMode(mode)}
		onSelectModel={(provider, model, level) => void selectModel(provider, model, level)}
		onSelectApproval={(mode) => void switchApproval(mode)}
	/>
{/if}
