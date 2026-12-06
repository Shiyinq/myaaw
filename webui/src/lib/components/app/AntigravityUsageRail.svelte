<script lang="ts">
	import { RefreshCw } from 'lucide-svelte';
	import ModelIcon from '$lib/components/common/ModelIcon.svelte';
	import { t } from '$lib/i18n';
	import { antigravityUsageStore } from '$lib/stores/antigravityUsage.svelte';
	import { preferences } from '$lib/stores/preferences.svelte';
	import { agentSelection } from '$lib/stores/selectedAgent.svelte';
	import type { AntigravityUsageBucket, AntigravityUsageGroup } from '$lib/types';

	interface Props {
		variant?: 'rail' | 'composer' | 'inline';
		activeModel?: string;
	}

	let { variant = 'rail', activeModel = '' }: Props = $props();

	const OUTER_R = 15;
	const INNER_R = 10.8;
	const OUTER_CIRC = 2 * Math.PI * OUTER_R;
	const INNER_CIRC = 2 * Math.PI * INNER_R;
	const MINI_R = 7;
	const MINI_CIRC = 2 * Math.PI * MINI_R;
	const CARD_WIDTH = 296;

	let triggerEl = $state<HTMLButtonElement | null>(null);
	let cardEl = $state<HTMLDivElement | null>(null);
	let open = $state(false);
	let pinned = $state(false);
	let cardStyle = $state('');
	let nowTick = $state(Date.now());
	let closeTimer: ReturnType<typeof setTimeout> | null = null;

	const hasAntigravityAgent = $derived(
		agentSelection.agents.some((a) => a.runtime_preset === 'antigravity')
	);
	const usage = $derived(antigravityUsageStore.data);
	const visible = $derived(
		variant === 'composer' ||
			variant === 'inline' ||
			hasAntigravityAgent ||
			Boolean(usage?.available && usage.groups.length > 0)
	);

	// Auto-fetch once when an Antigravity agent is present in the fleet or mounted in composer/settings.
	$effect(() => {
		if (variant !== 'composer' && variant !== 'inline' && !hasAntigravityAgent) return;
		void antigravityUsageStore.ensure();
	});

	// Refresh relative "Resets in ..." countdown while the detail card or inline panel is visible.
	$effect(() => {
		if (!open && variant !== 'inline') return;
		nowTick = Date.now();
		const id = setInterval(() => {
			nowTick = Date.now();
		}, 30_000);
		return () => clearInterval(id);
	});

	// Close on outside tap/click or Escape, and keep card anchored on resize.
	$effect(() => {
		if (!open) return;
		const onPointerDown = (e: PointerEvent) => {
			const target = e.target as Node | null;
			if (!target) return;
			if (triggerEl?.contains(target) || cardEl?.contains(target)) return;
			closeImmediate();
		};
		const onKeyDown = (e: KeyboardEvent) => {
			if (e.key === 'Escape') closeImmediate();
		};
		const onResize = () => updateCardPosition();
		window.addEventListener('pointerdown', onPointerDown, true);
		window.addEventListener('keydown', onKeyDown);
		window.addEventListener('resize', onResize);
		return () => {
			window.removeEventListener('pointerdown', onPointerDown, true);
			window.removeEventListener('keydown', onKeyDown);
			window.removeEventListener('resize', onResize);
		};
	});

	function clearCloseTimer() {
		if (closeTimer) {
			clearTimeout(closeTimer);
			closeTimer = null;
		}
	}

	function closeImmediate() {
		clearCloseTimer();
		open = false;
		pinned = false;
	}

	function scheduleClose() {
		if (pinned) return;
		clearCloseTimer();
		closeTimer = setTimeout(() => {
			open = false;
		}, 160);
	}

	function updateCardPosition() {
		if (!triggerEl) return;
		const rect = triggerEl.getBoundingClientRect();
		const vw = window.innerWidth;
		const vh = window.innerHeight;
		if (variant === 'composer') {
			const maxWidth = Math.min(CARD_WIDTH, vw - 24);
			const idealLeft = rect.left + rect.width / 2 - maxWidth / 2;
			const left = Math.max(12, Math.min(idealLeft, vw - maxWidth - 12));
			const bottom = Math.max(12, Math.min(vh - 120, vh - rect.top + 10));
			cardStyle = `left:${Math.round(left)}px;bottom:${Math.round(bottom)}px;width:${Math.round(maxWidth)}px;`;
			return;
		}
		const maxWidth = Math.min(CARD_WIDTH, vw - 68);
		const left = Math.min(rect.right + 10, Math.max(12, vw - maxWidth - 12));
		const bottom = Math.max(12, Math.min(vh - 120, vh - rect.bottom));
		cardStyle = `left:${Math.round(left)}px;bottom:${Math.round(bottom)}px;width:${Math.round(maxWidth)}px;`;
	}

	function openCard() {
		clearCloseTimer();
		updateCardPosition();
		open = true;
		void antigravityUsageStore.ensure();
	}

	function handleTriggerPointerEnter(e: PointerEvent) {
		if (e.pointerType !== 'mouse') return;
		openCard();
	}

	function handleTriggerPointerLeave(e: PointerEvent) {
		if (e.pointerType !== 'mouse') return;
		scheduleClose();
	}

	function handleCardPointerEnter(e: PointerEvent) {
		if (e.pointerType !== 'mouse') return;
		clearCloseTimer();
	}

	function handleCardPointerLeave(e: PointerEvent) {
		if (e.pointerType !== 'mouse') return;
		scheduleClose();
	}

	function handleTriggerClick() {
		if (open && pinned) {
			closeImmediate();
			return;
		}
		pinned = true;
		openCard();
	}

	function handleRefresh(e: MouseEvent) {
		e.stopPropagation();
		void antigravityUsageStore.refresh();
	}

	function clampFraction(v: number | undefined): number {
		if (typeof v !== 'number' || Number.isNaN(v)) return 0;
		return Math.max(0, Math.min(1, v));
	}

	function bucketPct(bucket: AntigravityUsageBucket | undefined): number {
		if (!bucket) return 0;
		return Math.round(clampFraction(bucket.remaining_fraction) * 100);
	}

	function ringColor(bucket: AntigravityUsageBucket | undefined): string {
		if (!bucket || bucket.disabled) return 'stroke-muted-foreground/20';
		const pct = bucketPct(bucket);
		if (pct <= 0) return 'stroke-amber-500/70';
		if (pct < 20) return 'stroke-red-500';
		if (pct < 50) return 'stroke-amber-500';
		return 'stroke-emerald-500';
	}

	function dashOffset(circ: number, bucket: AntigravityUsageBucket | undefined): number {
		if (!bucket || bucket.disabled) return circ;
		const frac = clampFraction(bucket.remaining_fraction);
		if (frac <= 0) return circ;
		return circ * (1 - frac);
	}

	function findBucket(
		group: AntigravityUsageGroup,
		windowKind: 'weekly' | '5h'
	): AntigravityUsageBucket | undefined {
		return group.buckets.find(
			(b) => b.window === windowKind || b.id.toLowerCase().includes(windowKind)
		);
	}

	function orderedBuckets(group: AntigravityUsageGroup): AntigravityUsageBucket[] {
		const weekly = findBucket(group, 'weekly');
		const fiveH = findBucket(group, '5h');
		const rest = group.buckets.filter((b) => b !== weekly && b !== fiveH);
		return [weekly, fiveH, ...rest].filter((b): b is AntigravityUsageBucket => Boolean(b));
	}

	function iconModelForGroup(group: AntigravityUsageGroup): string {
		const lower = group.name.toLowerCase();
		if (lower.includes('gemini')) return 'gemini';
		if (lower.includes('claude')) return 'claude';
		if (lower.includes('gpt') || lower.includes('openai')) return 'openai';
		return '';
	}

	function bucketLabel(bucket: AntigravityUsageBucket): string {
		if (bucket.window === 'weekly' || bucket.id.toLowerCase().includes('weekly')) {
			return t('myaaw.rail.antigravity_usage.weekly_limit');
		}
		if (bucket.window === '5h' || bucket.id.toLowerCase().includes('5h')) {
			return t('myaaw.rail.antigravity_usage.five_hour_limit');
		}
		return bucket.name;
	}

	function formatResetIn(resetTime: string | undefined, nowMs: number): string {
		if (!resetTime) return '';
		const ts = Date.parse(resetTime);
		if (Number.isNaN(ts)) return '';
		const diffSec = Math.max(0, Math.floor((ts - nowMs) / 1000));
		if (diffSec < 60) return t('myaaw.rail.antigravity_usage.resets_soon');
		const days = Math.floor(diffSec / 86400);
		const hours = Math.floor((diffSec % 86400) / 3600);
		const mins = Math.floor((diffSec % 3600) / 60);
		let parts = '';
		if (days > 0) {
			parts = hours > 0 ? `${days}d ${hours}h` : `${days}d`;
		} else if (hours > 0) {
			parts = mins > 0 ? `${hours}h ${mins}m` : `${hours}h`;
		} else {
			parts = `${mins}m`;
		}
		return t('myaaw.rail.antigravity_usage.resets_in', { time: parts });
	}

	const placeholderGroups: AntigravityUsageGroup[] = [
		{ name: 'Gemini Models', buckets: [] },
		{ name: 'Claude and GPT models', buckets: [] }
	];
	const displayGroups = $derived(
		usage && usage.groups.length > 0 ? usage.groups : placeholderGroups
	);

	const activeComposerGroup = $derived.by(() => {
		const lower = activeModel.toLowerCase();
		if (lower.includes('claude') || lower.includes('gpt') || lower.includes('openai')) {
			const match = displayGroups.find((g) => {
				const n = g.name.toLowerCase();
				return n.includes('claude') || n.includes('gpt');
			});
			if (match) return match;
		}
		if (lower.includes('gemini') || lower.includes('orchestrator')) {
			const match = displayGroups.find((g) => g.name.toLowerCase().includes('gemini'));
			if (match) return match;
		}
		return displayGroups[0];
	});

	const triggerGroups = $derived(
		variant === 'composer' ? (activeComposerGroup ? [activeComposerGroup] : []) : displayGroups
	);
	const hideComposerOnDesktop = $derived(
		variant === 'composer' &&
			preferences.value.shellMode !== 'focus' &&
			preferences.value.showAppNavRail
	);
