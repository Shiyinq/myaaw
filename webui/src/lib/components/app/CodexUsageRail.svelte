<script lang="ts">
	import { RefreshCw } from 'lucide-svelte';
	import ModelIcon from '$lib/components/common/ModelIcon.svelte';
	import { t } from '$lib/i18n';
	import { codexUsageStore } from '$lib/stores/codexUsage.svelte';
	import { preferences } from '$lib/stores/preferences.svelte';
	import { agentSelection } from '$lib/stores/selectedAgent.svelte';
	import type { CodexUsageWindow } from '$lib/types';

	interface Props {
		variant?: 'rail' | 'composer' | 'inline';
	}

	let { variant = 'rail' }: Props = $props();

	const SINGLE_R = 14;
	const SINGLE_CIRC = 2 * Math.PI * SINGLE_R;
	const OUTER_R = 15;
	const INNER_R = 10.8;
	const OUTER_CIRC = 2 * Math.PI * OUTER_R;
	const INNER_CIRC = 2 * Math.PI * INNER_R;
	const MINI_R = 7;
	const MINI_CIRC = 2 * Math.PI * MINI_R;
	const CARD_WIDTH = 280;

	let triggerEl = $state<HTMLButtonElement | null>(null);
	let cardEl = $state<HTMLDivElement | null>(null);
	let open = $state(false);
	let pinned = $state(false);
	let cardStyle = $state('');
	let nowTick = $state(Date.now());
	let closeTimer: ReturnType<typeof setTimeout> | null = null;

	const hasCodexAgent = $derived(agentSelection.agents.some((a) => a.runtime_preset === 'codex'));
	const usage = $derived(codexUsageStore.data);
	const windows = $derived(usage?.windows ?? []);
	const isDual = $derived(windows.length >= 2);
	const visible = $derived(
		variant === 'composer' ||
			variant === 'inline' ||
			hasCodexAgent ||
			Boolean(usage?.available && windows.length > 0)
	);
	const hideComposerOnDesktop = $derived(
		variant === 'composer' &&
			preferences.value.shellMode !== 'focus' &&
			preferences.value.showAppNavRail
	);

	// Auto-fetch once when a Codex agent is present or mounted in composer/settings.
	$effect(() => {
		if (variant !== 'composer' && variant !== 'inline' && !hasCodexAgent) return;
		void codexUsageStore.ensure();
	});

	// Refresh relative "Resets in ..." countdown while visible.
	$effect(() => {
		if (!open && variant !== 'inline') return;
		nowTick = Date.now();
		const id = setInterval(() => {
			nowTick = Date.now();
		}, 30_000);
		return () => clearInterval(id);
	});

	// Close popover on outside tap/click or Escape, and keep anchored on resize.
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
		void codexUsageStore.ensure();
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
		void codexUsageStore.refresh();
	}

	function clampFraction(v: number | undefined): number {
		if (typeof v !== 'number' || Number.isNaN(v)) return 0;
		return Math.max(0, Math.min(1, v));
	}

	function windowPct(w: CodexUsageWindow | undefined): number {
		if (!w) return 0;
		return Math.round(clampFraction(w.remaining_fraction) * 100);
	}

	function ringColor(w: CodexUsageWindow | undefined): string {
		if (!w) return 'stroke-muted-foreground/20';
		const pct = windowPct(w);
		if (pct <= 0) return 'stroke-amber-500/70';
		if (pct < 20) return 'stroke-red-500';
		if (pct < 50) return 'stroke-amber-500';
		return 'stroke-emerald-500';
	}

	function dashOffset(circ: number, w: CodexUsageWindow | undefined): number {
		if (!w) return circ;
		const frac = clampFraction(w.remaining_fraction);
		if (frac <= 0) return circ;
		return circ * (1 - frac);
	}

	function windowLabel(w: CodexUsageWindow): string {
		if (w.window === 'weekly') return t('myaaw.rail.codex_usage.weekly_limit');
		if (w.window === '5h') return t('myaaw.rail.codex_usage.five_hour_limit');
		return w.name;
	}

	function shortWindowTag(w: CodexUsageWindow): string {
		if (w.window === 'weekly') return t('myaaw.rail.codex_usage.weekly_limit');
		if (w.window === '5h') return '5h';
		return w.window;
	}

	function formatPlanLabel(plan: string | undefined): string {
		if (!plan) return '';
		const clean = plan.trim();
		if (!clean) return '';
		const titled = clean.charAt(0).toUpperCase() + clean.slice(1);
		return t('myaaw.rail.codex_usage.plan_source', { plan: titled });
	}

	function formatResetIn(resetTime: string | undefined, nowMs: number): string {
		if (!resetTime) return '';
		const ts = Date.parse(resetTime);
		if (Number.isNaN(ts)) return '';
		const diffSec = Math.max(0, Math.floor((ts - nowMs) / 1000));
		if (diffSec < 60) return t('myaaw.rail.codex_usage.resets_soon');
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
		return t('myaaw.rail.codex_usage.resets_in', { time: parts });
	}

	// Display longer window (weekly) first in card rows, matching Antigravity & ChatGPT web UI.
	const cardWindows = $derived(
		[...windows].sort((a, b) => (b.window_duration_mins ?? 0) - (a.window_duration_mins ?? 0))
	);
	const isSkeleton = $derived(!usage || (codexUsageStore.loading && windows.length === 0));
