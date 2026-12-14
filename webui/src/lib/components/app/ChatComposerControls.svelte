<script lang="ts">
	import { browser } from '$app/environment';
	import {
		Check,
		ChevronDown,
		ChevronLeft,
		ChevronRight,
		Loader2,
		RotateCcw,
		ShieldCheck,
		ShieldOff
	} from 'lucide-svelte';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import AntigravityUsageRail from '$lib/components/app/AntigravityUsageRail.svelte';
	import CodexUsageRail from '$lib/components/app/CodexUsageRail.svelte';
	import ModelIcon from '$lib/components/common/ModelIcon.svelte';
	import { capabilityFor, type ModelGroup } from '$lib/stores/modelCatalog';
	import type {
		ModelCapabilitiesView,
		RuntimeOptionItem,
		RuntimeOptions,
		RuntimeView
	} from '$lib/types';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { formatRuntimeModelLabel, formatRuntimeModelValue } from '$lib/utils/runtimeTools';
	import { cn } from '$lib/utils';

	interface Props {
		open?: boolean;
		isExternalRuntime: boolean;
		runtimeConfig?: RuntimeView | null;
		runtimeOptions?: RuntimeOptions | null;
		loadingRuntimeOptions?: boolean;
		providerInfoLoaded?: boolean;
		loadingModels?: boolean;
		modelGroups?: ModelGroup[] | null;
		modelCapabilities?: ModelCapabilitiesView | null;
		activeProvider?: string;
		activeModel?: string;
		thinkingLevels?: Record<string, string>;
		approvalMode?: 'off' | 'manual';
		switchingModel?: boolean;
		switchingThinking?: boolean;
		switchingApproval?: boolean;
		onEnsureRuntimeOptions?: (force: boolean) => void;
		onSelectRuntimeModel: (model: string, level: string) => void;
		onSelectRuntimePermission: (mode: string) => void;
		onSelectRuntimeSessionMode: (mode: string) => void;
		onSelectModel: (provider: string, model: string, level: string) => void;
		onSelectApproval: (mode: 'off' | 'manual') => void;
	}

	let {
		open = $bindable(false),
		isExternalRuntime,
		runtimeConfig = null,
		runtimeOptions = null,
		loadingRuntimeOptions = false,
		providerInfoLoaded = false,
		loadingModels = false,
		modelGroups = null,
		modelCapabilities = null,
		activeProvider = '',
		activeModel = '',
		thinkingLevels = {},
		approvalMode = 'off',
		switchingModel = false,
		switchingThinking = false,
		switchingApproval = false,
		onEnsureRuntimeOptions,
		onSelectRuntimeModel,
		onSelectRuntimePermission,
		onSelectRuntimeSessionMode,
		onSelectModel,
		onSelectApproval
	}: Props = $props();

	const { t } = useTranslation();

	let openModelSub = $state<string | null>(null);
	let isCompactModelMenu = $state(false);
	let mobileThinkingTarget = $state<{
		kind: 'ext' | 'std';
		provider: string;
		model: string;
		label: string;
		options: { value: string; label: string }[];
		isActive: boolean;
	} | null>(null);

	$effect(() => {
		if (!browser) return;
		const mq = window.matchMedia('(max-width: 639px), (hover: none)');
		const sync = () => {
			isCompactModelMenu = mq.matches;
		};
		sync();
		mq.addEventListener('change', sync);
		return () => mq.removeEventListener('change', sync);
	});

	/** Gemini ids carry a `models/` namespace that the picker hides. */
	function modelDisplayName(model: string) {
		return model.startsWith('models/') ? model.slice('models/'.length) : model;
	}

	function formatTokenCount(tokens?: number | null) {
		if (!tokens) return '';
		if (tokens >= 1_000_000) return `${Number((tokens / 1_000_000).toFixed(1))}M`;
		if (tokens >= 1_000) return `${Math.round(tokens / 1_000)}K`;
		return String(tokens);
	}

	const CAPABILITY_CHIPS = [
		['thinking', 'myaaw.chat.model_cap_thinking'],
		['vision', 'myaaw.chat.model_cap_vision'],
		['function_calling', 'myaaw.chat.model_cap_tools'],
		['parallel_function_calling', 'myaaw.chat.model_cap_parallel'],
		['structured_outputs', 'myaaw.chat.model_cap_structured'],
		['json_mode', 'myaaw.chat.model_cap_json'],
		['streaming', 'myaaw.chat.model_cap_streaming'],
		['prompt_caching', 'myaaw.chat.model_cap_cache'],
		['batch_api', 'myaaw.chat.model_cap_batch']
	] as const;

	function capabilityChips(model: string) {
		const flags = capabilityFor(modelCapabilities, model)?.capabilities;
		if (!flags) return [];
		return CAPABILITY_CHIPS.filter(([key]) => flags[key] === true);
	}

	function contextWindowLabel(model: string) {
		return formatTokenCount(capabilityFor(modelCapabilities, model)?.context_window_tokens);
	}

	function modelStatusLabel(status?: string) {
		if (!status || status === 'active') return '';
		if (status === 'preview') return t('myaaw.chat.model_status_preview');
		if (status === 'deprecated') return t('myaaw.chat.model_status_deprecated');
		return t('myaaw.chat.model_status_unknown');
	}

	function thinkingOptions(model: string) {
		const entry = capabilityFor(modelCapabilities, model);
		if (entry?.capabilities?.thinking !== true) return [];
		const values = [...(entry.thinking?.effort_values ?? [])];
		if (
			entry.thinking?.can_disable === true &&
			!values.some((value) => value === 'none' || value === 'off')
		) {
			values.unshift('off');
		}
		return values;
	}

	function thinkingLabel(value: string) {
		if (value === 'none' || value === 'off') return t('myaaw.chat.thinking_off');
		if (value === 'xhigh') return 'XHigh';
		return value.charAt(0).toUpperCase() + value.slice(1);
	}

	function thinkingKey(provider: string, model: string) {
		return `${provider}:${model}`;
	}

	let activeThinkingKey = $derived(thinkingKey(activeProvider, activeModel));
	let activeThinkingOptions = $derived(thinkingOptions(activeModel));
	let activeThinkingValue = $derived(
		activeThinkingOptions.includes(thinkingLevels[activeThinkingKey] ?? '')
			? (thinkingLevels[activeThinkingKey] ?? '')
			: ''
	);

	let externalModelGroups = $derived.by(() => {
		const list = runtimeOptions?.models.options ?? [];
		const grouped = new Map<string, RuntimeOptionItem[]>();
		for (const item of list) {
			const key = item.group ?? '';
			const bucket = grouped.get(key);
			if (bucket) bucket.push(item);
			else grouped.set(key, [item]);
		}
		return Array.from(grouped.entries()).map(([group, items]) => ({ group, items }));
	});

	let activeExternalModelValue = $derived(
		runtimeConfig?.model?.trim() || runtimeOptions?.models.current?.trim() || ''
	);

	let activeExternalModelLabel = $derived.by(() => {
		const val = activeExternalModelValue;
		if (!val) return runtimeConfig?.preset || t('myaaw.chat.model_label');
		const match = (runtimeOptions?.models.options ?? []).find((item) => item.value === val);
		return match?.label || modelDisplayName(formatRuntimeModelValue(val));
	});

	function externalThinkingOptionsFor(item: RuntimeOptionItem): RuntimeOptionItem[] {
		if ((item.thinking_levels?.length ?? 0) > 0) {
			return (item.thinking_levels ?? []).map((lvl) => ({
				value: lvl,
				label: thinkingLabel(lvl)
			}));
		}
		const models = runtimeOptions?.models.options ?? [];
		const hasPerModel = models.some((m) => (m.thinking_levels?.length ?? 0) > 0);
		if (hasPerModel) return [];
		return runtimeOptions?.thinking.options ?? [];
	}

	let externalThinkingOptions = $derived.by((): RuntimeOptionItem[] => {
		if (!isExternalRuntime || !runtimeOptions) return [];
		const models = runtimeOptions.models.options ?? [];
		const hasPerModel = models.some((m) => (m.thinking_levels?.length ?? 0) > 0);
		if (hasPerModel) {
			const selected = activeExternalModelValue;
			const match = models.find((m) => m.value === selected);
			if (match) {
				return (match.thinking_levels ?? []).map((lvl) => ({
					value: lvl,
					label: thinkingLabel(lvl)
				}));
			}
		}
		return runtimeOptions.thinking.options ?? [];
	});

	let activeExternalThinkingValue = $derived(runtimeConfig?.thinking_level?.trim() ?? '');

	let activeExternalThinkingLabel = $derived.by(() => {
		if (activeExternalThinkingValue) {
			const match = externalThinkingOptions.find((o) => o.value === activeExternalThinkingValue);
			return match?.label || thinkingLabel(activeExternalThinkingValue);
		}
		const liveCurrent = runtimeOptions?.thinking.current?.trim() ?? '';
		if (liveCurrent) {
			const match = externalThinkingOptions.find((o) => o.value === liveCurrent);
			return match?.label || thinkingLabel(liveCurrent);
		}
		return t('myaaw.chat.thinking_default_short');
	});

	let externalApprovalOptions = $derived(runtimeOptions?.approval_modes.options ?? []);
	let externalSessionModeOptions = $derived(runtimeOptions?.session_modes.options ?? []);
	let showExternalPermissionMenu = $derived(
		isExternalRuntime &&
			(externalApprovalOptions.length > 0 ||
				externalSessionModeOptions.length > 0 ||
				Boolean(!runtimeOptions && runtimeConfig?.capabilities?.supports_approvals))
	);

	function tOr(key: string, fallback: string): string {
		const translated = t(key);
		return translated === key ? fallback : translated;
	}

	function runtimeApprovalLabel(item: RuntimeOptionItem): string {
		return tOr(`myaaw.chat.approval_runtime_${item.value}`, item.label);
	}

	function runtimeApprovalDescription(item: RuntimeOptionItem): string {
		if (!item.description) return '';
		return tOr(`myaaw.chat.approval_runtime_${item.value}_desc`, item.description);
	}

	let activeExternalPermission = $derived(runtimeConfig?.permission_mode || 'bridge');
	let activeExternalSessionMode = $derived(runtimeConfig?.session_mode?.trim() ?? '');
	let activeExternalPermissionLabel = $derived.by(() => {
		const permMatch = externalApprovalOptions.find((o) => o.value === activeExternalPermission);
		const permLabel = permMatch
			? runtimeApprovalLabel(permMatch)
			: activeExternalPermission === 'auto'
				? t('myaaw.chat.approval_full_access')
				: activeExternalPermission === 'read_only'
					? t('myaaw.chat.approval_read_only')
					: t('myaaw.chat.approval_manual');
		const modeVal =
			activeExternalSessionMode || runtimeOptions?.session_modes.current?.trim() || '';
		const modeMatch = externalSessionModeOptions.find((o) => o.value === modeVal);
		const modeLabel = modeMatch?.label || modeVal;
		if (externalApprovalOptions.length === 0 && modeLabel) return modeLabel;
		if (activeExternalSessionMode && modeLabel) return `${modeLabel} · ${permLabel}`;
		return permLabel;
	});