</script>

{#if visible && variant === 'inline'}
	<div data-settings-antigravity-usage class="border-t border-border/60 bg-muted/15 px-4 py-3">
		<div class="mb-2.5 flex items-center justify-between gap-2">
			<div class="flex items-center gap-1.5">
				<ModelIcon runtimePreset="antigravity" class="size-3.5" />
				<span class="text-[11px] font-semibold tracking-tight text-muted-foreground">
					{t('myaaw.rail.antigravity_usage.title')}
				</span>
			</div>
			<button
				type="button"
				onclick={handleRefresh}
				disabled={antigravityUsageStore.loading || antigravityUsageStore.refreshing}
				title={t('myaaw.rail.antigravity_usage.refresh')}
				aria-label={t('myaaw.rail.antigravity_usage.refresh')}
				class="flex size-6 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-50"
			>
				<RefreshCw
					class={antigravityUsageStore.loading || antigravityUsageStore.refreshing
						? 'size-3 animate-spin'
						: 'size-3'}
				/>
			</button>
		</div>

		{#if antigravityUsageStore.loading && (!usage || usage.groups.length === 0)}
			<div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
				<div class="h-24 animate-pulse rounded-lg bg-muted/60"></div>
				<div class="h-24 animate-pulse rounded-lg bg-muted/60"></div>
			</div>
		{:else if antigravityUsageStore.error && (!usage || usage.groups.length === 0)}
			<p class="text-xs text-destructive">{antigravityUsageStore.error}</p>
		{:else if usage && usage.groups.length > 0}
			<div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
				{#each usage.groups as group (group.name)}
					{@const iconModel = iconModelForGroup(group)}
					<div class="space-y-2 rounded-lg border border-border/60 bg-background/70 px-3 py-2.5">
						<div class="flex items-center gap-1.5">
							<ModelIcon
								model={iconModel}
								runtimePreset={iconModel ? '' : 'antigravity'}
								class="size-3.5 shrink-0"
							/>
							<h4 class="truncate text-xs font-semibold text-foreground">{group.name}</h4>
						</div>

						<div class="space-y-2">
							{#each orderedBuckets(group) as bucket (bucket.id)}
								{@const pct = bucketPct(bucket)}
								{@const resetText = formatResetIn(bucket.reset_time, nowTick)}
								{@const isDepleted = !bucket.disabled && pct <= 0}
								<div class="flex items-start justify-between gap-2">
									<div class="min-w-0">
										<p class="text-xs leading-snug text-muted-foreground">
											{bucketLabel(bucket)}
										</p>
										{#if bucket.disabled}
											<p class="text-[11px] leading-snug text-muted-foreground/70">
												{t('myaaw.rail.antigravity_usage.disabled')}
											</p>
										{:else if resetText}
											<p class="text-[11px] leading-snug text-muted-foreground/80">
												{resetText}
											</p>
										{/if}
									</div>

									<div class="flex shrink-0 items-center gap-1.5 pt-0.5">
										<span
											class={[
												'text-xs tabular-nums',
												isDepleted
													? 'font-semibold text-amber-500'
													: bucket.disabled
														? 'text-muted-foreground/70'
														: 'text-muted-foreground'
											]}
										>
											{t('myaaw.rail.antigravity_usage.percent_left', { pct })}
										</span>
										{#if !bucket.disabled}
											<svg
												viewBox="0 0 18 18"
												class="size-[16px] shrink-0 -rotate-90"
												aria-hidden="true"
											>
												<circle
													cx="9"
													cy="9"
													r={MINI_R}
													fill="none"
													stroke-width="2"
													class="stroke-muted-foreground/25"
												/>
												{#if pct > 0}
													<circle
														cx="9"
														cy="9"
														r={MINI_R}
														fill="none"
														stroke-width="2"
														stroke-linecap="round"
														stroke-dasharray={MINI_CIRC}
														stroke-dashoffset={dashOffset(MINI_CIRC, bucket)}
														class={ringColor(bucket)}
													/>
												{/if}
											</svg>
										{/if}
									</div>
								</div>
							{/each}
						</div>
					</div>
				{/each}
			</div>
			{#if antigravityUsageStore.error}
				<p class="mt-2 text-[11px] text-destructive">{antigravityUsageStore.error}</p>
			{/if}
		{/if}
	</div>
{:else if visible}
	<div
		class={variant === 'composer'
			? hideComposerOnDesktop
				? 'flex shrink-0 items-center md:hidden'
				: 'flex shrink-0 items-center'
			: 'flex flex-col items-center'}
	>
		<button
			bind:this={triggerEl}
			type="button"
			data-mini-rail-item={variant === 'rail' ? 'antigravity-usage' : undefined}
			data-composer-antigravity-usage={variant === 'composer' ? '' : undefined}
			aria-label={t('myaaw.rail.antigravity_usage.title')}
			aria-expanded={open}
			aria-haspopup="dialog"
			onpointerenter={handleTriggerPointerEnter}
			onpointerleave={handleTriggerPointerLeave}
			onclick={handleTriggerClick}
			class={variant === 'composer'
				? [
						'relative flex size-7 shrink-0 items-center justify-center rounded-full transition-all duration-150 focus-visible:outline-none sm:size-8',
						open
							? 'bg-muted shadow-xs ring-1 ring-border/80'
							: 'bg-muted/50 hover:bg-muted hover:ring-1 hover:ring-border/60'
					]
				: [
						'group/agy relative flex w-10 flex-col items-center gap-1 rounded-full border px-0.5 py-1.5 transition-all duration-150',
						open
							? 'border-border bg-muted/95 shadow-sm ring-1 ring-border/70'
							: 'border-border/50 bg-background/70 hover:border-border hover:bg-muted/85 hover:shadow-xs'
					]}
		>
			{#if variant === 'rail'}
				<!-- Antigravity brand header inside unified capsule -->
				<span class="flex items-center justify-center pt-0.5 pb-0.5 opacity-90">
					<ModelIcon runtimePreset="antigravity" class="size-3.5" />
				</span>
			{/if}

			{#each triggerGroups as group (group.name)}
				{@const fiveH = findBucket(group, '5h')}
				{@const weekly = findBucket(group, 'weekly')}
				{@const iconModel = iconModelForGroup(group)}
				{@const isSkeleton = !usage || usage.groups.length === 0}
				<span
					class={variant === 'composer'
						? 'relative flex size-7 items-center justify-center sm:size-8'
						: 'relative flex size-[34px] items-center justify-center'}
				>
					<svg
						viewBox="0 0 36 36"
						class={[
							variant === 'composer' ? 'size-7 -rotate-90 sm:size-8' : 'size-[34px] -rotate-90',
							isSkeleton && 'animate-pulse'
						]}
						aria-hidden="true"
					>
						<!-- Outer track + progress (5-hour limit) -->
						<circle
							cx="18"
							cy="18"
							r={OUTER_R}
							fill="none"
							stroke-width="2.4"
							class="stroke-muted-foreground/18"
						/>
						{#if !isSkeleton && fiveH && !fiveH.disabled && bucketPct(fiveH) > 0}
							<circle
								cx="18"
								cy="18"
								r={OUTER_R}
								fill="none"
								stroke-width="2.4"
								stroke-linecap="round"
								stroke-dasharray={OUTER_CIRC}
								stroke-dashoffset={dashOffset(OUTER_CIRC, fiveH)}
								class={[ringColor(fiveH), 'transition-[stroke-dashoffset] duration-300']}
							/>
						{/if}

						<!-- Inner track + progress (Weekly limit) -->
						<circle
							cx="18"
							cy="18"
							r={INNER_R}
							fill="none"
							stroke-width="2.4"
							class="stroke-muted-foreground/18"
						/>
						{#if !isSkeleton && weekly && !weekly.disabled && bucketPct(weekly) > 0}
							<circle
								cx="18"
								cy="18"
								r={INNER_R}
								fill="none"
								stroke-width="2.4"
								stroke-linecap="round"
								stroke-dasharray={INNER_CIRC}
								stroke-dashoffset={dashOffset(INNER_CIRC, weekly)}
								class={[ringColor(weekly), 'transition-[stroke-dashoffset] duration-300']}
							/>
						{/if}
					</svg>
					<span class="pointer-events-none absolute inset-0 flex items-center justify-center">
						<ModelIcon
							model={iconModel}
							runtimePreset={iconModel ? '' : 'antigravity'}
							class={variant === 'composer' ? 'size-3 sm:size-3.5' : 'size-3.5'}
						/>
					</span>
				</span>
			{/each}
		</button>
	</div>

	{#if open}
		<div
			bind:this={cardEl}
			role="dialog"
			tabindex="-1"
			aria-label={t('myaaw.rail.antigravity_usage.title')}
			data-antigravity-usage-card
			style={cardStyle}
			onpointerenter={handleCardPointerEnter}
			onpointerleave={handleCardPointerLeave}
			class="fixed z-50 rounded-xl border border-border bg-popover p-3.5 text-popover-foreground shadow-xl ring-1 ring-black/5 dark:ring-white/10"
		>
			<!-- Header -->
			<div class="mb-3 flex items-center justify-between gap-2">
				<div class="flex items-center gap-2">
					<ModelIcon runtimePreset="antigravity" class="size-4" />
					<span class="text-xs font-semibold tracking-tight text-muted-foreground">
						{t('myaaw.rail.antigravity_usage.title')}
					</span>
				</div>
				<button
					type="button"
					onclick={handleRefresh}
					disabled={antigravityUsageStore.loading || antigravityUsageStore.refreshing}
					title={t('myaaw.rail.antigravity_usage.refresh')}
					aria-label={t('myaaw.rail.antigravity_usage.refresh')}
					class="flex size-6 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-50"
				>
					<RefreshCw
						class={antigravityUsageStore.loading || antigravityUsageStore.refreshing
							? 'size-3.5 animate-spin'
							: 'size-3.5'}
					/>
				</button>
			</div>

			{#if antigravityUsageStore.loading && (!usage || usage.groups.length === 0)}
				<div class="space-y-3 py-1">
					<div class="h-3.5 w-28 animate-pulse rounded bg-muted"></div>
					<div class="h-8 w-full animate-pulse rounded bg-muted/70"></div>
					<div class="h-3.5 w-36 animate-pulse rounded bg-muted"></div>
					<div class="h-8 w-full animate-pulse rounded bg-muted/70"></div>
				</div>
			{:else if antigravityUsageStore.error && (!usage || usage.groups.length === 0)}
				<p class="text-xs text-destructive">{antigravityUsageStore.error}</p>
			{:else if usage && usage.groups.length > 0}
				<div class="space-y-4">
					{#each usage.groups as group (group.name)}
						{@const iconModel = iconModelForGroup(group)}
						<div class="space-y-2.5">
							<div class="flex items-center gap-1.5">
								<ModelIcon
									model={iconModel}
									runtimePreset={iconModel ? '' : 'antigravity'}
									class="size-3.5 shrink-0"
								/>
								<h4 class="truncate text-sm font-semibold text-foreground">{group.name}</h4>
							</div>

							<div class="space-y-2.5">
								{#each orderedBuckets(group) as bucket (bucket.id)}
									{@const pct = bucketPct(bucket)}
									{@const resetText = formatResetIn(bucket.reset_time, nowTick)}
									{@const isDepleted = !bucket.disabled && pct <= 0}
									<div class="flex items-start justify-between gap-3">
										<div class="min-w-0">
											<p class="text-[13px] leading-snug text-muted-foreground">
												{bucketLabel(bucket)}
											</p>
											{#if bucket.disabled}
												<p class="text-[11px] leading-snug text-muted-foreground/70">
													{t('myaaw.rail.antigravity_usage.disabled')}
												</p>
											{:else if resetText}
												<p class="text-[11px] leading-snug text-muted-foreground/80">
													{resetText}
												</p>
											{/if}
										</div>

										<div class="flex shrink-0 items-center gap-2 pt-0.5">
											<span
												class={[
													'text-[13px] tabular-nums',
													isDepleted
														? 'font-semibold text-amber-500'
														: bucket.disabled
															? 'text-muted-foreground/70'
															: 'text-muted-foreground'
												]}
											>
												{t('myaaw.rail.antigravity_usage.percent_left', { pct })}
											</span>
											{#if !bucket.disabled}
												<svg
													viewBox="0 0 18 18"
													class="size-[18px] shrink-0 -rotate-90"
													aria-hidden="true"
												>
													<circle
														cx="9"
														cy="9"
														r={MINI_R}
														fill="none"
														stroke-width="2"
														class="stroke-muted-foreground/25"
													/>
													{#if pct > 0}
														<circle
															cx="9"
															cy="9"
															r={MINI_R}
															fill="none"
															stroke-width="2"
															stroke-linecap="round"
															stroke-dasharray={MINI_CIRC}
															stroke-dashoffset={dashOffset(MINI_CIRC, bucket)}
															class={ringColor(bucket)}
														/>
													{/if}
												</svg>
											{/if}
										</div>
									</div>
								{/each}
							</div>
						</div>
					{/each}
				</div>

				<!-- Subtle legend + error note -->
				<div
					class="mt-3 flex items-center justify-between border-t border-border/60 pt-2 text-[10px] text-muted-foreground/75"
				>
					<span>{t('myaaw.rail.antigravity_usage.ring_legend')}</span>
					{#if antigravityUsageStore.error}
						<span class="truncate text-destructive">{antigravityUsageStore.error}</span>
					{/if}
				</div>
			{/if}
		</div>
	{/if}
{/if}