</script>

{#if visible && variant === 'inline'}
	<div data-settings-codex-usage class="border-t border-border/60 bg-muted/15 px-4 py-3">
		<div class="mb-2.5 flex items-center justify-between gap-2">
			<div class="flex items-center gap-1.5">
				<ModelIcon runtimePreset="codex" class="size-3.5" />
				<span class="text-[11px] font-semibold tracking-tight text-muted-foreground">
					{t('myaaw.rail.codex_usage.title')}
				</span>
				{#if usage?.plan_type}
					<span
						class="rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
					>
						{formatPlanLabel(usage.plan_type)}
					</span>
				{/if}
			</div>
			<button
				type="button"
				onclick={handleRefresh}
				disabled={codexUsageStore.loading || codexUsageStore.refreshing}
				title={t('myaaw.rail.codex_usage.refresh')}
				aria-label={t('myaaw.rail.codex_usage.refresh')}
				class="flex size-6 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-50"
			>
				<RefreshCw
					class={codexUsageStore.loading || codexUsageStore.refreshing
						? 'size-3 animate-spin'
						: 'size-3'}
				/>
			</button>
		</div>

		{#if codexUsageStore.loading && windows.length === 0}
			<div class="h-16 animate-pulse rounded-lg bg-muted/60"></div>
		{:else if codexUsageStore.error && windows.length === 0}
			<p class="text-xs text-destructive">{codexUsageStore.error}</p>
		{:else if usage}
			<div class="rounded-lg border border-border/60 bg-background/70 px-3 py-2.5">
				<div class="space-y-2">
					{#each cardWindows as win (win.id)}
						{@const pct = windowPct(win)}
						{@const resetText = formatResetIn(win.reset_time, nowTick)}
						{@const isDepleted = pct <= 0}
						<div class="flex items-start justify-between gap-2">
							<div class="min-w-0">
								<p class="text-xs leading-snug text-muted-foreground">{windowLabel(win)}</p>
								{#if resetText}
									<p class="text-[11px] leading-snug text-muted-foreground/80">{resetText}</p>
								{/if}
							</div>
							<div class="flex shrink-0 items-center gap-1.5 pt-0.5">
								<span
									class={[
										'text-xs tabular-nums',
										isDepleted ? 'font-semibold text-amber-500' : 'text-muted-foreground'
									]}
								>
									{t('myaaw.rail.codex_usage.percent_left', { pct })}
								</span>
								<svg viewBox="0 0 18 18" class="size-[16px] shrink-0 -rotate-90" aria-hidden="true">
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
											stroke-dashoffset={dashOffset(MINI_CIRC, win)}
											class={ringColor(win)}
										/>
									{/if}
								</svg>
							</div>
						</div>
					{/each}

					{#if usage.credits}
						<div
							class="flex items-center justify-between border-t border-border/50 pt-2 text-xs text-muted-foreground"
						>
							<span>{t('myaaw.rail.codex_usage.credits')}</span>
							<span class="tabular-nums">
								{#if usage.credits.unlimited}
									{t('myaaw.rail.codex_usage.credits_unlimited')}
								{:else}
									{t('myaaw.rail.codex_usage.credits_balance', {
										balance: usage.credits.balance || '0'
									})}
								{/if}
							</span>
						</div>
					{/if}
				</div>
			</div>
			{#if codexUsageStore.error}
				<p class="mt-2 text-[11px] text-destructive">{codexUsageStore.error}</p>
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
			data-mini-rail-item={variant === 'rail' ? 'codex-usage' : undefined}
			data-composer-codex-usage={variant === 'composer' ? '' : undefined}
			aria-label={t('myaaw.rail.codex_usage.title')}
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
						'relative flex size-9 items-center justify-center rounded-full border transition-all duration-150',
						open
							? 'border-border bg-muted/95 shadow-sm ring-1 ring-border/70'
							: 'border-border/50 bg-background/70 hover:border-border hover:bg-muted/85 hover:shadow-xs'
					]}
		>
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
					{#if isDual}
						<!-- Outer track + progress (shorter window, e.g. 5h) -->
						<circle
							cx="18"
							cy="18"
							r={OUTER_R}
							fill="none"
							stroke-width="2.4"
							class="stroke-muted-foreground/18"
						/>
						{#if !isSkeleton && windowPct(windows[0]) > 0}
							<circle
								cx="18"
								cy="18"
								r={OUTER_R}
								fill="none"
								stroke-width="2.4"
								stroke-linecap="round"
								stroke-dasharray={OUTER_CIRC}
								stroke-dashoffset={dashOffset(OUTER_CIRC, windows[0])}
								class={[ringColor(windows[0]), 'transition-[stroke-dashoffset] duration-300']}
							/>
						{/if}

						<!-- Inner track + progress (longer window, e.g. Weekly) -->
						<circle
							cx="18"
							cy="18"
							r={INNER_R}
							fill="none"
							stroke-width="2.4"
							class="stroke-muted-foreground/18"
						/>
						{#if !isSkeleton && windowPct(windows[1]) > 0}
							<circle
								cx="18"
								cy="18"
								r={INNER_R}
								fill="none"
								stroke-width="2.4"
								stroke-linecap="round"
								stroke-dasharray={INNER_CIRC}
								stroke-dashoffset={dashOffset(INNER_CIRC, windows[1])}
								class={[ringColor(windows[1]), 'transition-[stroke-dashoffset] duration-300']}
							/>
						{/if}
					{:else}
						<!-- Single dynamic ring when Codex returns 1 window (e.g. Weekly only) -->
						<circle
							cx="18"
							cy="18"
							r={SINGLE_R}
							fill="none"
							stroke-width="2.6"
							class="stroke-muted-foreground/18"
						/>
						{#if !isSkeleton && windows[0] && windowPct(windows[0]) > 0}
							<circle
								cx="18"
								cy="18"
								r={SINGLE_R}
								fill="none"
								stroke-width="2.6"
								stroke-linecap="round"
								stroke-dasharray={SINGLE_CIRC}
								stroke-dashoffset={dashOffset(SINGLE_CIRC, windows[0])}
								class={[ringColor(windows[0]), 'transition-[stroke-dashoffset] duration-300']}
							/>
						{/if}
					{/if}
				</svg>
				<span class="pointer-events-none absolute inset-0 flex items-center justify-center">
					<ModelIcon
						runtimePreset="codex"
						class={variant === 'composer' ? 'size-3 sm:size-3.5' : 'size-3.5'}
					/>
				</span>
			</span>
		</button>
	</div>

	{#if open}
		<div
			bind:this={cardEl}
			role="dialog"
			tabindex="-1"
			aria-label={t('myaaw.rail.codex_usage.title')}
			data-codex-usage-card
			style={cardStyle}
			onpointerenter={handleCardPointerEnter}
			onpointerleave={handleCardPointerLeave}
			class="fixed z-50 rounded-xl border border-border bg-popover p-3.5 text-popover-foreground shadow-xl ring-1 ring-black/5 dark:ring-white/10"
		>
			<!-- Header -->
			<div class="mb-3 flex items-center justify-between gap-2">
				<div class="flex min-w-0 items-center gap-2">
					<ModelIcon runtimePreset="codex" class="size-4 shrink-0" />
					<div class="min-w-0">
						<span class="block truncate text-xs font-semibold tracking-tight text-muted-foreground">
							{t('myaaw.rail.codex_usage.title')}
						</span>
						{#if usage?.plan_type}
							<span class="block truncate text-[10px] text-muted-foreground/80">
								{formatPlanLabel(usage.plan_type)}
							</span>
						{/if}
					</div>
				</div>
				<button
					type="button"
					onclick={handleRefresh}
					disabled={codexUsageStore.loading || codexUsageStore.refreshing}
					title={t('myaaw.rail.codex_usage.refresh')}
					aria-label={t('myaaw.rail.codex_usage.refresh')}
					class="flex size-6 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-50"
				>
					<RefreshCw
						class={codexUsageStore.loading || codexUsageStore.refreshing
							? 'size-3.5 animate-spin'
							: 'size-3.5'}
					/>
				</button>
			</div>

			{#if codexUsageStore.loading && windows.length === 0}
				<div class="space-y-2.5 py-1">
					<div class="h-8 w-full animate-pulse rounded bg-muted/70"></div>
					<div class="h-8 w-full animate-pulse rounded bg-muted/70"></div>
				</div>
			{:else if codexUsageStore.error && windows.length === 0}
				<p class="text-xs text-destructive">{codexUsageStore.error}</p>
			{:else if usage}
				<div class="space-y-2.5">
					{#each cardWindows as win (win.id)}
						{@const pct = windowPct(win)}
						{@const resetText = formatResetIn(win.reset_time, nowTick)}
						{@const isDepleted = pct <= 0}
						<div class="flex items-start justify-between gap-3">
							<div class="min-w-0">
								<p class="text-[13px] leading-snug text-muted-foreground">{windowLabel(win)}</p>
								{#if resetText}
									<p class="text-[11px] leading-snug text-muted-foreground/80">{resetText}</p>
								{/if}
							</div>

							<div class="flex shrink-0 items-center gap-2 pt-0.5">
								<span
									class={[
										'text-[13px] tabular-nums',
										isDepleted ? 'font-semibold text-amber-500' : 'text-muted-foreground'
									]}
								>
									{t('myaaw.rail.codex_usage.percent_left', { pct })}
								</span>
								<svg viewBox="0 0 18 18" class="size-[18px] shrink-0 -rotate-90" aria-hidden="true">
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
											stroke-dashoffset={dashOffset(MINI_CIRC, win)}
											class={ringColor(win)}
										/>
									{/if}
								</svg>
							</div>
						</div>
					{/each}

					{#if usage.credits}
						<div
							class="flex items-center justify-between border-t border-border/60 pt-2.5 text-[13px] text-muted-foreground"
						>
							<span>{t('myaaw.rail.codex_usage.credits')}</span>
							<span class="tabular-nums">
								{#if usage.credits.unlimited}
									{t('myaaw.rail.codex_usage.credits_unlimited')}
								{:else}
									{t('myaaw.rail.codex_usage.credits_balance', {
										balance: usage.credits.balance || '0'
									})}
								{/if}
							</span>
						</div>
					{/if}
				</div>

				{#if isDual || codexUsageStore.error}
					<div
						class="mt-3 flex items-center justify-between border-t border-border/60 pt-2 text-[10px] text-muted-foreground/75"
					>
						{#if isDual}
							<span>
								{t('myaaw.rail.codex_usage.ring_legend_dual', {
									outer: shortWindowTag(windows[0]),
									inner: shortWindowTag(windows[1])
								})}
							</span>
						{/if}
						{#if codexUsageStore.error}
							<span class="truncate text-destructive">{codexUsageStore.error}</span>
						{/if}
					</div>
				{/if}
			{/if}
		</div>
	{/if}
{/if}