</script>

{#if isExternalRuntime}
	{#if runtimeConfig?.preset === 'antigravity'}
		<AntigravityUsageRail
			variant="composer"
			activeModel={`${runtimeConfig?.model || runtimeOptions?.models.current || ''} ${activeExternalModelLabel}`}
		/>
	{:else if runtimeConfig?.preset === 'codex'}
		<CodexUsageRail variant="composer" />
	{/if}
	<DropdownMenu.Root
		bind:open
		onOpenChange={(isOpen) => {
			if (!isOpen) {
				openModelSub = null;
				mobileThinkingTarget = null;
			}
			if (isOpen && !runtimeOptions) {
				onEnsureRuntimeOptions?.(false);
			}
		}}
	>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<button
					{...props}
					type="button"
					class="flex h-7 shrink-0 items-center justify-center rounded-full bg-muted/60 px-[7px] text-[11px] font-medium text-muted-foreground transition-[padding,background-color,color] duration-150 ease-out hover:bg-muted hover:text-foreground focus-visible:outline-none disabled:opacity-60 sm:h-8 sm:px-[9px] @[28rem]:px-2.5"
					disabled={switchingModel || switchingThinking}
					title={`${runtimeConfig?.preset ?? 'runtime'} · ${activeExternalModelLabel}${externalThinkingOptions.length > 0 ? ` · ${activeExternalThinkingLabel}` : ''}`}
					aria-label={t('myaaw.chat.model_picker')}
				>
					{#if switchingModel || switchingThinking || (loadingRuntimeOptions && !runtimeOptions)}
						<Loader2 class="h-3.5 w-3.5 shrink-0 animate-spin" />
					{:else}
						<ModelIcon
							model={runtimeConfig?.model ||
								runtimeOptions?.models.current ||
								activeExternalModelLabel}
							runtimePreset={runtimeConfig?.preset}
							runtimeType={runtimeConfig?.type}
							class="h-3.5 w-3.5"
						/>
					{/if}
					<span
						class="grid grid-cols-[0fr] opacity-0 transition-[grid-template-columns,opacity,margin] duration-150 ease-out @[28rem]:ml-1.5 @[28rem]:grid-cols-[1fr] @[28rem]:opacity-100"
					>
						<span class="flex min-w-0 items-center gap-1.5 overflow-hidden">
							<span class="max-w-36 truncate whitespace-nowrap text-foreground/90">
								{activeExternalModelLabel}
							</span>
							{#if activeExternalThinkingValue && externalThinkingOptions.length > 0}
								<span class="shrink-0 whitespace-nowrap font-normal text-muted-foreground/80">
									{activeExternalThinkingLabel}
								</span>
							{/if}
							<ChevronDown class="h-3 w-3 shrink-0 opacity-60" />
						</span>
					</span>
				</button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" side="top" class="w-76">
			{#if isCompactModelMenu && mobileThinkingTarget?.kind === 'ext'}
				{@const target = mobileThinkingTarget}
				<button
					type="button"
					class="flex min-h-10 w-full items-center gap-2 rounded-md px-2 py-2.5 text-left transition-colors hover:bg-muted active:bg-muted"
					aria-label={t('myaaw.common.back')}
					onclick={() => (mobileThinkingTarget = null)}
				>
					<ChevronLeft class="h-4 w-4 shrink-0 text-muted-foreground" />
					<ModelIcon
						model={`${target.model} ${target.label}`}
						provider={target.provider}
						runtimePreset={runtimeConfig?.preset}
						runtimeType={runtimeConfig?.type}
						class="h-3.5 w-3.5"
					/>
					<span class="min-w-0 flex-1 truncate text-xs font-medium">
						{target.label}
					</span>
				</button>
				<DropdownMenu.Separator />
				<DropdownMenu.Label class="text-[10px] tracking-wide text-muted-foreground uppercase">
					{t('myaaw.chat.thinking_level')}
				</DropdownMenu.Label>
				<button
					type="button"
					class="flex min-h-10 w-full items-center justify-between gap-2 rounded-md px-2 py-2 text-left text-xs transition-colors hover:bg-accent hover:text-accent-foreground active:bg-accent"
					onclick={() => {
						onSelectRuntimeModel(target.model, '');
						mobileThinkingTarget = null;
						open = false;
					}}
				>
					<span>{t('myaaw.chat.thinking_default')}</span>
					<Check
						class={cn(
							'h-3.5 w-3.5 shrink-0',
							target.isActive && !activeExternalThinkingValue ? 'opacity-100' : 'opacity-0'
						)}
					/>
				</button>
				<DropdownMenu.Separator />
				{#each target.options as lvl (lvl.value)}
					<button
						type="button"
						class="flex min-h-10 w-full items-center justify-between gap-2 rounded-md px-2 py-2 text-left text-xs transition-colors hover:bg-accent hover:text-accent-foreground active:bg-accent"
						onclick={() => {
							onSelectRuntimeModel(target.model, lvl.value);
							mobileThinkingTarget = null;
							open = false;
						}}
					>
						<span>{lvl.label}</span>
						<Check
							class={cn(
								'h-3.5 w-3.5 shrink-0',
								target.isActive && activeExternalThinkingValue === lvl.value
									? 'opacity-100'
									: 'opacity-0'
							)}
						/>
					</button>
				{/each}
			{:else}
				<div
					class="max-h-72 overflow-x-hidden overflow-y-auto [scrollbar-width:none] [-ms-overflow-style:none] [&::-webkit-scrollbar]:hidden"
					onscroll={() => {
						if (!isCompactModelMenu) openModelSub = null;
					}}
				>
					<div class="flex items-center justify-between gap-2 px-2 py-1.5">
						<span
							class="truncate text-[10px] font-semibold tracking-wide text-muted-foreground uppercase"
						>
							{runtimeConfig?.preset || runtimeConfig?.type}
						</span>
						<button
							type="button"
							class="grid h-6 w-6 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-50"
							disabled={loadingRuntimeOptions}
							title={t('myaaw.chat.runtime_refresh_models')}
							aria-label={t('myaaw.chat.runtime_refresh_models')}
							onclick={(e) => {
								e.stopPropagation();
								onEnsureRuntimeOptions?.(true);
							}}
						>
							<RotateCcw class={cn('h-3 w-3', loadingRuntimeOptions && 'animate-spin')} />
						</button>
					</div>
					<DropdownMenu.Separator />
					{#if loadingRuntimeOptions && !runtimeOptions}
						<div class="flex items-center gap-2 px-2 py-2 text-xs text-muted-foreground">
							<Loader2 class="h-3.5 w-3.5 animate-spin" />
							{t('myaaw.chat.model_loading')}
						</div>
					{:else}
						<DropdownMenu.Item
							class="items-start gap-2 py-1.5"
							onclick={() => onSelectRuntimeModel('', '')}
						>
							<ModelIcon
								model={runtimeOptions?.models.current || ''}
								runtimePreset={runtimeConfig?.preset}
								runtimeType={runtimeConfig?.type}
								class="mt-0.5 h-3.5 w-3.5"
							/>
							<span class="min-w-0 flex-1">
								<span class="block text-xs font-medium">{t('myaaw.chat.runtime_cli_default')}</span>
								{#if runtimeOptions?.models.current}
									<span class="block truncate font-mono text-[10px] text-muted-foreground">
										{formatRuntimeModelLabel(
											runtimeOptions.models.current,
											runtimeOptions.models.options
										)}
									</span>
								{/if}
							</span>
							<Check
								class={cn(
									'mt-0.5 h-3.5 w-3.5 shrink-0',
									!runtimeConfig?.model ? 'opacity-100' : 'opacity-0'
								)}
							/>
						</DropdownMenu.Item>
						{#if externalModelGroups.length > 0}
							<DropdownMenu.Separator />
							{#each externalModelGroups as grp, gIdx (grp.group)}
								{#if gIdx > 0}<DropdownMenu.Separator />{/if}
								<DropdownMenu.Group>
									{#if grp.group}
										<DropdownMenu.Label
											class="text-[10px] tracking-wide text-muted-foreground uppercase"
										>
											{grp.group}
										</DropdownMenu.Label>
									{/if}
									{#each grp.items as item (item.value)}
										{@const displayVal = formatRuntimeModelValue(item.value)}
										{@const itemThinking = externalThinkingOptionsFor(item)}
										{@const isActiveItem =
											runtimeConfig?.model === item.value ||
											(!runtimeConfig?.model && runtimeOptions?.models.current === item.value)}
										{#if itemThinking.length > 0 && !isCompactModelMenu}
											{@const subKey = `ext:${item.value}`}
											<DropdownMenu.Sub
												open={openModelSub === subKey}
												onOpenChange={(subOpen) => {
													if (subOpen) openModelSub = subKey;
													else if (openModelSub === subKey) openModelSub = null;
												}}
											>
												<DropdownMenu.SubTrigger
													class="items-start gap-2 py-1.5"
													onclick={() => {
														onSelectRuntimeModel(item.value, '');
														open = false;
													}}
												>
													<ModelIcon
														model={`${item.value} ${item.label}`}
														provider={grp.group}
														runtimePreset={runtimeConfig?.preset}
														runtimeType={runtimeConfig?.type}
														class="mt-0.5 h-3.5 w-3.5"
													/>
													<span class="min-w-0 flex-1">
														<span class="flex items-center gap-1.5">
															<span class="truncate text-xs font-medium">
																{item.label}
															</span>
															{#if isActiveItem && activeExternalThinkingValue}
																<span
																	class="shrink-0 text-[10px] font-normal text-muted-foreground"
																>
																	{activeExternalThinkingLabel}
																</span>
															{/if}
															{#if formatTokenCount(item.context_window)}
																<span class="ml-auto shrink-0 text-[9px] text-muted-foreground">
																	{t('myaaw.chat.context_window', {
																		count: formatTokenCount(item.context_window)
																	})}
																</span>
															{/if}
														</span>
														{#if item.label !== displayVal}
															<span
																class="block truncate font-mono text-[10px] text-muted-foreground"
															>
																{displayVal}
															</span>
														{/if}
														{#if item.thinking || item.vision}
															<span class="mt-1 flex flex-wrap gap-1">
																{#if item.thinking}
																	<span
																		class="rounded bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground"
																	>
																		{t('myaaw.chat.model_cap_thinking')}
																	</span>
																{/if}
																{#if item.vision}
																	<span
																		class="rounded bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground"
																	>
																		{t('myaaw.chat.model_cap_vision')}
																	</span>
																{/if}
															</span>
														{/if}
													</span>
													{#if isActiveItem}
														<Check class="mt-0.5 h-3.5 w-3.5 shrink-0" />
													{/if}
												</DropdownMenu.SubTrigger>
												<DropdownMenu.SubContent class="w-44">
													<DropdownMenu.Label
														class="text-[10px] tracking-wide text-muted-foreground uppercase"
													>
														{t('myaaw.chat.thinking_level')}
													</DropdownMenu.Label>
													<DropdownMenu.Item
														class="justify-between gap-2"
														onclick={() => onSelectRuntimeModel(item.value, '')}
													>
														<span>{t('myaaw.chat.thinking_default')}</span>
														<Check
															class={cn(
																'h-3.5 w-3.5 shrink-0',
																isActiveItem && !activeExternalThinkingValue
																	? 'opacity-100'
																	: 'opacity-0'
															)}
														/>
													</DropdownMenu.Item>
													<DropdownMenu.Separator />
													{#each itemThinking as lvl (lvl.value)}
														<DropdownMenu.Item
															class="justify-between gap-2"
															onclick={() => onSelectRuntimeModel(item.value, lvl.value)}
														>
															<span>{lvl.label}</span>
															<Check
																class={cn(
																	'h-3.5 w-3.5 shrink-0',
																	isActiveItem && activeExternalThinkingValue === lvl.value
																		? 'opacity-100'
																		: 'opacity-0'
																)}
															/>
														</DropdownMenu.Item>
													{/each}
												</DropdownMenu.SubContent>
											</DropdownMenu.Sub>
										{:else if itemThinking.length > 0}
											<div class="flex items-stretch gap-0.5 rounded-md">
												<button
													type="button"
													class="flex min-w-0 flex-1 items-start gap-2 rounded-md px-1.5 py-1.5 text-left transition-colors hover:bg-accent hover:text-accent-foreground"
													onclick={() => {
														onSelectRuntimeModel(item.value, '');
														open = false;
													}}
												>
													<ModelIcon
														model={`${item.value} ${item.label}`}
														provider={grp.group}
														runtimePreset={runtimeConfig?.preset}
														runtimeType={runtimeConfig?.type}
														class="mt-0.5 h-3.5 w-3.5"
													/>
													<span class="min-w-0 flex-1">
														<span class="flex items-center gap-1.5">
															<span class="truncate text-xs font-medium">
																{item.label}
															</span>
															{#if isActiveItem && activeExternalThinkingValue}
																<span
																	class="shrink-0 text-[10px] font-normal text-muted-foreground"
																>
																	{activeExternalThinkingLabel}
																</span>
															{/if}
															{#if formatTokenCount(item.context_window)}
																<span class="ml-auto shrink-0 text-[9px] text-muted-foreground">
																	{t('myaaw.chat.context_window', {
																		count: formatTokenCount(item.context_window)
																	})}
																</span>
															{/if}
														</span>
														{#if item.label !== displayVal}
															<span
																class="block truncate font-mono text-[10px] text-muted-foreground"
															>
																{displayVal}
															</span>
														{/if}
													</span>
													{#if isActiveItem}
														<Check class="mt-0.5 h-3.5 w-3.5 shrink-0" />
													{/if}
												</button>
												<button
													type="button"
													class="grid w-11 shrink-0 place-items-center self-stretch rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground active:bg-accent"
													aria-label={t('myaaw.chat.thinking_level')}
													onclick={(e) => {
														e.stopPropagation();
														mobileThinkingTarget = {
															kind: 'ext',
															provider: grp.group,
															model: item.value,
															label: item.label,
															options: itemThinking,
															isActive: isActiveItem
														};
													}}
												>
													<ChevronRight class="h-4 w-4" />
												</button>
											</div>
										{:else}
											<DropdownMenu.Item
												class="items-start gap-2 py-1.5"
												onclick={() => onSelectRuntimeModel(item.value, '')}
											>
												<ModelIcon
													model={`${item.value} ${item.label}`}
													provider={grp.group}
													runtimePreset={runtimeConfig?.preset}
													runtimeType={runtimeConfig?.type}
													class="mt-0.5 h-3.5 w-3.5"
												/>
												<span class="min-w-0 flex-1">
													<span class="flex items-center gap-1.5">
														<span class="truncate text-xs font-medium">
															{item.label}
														</span>
														{#if formatTokenCount(item.context_window)}
															<span class="ml-auto shrink-0 text-[9px] text-muted-foreground">
																{t('myaaw.chat.context_window', {
																	count: formatTokenCount(item.context_window)
																})}
															</span>
														{/if}
													</span>
													{#if item.label !== displayVal}
														<span
															class="block truncate font-mono text-[10px] text-muted-foreground"
														>
															{displayVal}
														</span>
													{/if}
													{#if item.thinking || item.vision}
														<span class="mt-1 flex flex-wrap gap-1">
															{#if item.thinking}
																<span
																	class="rounded bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground"
																>
																	{t('myaaw.chat.model_cap_thinking')}
																</span>
															{/if}
															{#if item.vision}
																<span
																	class="rounded bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground"
																>
																	{t('myaaw.chat.model_cap_vision')}
																</span>
															{/if}
														</span>
													{/if}
												</span>
												<Check
													class={cn(
														'mt-0.5 h-3.5 w-3.5 shrink-0',
														runtimeConfig?.model === item.value ? 'opacity-100' : 'opacity-0'
													)}
												/>
											</DropdownMenu.Item>
										{/if}
									{/each}
								</DropdownMenu.Group>
							{/each}
						{/if}
						{#if runtimeOptions?.warning}
							<p class="px-2 py-1.5 text-[10px] wrap-break-word text-amber-600 dark:text-amber-400">
								{runtimeOptions.warning}
							</p>
						{/if}
					{/if}
				</div>
			{/if}
		</DropdownMenu.Content>
	</DropdownMenu.Root>

	{#if showExternalPermissionMenu}
		<DropdownMenu.Root>
			<DropdownMenu.Trigger>
				{#snippet child({ props })}
					<button
						{...props}
						type="button"
						class="flex h-7 shrink-0 items-center justify-center rounded-full bg-muted/60 px-[7px] text-[11px] font-medium text-muted-foreground transition-[padding,background-color,color] duration-150 ease-out hover:bg-muted hover:text-foreground focus-visible:outline-none disabled:opacity-60 sm:h-8 sm:px-[9px] @[28rem]:px-2.5"
						disabled={switchingApproval}
						title={activeExternalPermissionLabel}
						aria-label={t('myaaw.chat.approval_picker')}
					>
						{#if switchingApproval}
							<Loader2 class="h-3.5 w-3.5 shrink-0 animate-spin" />
						{:else if activeExternalPermission === 'auto'}
							<ShieldOff class="h-3.5 w-3.5 shrink-0 text-red-500 dark:text-red-400" />
						{:else if activeExternalPermission === 'read_only'}
							<ShieldCheck class="h-3.5 w-3.5 shrink-0 text-sky-600 dark:text-sky-400" />
						{:else}
							<ShieldCheck class="h-3.5 w-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
						{/if}
						<span
							class="grid grid-cols-[0fr] opacity-0 transition-[grid-template-columns,opacity,margin] duration-150 ease-out @[28rem]:ml-1.5 @[28rem]:grid-cols-[1fr] @[28rem]:opacity-100"
						>
							<span class="flex min-w-0 items-center gap-1.5 overflow-hidden">
								<span class="whitespace-nowrap text-foreground/90">
									{activeExternalPermissionLabel}
								</span>
								<ChevronDown class="h-3 w-3 shrink-0 opacity-60" />
							</span>
						</span>
					</button>
				{/snippet}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="end" side="top" class="w-60">
				{#if externalApprovalOptions.length > 0}
					<DropdownMenu.Label class="text-[10px] tracking-wide text-muted-foreground uppercase">
						{t('myaaw.chat.runtime_tool_approvals')}
					</DropdownMenu.Label>
					{#each externalApprovalOptions as item (item.value)}
						<DropdownMenu.Item
							class="items-start gap-2"
							onclick={() => onSelectRuntimePermission(item.value)}
						>
							{#if item.value === 'auto'}
								<ShieldOff class="mt-0.5 h-4 w-4 shrink-0 text-red-500 dark:text-red-400" />
							{:else if item.value === 'read_only'}
								<ShieldCheck class="mt-0.5 h-4 w-4 shrink-0 text-sky-600 dark:text-sky-400" />
							{:else}
								<ShieldCheck
									class="mt-0.5 h-4 w-4 shrink-0 text-emerald-600 dark:text-emerald-400"
								/>
							{/if}
							<span class="min-w-0 flex-1">
								<span class="block">{runtimeApprovalLabel(item)}</span>
								{#if runtimeApprovalDescription(item)}
									<span class="block text-[10px] whitespace-normal text-muted-foreground">
										{runtimeApprovalDescription(item)}
									</span>
								{/if}
							</span>
							<Check
								class={cn(
									'mt-0.5 h-3.5 w-3.5 shrink-0',
									activeExternalPermission === item.value ? 'opacity-100' : 'opacity-0'
								)}
							/>
						</DropdownMenu.Item>
					{/each}
				{/if}
				{#if externalSessionModeOptions.length > 0}
					{#if externalApprovalOptions.length > 0}
						<DropdownMenu.Separator />
					{/if}
					<DropdownMenu.Label class="text-[10px] tracking-wide text-muted-foreground uppercase">
						{t('myaaw.chat.runtime_mode')}
					</DropdownMenu.Label>
					<DropdownMenu.Item
						class="items-start gap-2"
						onclick={() => onSelectRuntimeSessionMode('')}
					>
						<span class="min-w-0 flex-1">
							<span class="block">{t('myaaw.chat.runtime_cli_default')}</span>
							{#if runtimeOptions?.session_modes.current}
								<span class="block text-[10px] text-muted-foreground">
									{runtimeOptions.session_modes.current}
								</span>
							{/if}
						</span>
						<Check
							class={cn(
								'mt-0.5 h-3.5 w-3.5 shrink-0',
								!activeExternalSessionMode ? 'opacity-100' : 'opacity-0'
							)}
						/>
					</DropdownMenu.Item>
					{#each externalSessionModeOptions as item (item.value)}
						<DropdownMenu.Item
							class="items-start gap-2"
							onclick={() => onSelectRuntimeSessionMode(item.value)}
						>
							<span class="min-w-0 flex-1">
								<span class="block">{item.label}</span>
								{#if item.description}
									<span class="block text-[10px] whitespace-normal text-muted-foreground">
										{item.description}
									</span>
								{/if}
							</span>
							<Check
								class={cn(
									'mt-0.5 h-3.5 w-3.5 shrink-0',
									activeExternalSessionMode === item.value ? 'opacity-100' : 'opacity-0'
								)}
							/>
						</DropdownMenu.Item>
					{/each}
				{/if}
			</DropdownMenu.Content>
		</DropdownMenu.Root>
	{/if}
{:else}
	<DropdownMenu.Root
		bind:open
		onOpenChange={(isOpen) => {
			if (!isOpen) {
				openModelSub = null;
				mobileThinkingTarget = null;
			}
		}}
	>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<button
					{...props}
					type="button"
					class="flex h-7 shrink-0 items-center justify-center rounded-full bg-muted/60 px-[7px] text-[11px] font-medium text-muted-foreground transition-[padding,background-color,color] duration-150 ease-out hover:bg-muted hover:text-foreground focus-visible:outline-none disabled:opacity-60 sm:h-8 sm:px-[9px] @[28rem]:px-2.5"
					disabled={switchingModel || switchingThinking}
					title={activeProvider
						? `${activeProvider} · ${modelDisplayName(activeModel)}`
						: t('myaaw.chat.model_picker')}
					aria-label={t('myaaw.chat.model_picker')}
				>
					{#if switchingModel || switchingThinking}
						<Loader2 class="h-3.5 w-3.5 shrink-0 animate-spin" />
					{:else}
						<ModelIcon model={activeModel} provider={activeProvider} class="h-3.5 w-3.5" />
					{/if}
					<span
						class="grid grid-cols-[0fr] opacity-0 transition-[grid-template-columns,opacity,margin] duration-150 ease-out @[28rem]:ml-1.5 @[28rem]:grid-cols-[1fr] @[28rem]:opacity-100"
					>
						<span class="flex min-w-0 items-center gap-1.5 overflow-hidden">
							<span class="max-w-36 truncate whitespace-nowrap text-foreground/90">
								{activeModel ? modelDisplayName(activeModel) : t('myaaw.chat.model_label')}
							</span>
							{#if activeThinkingValue && activeThinkingOptions.length > 0}
								<span class="shrink-0 whitespace-nowrap font-normal text-muted-foreground/80">
									{thinkingLabel(activeThinkingValue)}
								</span>
							{/if}
							<ChevronDown class="h-3 w-3 shrink-0 opacity-60" />
						</span>
					</span>
				</button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" side="top" class="w-72">
			{#if isCompactModelMenu && mobileThinkingTarget?.kind === 'std'}
				{@const target = mobileThinkingTarget}
				<button
					type="button"
					class="flex min-h-10 w-full items-center gap-2 rounded-md px-2 py-2.5 text-left transition-colors hover:bg-muted active:bg-muted"
					aria-label={t('myaaw.common.back')}
					onclick={() => (mobileThinkingTarget = null)}
				>
					<ChevronLeft class="h-4 w-4 shrink-0 text-muted-foreground" />
					<ModelIcon model={target.model} provider={target.provider} class="h-3.5 w-3.5" />
					<span class="min-w-0 flex-1 truncate font-mono text-xs font-medium">
						{target.label}
					</span>
				</button>
				<DropdownMenu.Separator />
				<DropdownMenu.Label class="text-[10px] tracking-wide text-muted-foreground uppercase">
					{t('myaaw.chat.thinking_level')}
				</DropdownMenu.Label>
				<button
					type="button"
					class="flex min-h-10 w-full items-center justify-between gap-2 rounded-md px-2 py-2 text-left text-xs transition-colors hover:bg-accent hover:text-accent-foreground active:bg-accent"
					onclick={() => {
						onSelectModel(target.provider, target.model, '');
						mobileThinkingTarget = null;
						open = false;
					}}
				>
					<span>{t('myaaw.chat.thinking_default')}</span>
					<Check
						class={cn(
							'h-3.5 w-3.5 shrink-0',
							target.isActive && !activeThinkingValue ? 'opacity-100' : 'opacity-0'
						)}
					/>
				</button>
				<DropdownMenu.Separator />
				{#each target.options as lvl (lvl.value)}
					<button
						type="button"
						class="flex min-h-10 w-full items-center justify-between gap-2 rounded-md px-2 py-2 text-left text-xs transition-colors hover:bg-accent hover:text-accent-foreground active:bg-accent"
						onclick={() => {
							onSelectModel(target.provider, target.model, lvl.value);
							mobileThinkingTarget = null;
							open = false;
						}}
					>
						<span>{lvl.label}</span>
						<Check
							class={cn(
								'h-3.5 w-3.5 shrink-0',
								target.isActive && activeThinkingValue === lvl.value ? 'opacity-100' : 'opacity-0'
							)}
						/>
					</button>
				{/each}
			{:else}
				<div
					class="max-h-72 overflow-x-hidden overflow-y-auto [scrollbar-width:none] [-ms-overflow-style:none] [&::-webkit-scrollbar]:hidden"
					onscroll={() => {
						if (!isCompactModelMenu) openModelSub = null;
					}}
				>
					{#if (!providerInfoLoaded || loadingModels) && !modelGroups}
						<div class="flex items-center gap-2 px-2 py-2 text-xs text-muted-foreground">
							<Loader2 class="h-3.5 w-3.5 animate-spin" />
							{t('myaaw.chat.model_loading')}
						</div>
					{:else if !modelGroups || modelGroups.length === 0}
						<p class="px-2 py-1 text-xs text-muted-foreground">
							{t('myaaw.chat.model_none')}
						</p>
					{:else}
						{#each modelGroups as group, index (group.name)}
							{#if index > 0}<DropdownMenu.Separator />{/if}
							<DropdownMenu.Group>
								<DropdownMenu.Label
									class="flex items-center gap-1.5 text-[10px] tracking-wide uppercase"
								>
									<span class="truncate">{group.name}</span>
									{#if group.name === activeProvider}
										<span
											class="shrink-0 rounded-full bg-primary/10 px-1.5 py-0.5 text-[9px] font-medium text-primary normal-case"
										>
											{t('myaaw.chat.model_active')}
										</span>
									{/if}
								</DropdownMenu.Label>
								{#each group.models as model (model)}
									{@const capability = capabilityFor(modelCapabilities, model)}
									{@const chips = capabilityChips(model)}
									{@const modelThinking = thinkingOptions(model)}
									{@const isActiveModel = group.name === activeProvider && model === activeModel}
									{#if modelThinking.length > 0 && !isCompactModelMenu}
										{@const subKey = `std:${group.name}:${model}`}
										<DropdownMenu.Sub
											open={openModelSub === subKey}
											onOpenChange={(subOpen) => {
												if (subOpen) openModelSub = subKey;
												else if (openModelSub === subKey) openModelSub = null;
											}}
										>
											<DropdownMenu.SubTrigger
												class="items-start gap-2 py-1.5"
												onclick={() => {
													onSelectModel(group.name, model, '');
													open = false;
												}}
											>
												<ModelIcon {model} provider={group.name} class="mt-0.5 h-3.5 w-3.5" />
												<span class="min-w-0 flex-1">
													<span class="flex items-center gap-1.5">
														<span class="truncate font-mono text-xs">
															{modelDisplayName(model)}
														</span>
														{#if isActiveModel && activeThinkingValue}
															<span class="shrink-0 text-[10px] font-normal text-muted-foreground">
																{thinkingLabel(activeThinkingValue)}
															</span>
														{/if}
														{#if modelStatusLabel(capability?.status)}
															<span
																class="shrink-0 rounded-full border px-1.5 py-0.5 text-[9px] font-medium text-muted-foreground"
															>
																{modelStatusLabel(capability?.status)}
															</span>
														{/if}
														{#if contextWindowLabel(model)}
															<span class="ml-auto shrink-0 text-[9px] text-muted-foreground">
																{t('myaaw.chat.context_window', {
																	count: contextWindowLabel(model)
																})}
															</span>
														{/if}
													</span>
													{#if chips.length > 0}
														<span class="mt-1 flex flex-wrap gap-1">
															{#each chips as [key, labelKey] (key)}
																<span
																	class="rounded bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground"
																>
																	{t(labelKey)}
																</span>
															{/each}
														</span>
													{/if}
												</span>
												{#if isActiveModel}
													<Check class="mt-0.5 h-3.5 w-3.5 shrink-0" />
												{/if}
											</DropdownMenu.SubTrigger>
											<DropdownMenu.SubContent class="w-44">
												<DropdownMenu.Label
													class="text-[10px] tracking-wide text-muted-foreground uppercase"
												>
													{t('myaaw.chat.thinking_level')}
												</DropdownMenu.Label>
												<DropdownMenu.Item
													class="justify-between gap-2"
													onclick={() => onSelectModel(group.name, model, '')}
												>
													<span>{t('myaaw.chat.thinking_default')}</span>
													<Check
														class={cn(
															'h-3.5 w-3.5 shrink-0',
															isActiveModel && !activeThinkingValue ? 'opacity-100' : 'opacity-0'
														)}
													/>
												</DropdownMenu.Item>
												<DropdownMenu.Separator />
												{#each modelThinking as value (value)}
													<DropdownMenu.Item
														class="justify-between gap-2"
														onclick={() => onSelectModel(group.name, model, value)}
													>
														<span>{thinkingLabel(value)}</span>
														<Check
															class={cn(
																'h-3.5 w-3.5 shrink-0',
																isActiveModel && activeThinkingValue === value
																	? 'opacity-100'
																	: 'opacity-0'
															)}
														/>
													</DropdownMenu.Item>
												{/each}
											</DropdownMenu.SubContent>
										</DropdownMenu.Sub>
									{:else if modelThinking.length > 0}
										<div class="flex items-stretch gap-0.5 rounded-md">
											<button
												type="button"
												class="flex min-w-0 flex-1 items-start gap-2 rounded-md px-1.5 py-1.5 text-left transition-colors hover:bg-accent hover:text-accent-foreground"
												onclick={() => {
													onSelectModel(group.name, model, '');
													open = false;
												}}
											>
												<ModelIcon {model} provider={group.name} class="mt-0.5 h-3.5 w-3.5" />
												<span class="min-w-0 flex-1">
													<span class="flex items-center gap-1.5">
														<span class="truncate font-mono text-xs">
															{modelDisplayName(model)}
														</span>
														{#if isActiveModel && activeThinkingValue}
															<span class="shrink-0 text-[10px] font-normal text-muted-foreground">
																{thinkingLabel(activeThinkingValue)}
															</span>
														{/if}
														{#if contextWindowLabel(model)}
															<span class="ml-auto shrink-0 text-[9px] text-muted-foreground">
																{t('myaaw.chat.context_window', {
																	count: contextWindowLabel(model)
																})}
															</span>
														{/if}
													</span>
													{#if chips.length > 0}
														<span class="mt-1 flex flex-wrap gap-1">
															{#each chips as [key, labelKey] (key)}
																<span
																	class="rounded bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground"
																>
																	{t(labelKey)}
																</span>
															{/each}
														</span>
													{/if}
												</span>
												{#if isActiveModel}
													<Check class="mt-0.5 h-3.5 w-3.5 shrink-0" />
												{/if}
											</button>
											<button
												type="button"
												class="grid w-11 shrink-0 place-items-center self-stretch rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground active:bg-accent"
												aria-label={t('myaaw.chat.thinking_level')}
												onclick={(e) => {
													e.stopPropagation();
													mobileThinkingTarget = {
														kind: 'std',
														provider: group.name,
														model,
														label: modelDisplayName(model),
														options: modelThinking.map((v) => ({
															value: v,
															label: thinkingLabel(v)
														})),
														isActive: isActiveModel
													};
												}}
											>
												<ChevronRight class="h-4 w-4" />
											</button>
										</div>
									{:else}
										<DropdownMenu.Item
											class="items-start gap-2 py-1.5"
											onclick={() => onSelectModel(group.name, model, '')}
										>
											<ModelIcon {model} provider={group.name} class="mt-0.5 h-3.5 w-3.5" />
											<span class="min-w-0 flex-1">
												<span class="flex items-center gap-1.5">
													<span class="truncate font-mono text-xs">
														{modelDisplayName(model)}
													</span>
													{#if modelStatusLabel(capability?.status)}
														<span
															class="shrink-0 rounded-full border px-1.5 py-0.5 text-[9px] font-medium text-muted-foreground"
														>
															{modelStatusLabel(capability?.status)}
														</span>
													{/if}
													{#if contextWindowLabel(model)}
														<span class="ml-auto shrink-0 text-[9px] text-muted-foreground">
															{t('myaaw.chat.context_window', {
																count: contextWindowLabel(model)
															})}
														</span>
													{/if}
												</span>
												{#if chips.length > 0}
													<span class="mt-1 flex flex-wrap gap-1">
														{#each chips as [key, labelKey] (key)}
															<span
																class="rounded bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground"
															>
																{t(labelKey)}
															</span>
														{/each}
													</span>
												{/if}
											</span>
											<Check
												class={cn(
													'mt-0.5 h-3.5 w-3.5 shrink-0',
													isActiveModel ? 'opacity-100' : 'opacity-0'
												)}
											/>
										</DropdownMenu.Item>
									{/if}
								{/each}
								{#if group.models.length === 0}
									<p class="px-2 py-1 text-[11px] text-muted-foreground">
										{t('myaaw.chat.model_none')}
									</p>
								{/if}
								{#if group.warning}
									<p
										class="px-2 pb-1 text-[10px] wrap-break-word text-amber-600 dark:text-amber-400"
									>
										{group.warning}
									</p>
								{/if}
							</DropdownMenu.Group>
						{/each}
					{/if}
				</div>
			{/if}
		</DropdownMenu.Content>
	</DropdownMenu.Root>

	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<button
					{...props}
					type="button"
					class="flex h-7 shrink-0 items-center justify-center rounded-full bg-muted/60 px-[7px] text-[11px] font-medium text-muted-foreground transition-[padding,background-color,color] duration-150 ease-out hover:bg-muted hover:text-foreground focus-visible:outline-none disabled:opacity-60 sm:h-8 sm:px-[9px] @[28rem]:px-2.5"
					disabled={switchingApproval}
					title={approvalMode === 'off'
						? t('myaaw.chat.approval_full_access')
						: t('myaaw.chat.approval_manual')}
					aria-label={t('myaaw.chat.approval_picker')}
				>
					{#if switchingApproval}
						<Loader2 class="h-3.5 w-3.5 shrink-0 animate-spin" />
					{:else if approvalMode === 'off'}
						<ShieldOff class="h-3.5 w-3.5 shrink-0 text-red-500 dark:text-red-400" />
					{:else}
						<ShieldCheck class="h-3.5 w-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
					{/if}
					<span
						class="grid grid-cols-[0fr] opacity-0 transition-[grid-template-columns,opacity,margin] duration-150 ease-out @[28rem]:ml-1.5 @[28rem]:grid-cols-[1fr] @[28rem]:opacity-100"
					>
						<span class="flex min-w-0 items-center gap-1.5 overflow-hidden">
							<span class="whitespace-nowrap text-foreground/90">
								{approvalMode === 'off'
									? t('myaaw.chat.approval_full_access')
									: t('myaaw.chat.approval_manual')}
							</span>
							<ChevronDown class="h-3 w-3 shrink-0 opacity-60" />
						</span>
					</span>
				</button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" side="top" class="w-56">
			<DropdownMenu.Item class="items-start gap-2" onclick={() => onSelectApproval('off')}>
				<ShieldOff class="mt-0.5 h-4 w-4 shrink-0 text-red-500 dark:text-red-400" />
				<span class="min-w-0 flex-1">
					<span class="block">
						{t('myaaw.chat.approval_full_access')}
					</span>
					<span class="block text-[10px] whitespace-normal text-muted-foreground">
						{t('myaaw.chat.approval_full_access_desc')}
					</span>
				</span>
				<Check
					class={cn(
						'mt-0.5 h-3.5 w-3.5 shrink-0',
						approvalMode === 'off' ? 'opacity-100' : 'opacity-0'
					)}
				/>
			</DropdownMenu.Item>
			<DropdownMenu.Item class="items-start gap-2" onclick={() => onSelectApproval('manual')}>
				<ShieldCheck class="mt-0.5 h-4 w-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
				<span class="min-w-0 flex-1">
					<span class="block">
						{t('myaaw.chat.approval_manual')}
					</span>
					<span class="block text-[10px] whitespace-normal text-muted-foreground">
						{t('myaaw.chat.approval_manual_desc')}
					</span>
				</span>
				<Check
					class={cn(
						'mt-0.5 h-3.5 w-3.5 shrink-0',
						approvalMode === 'manual' ? 'opacity-100' : 'opacity-0'
					)}
				/>
			</DropdownMenu.Item>
		</DropdownMenu.Content>
	</DropdownMenu.Root>
{/if}
