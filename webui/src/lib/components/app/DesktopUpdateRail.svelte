<script lang="ts">
	import { page } from '$app/state';
	import { AlertCircle, Check, Download, Loader2, RotateCw, X } from 'lucide-svelte';
	import { portal } from '$lib/actions/portal';
	import { Button } from '$lib/components/ui/button';
	import { isDesktopApp } from '$lib/constants/api';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { desktopUpdatePhaseLabel, desktopUpdateStore } from '$lib/stores/desktopUpdate.svelte';
	import { formatSize } from '$lib/utils/format';

	interface Props {
		/** `sm` matches MiniRail (36px); `md` matches collapsed sidebar & FocusRail (40px). */
		size?: 'sm' | 'md';
	}

	let { size = 'sm' }: Props = $props();

	const { t } = useTranslation();

	const RING_R = 14;
	const RING_CIRC = 2 * Math.PI * RING_R;
	const CARD_WIDTH = 280;

	let triggerEl = $state<HTMLButtonElement | null>(null);
	let cardEl = $state<HTMLDivElement | null>(null);
	let open = $state(false);
	let pinned = $state(false);
	let cardStyle = $state('');
	let closeTimer: ReturnType<typeof setTimeout> | null = null;

	const desktopApp = $derived(Boolean(page.data.desktop) || isDesktopApp());
	const status = $derived(desktopUpdateStore.status);
	const checkResult = $derived(desktopUpdateStore.checkResult);
	const isApplying = $derived(desktopUpdateStore.isApplying);
	const isReadyToRestart = $derived(desktopUpdateStore.isReadyToRestart);
	const isAvailable = $derived(desktopUpdateStore.isAvailableUpdateVisible);
	const downloadPercent = $derived(desktopUpdateStore.downloadPercent);
	const targetVersion = $derived(desktopUpdateStore.targetVersion);
	const visible = $derived(desktopApp && desktopUpdateStore.isVisibleInShell);

	const isError = $derived(!isAvailable && status?.phase === 'error');
	const isDone = $derived(!isAvailable && status?.phase === 'done');
	const isIndeterminate = $derived(isApplying && downloadPercent === null);

	const showProgressBar = $derived(
		Boolean(
			!isAvailable &&
			status &&
			(status.phase === 'downloading' ||
				(isApplying && (status.bytesTotal > 0 || downloadPercent !== null)))
		)
	);

	const ringStrokeClass = $derived.by(() => {
		if (isError) return 'stroke-destructive';
		if (isReadyToRestart || isDone) return 'stroke-emerald-500';
		return 'stroke-primary';
	});

	const ringDashOffset = $derived.by(() => {
		if (isError || isReadyToRestart || isDone || isAvailable) return 0;
		if (downloadPercent === null) return RING_CIRC * 0.7;
		const frac = Math.max(0.03, Math.min(1, downloadPercent / 100));
		return RING_CIRC * (1 - frac);
	});

	const triggerAriaLabel = $derived.by(() => {
		const title = t('myaaw.about.indicator_title');
		if (isAvailable) {
			return targetVersion
				? `${title}: ${t('myaaw.about.update_available')} (${targetVersion})`
				: `${title}: ${t('myaaw.about.update_available')}`;
		}
		if (!status) return title;
		const phase = desktopUpdatePhaseLabel(status.phase);
		if (downloadPercent !== null && isApplying) {
			return `${title}: ${phase} (${downloadPercent}%)`;
		}
		return phase ? `${title}: ${phase}` : title;
	});

	$effect(() => {
		if (!visible && open) {
			closeImmediate();
		}
	});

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
		const maxWidth = Math.min(CARD_WIDTH, vw - 68);
		const left = Math.min(rect.right + 10, Math.max(12, vw - maxWidth - 12));
		const bottom = Math.max(12, Math.min(vh - 140, vh - rect.bottom));
		cardStyle = `left:${Math.round(left)}px;bottom:${Math.round(bottom)}px;width:${Math.round(maxWidth)}px;`;
	}

	function openCard() {
		clearCloseTimer();
		updateCardPosition();
		open = true;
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

	function handleOpenDetails() {
		closeImmediate();
		desktopUpdateStore.openAbout(false);
	}

	function handleDismiss() {
		closeImmediate();
		desktopUpdateStore.dismiss();
	}

	async function handleRestart() {
		await desktopUpdateStore.restartToUpdate();
	}

	async function handleDownload() {
		await desktopUpdateStore.startAvailableUpdate();
	}
</script>

{#if visible && (status || isAvailable)}
	<div class="flex flex-col items-center">
		<button
			bind:this={triggerEl}
			type="button"
			data-mini-rail-item="desktop-update"
			aria-label={triggerAriaLabel}
			title={triggerAriaLabel}
			aria-expanded={open}
			aria-haspopup="dialog"
			onpointerenter={handleTriggerPointerEnter}
			onpointerleave={handleTriggerPointerLeave}
			onclick={handleTriggerClick}
			class={[
				'relative flex items-center justify-center rounded-full border transition-all duration-150 focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:outline-none',
				size === 'md' ? 'size-10' : 'size-9',
				open
					? 'border-border bg-muted/95 shadow-sm ring-1 ring-border/70'
					: 'border-border/50 bg-background/70 hover:border-border hover:bg-muted/85 hover:shadow-xs'
			]}
		>
			<span
				class={[
					'relative flex items-center justify-center',
					size === 'md' ? 'size-[38px]' : 'size-[34px]'
				]}
			>
				<svg
					viewBox="0 0 36 36"
					class={[
						size === 'md' ? 'size-[38px] -rotate-90' : 'size-[34px] -rotate-90',
						isIndeterminate && 'animate-spin'
					]}
					aria-hidden="true"
				>
					<circle
						cx="18"
						cy="18"
						r={RING_R}
						fill="none"
						stroke-width="2.6"
						class="stroke-muted-foreground/18"
					/>
					<circle
						cx="18"
						cy="18"
						r={RING_R}
						fill="none"
						stroke-width="2.6"
						stroke-linecap="round"
						stroke-dasharray={RING_CIRC}
						stroke-dashoffset={ringDashOffset}
						class={[ringStrokeClass, 'transition-[stroke-dashoffset] duration-300']}
					/>
				</svg>
				<span class="pointer-events-none absolute inset-0 flex items-center justify-center">
					{#if isError}
						<AlertCircle
							class="{size === 'md' ? 'size-4' : 'size-3.5'} text-destructive"
							aria-hidden="true"
						/>
					{:else if isReadyToRestart}
						<RotateCw
							class="{size === 'md' ? 'size-4' : 'size-3.5'} text-emerald-600 dark:text-emerald-400"
							aria-hidden="true"
						/>
					{:else if isDone}
						<Check
							class="{size === 'md' ? 'size-4' : 'size-3.5'} text-emerald-600 dark:text-emerald-400"
							aria-hidden="true"
						/>
					{:else if isAvailable || downloadPercent !== null || status?.phase === 'downloading'}
						<Download
							class="{size === 'md' ? 'size-4' : 'size-3.5'} text-primary"
							aria-hidden="true"
						/>
					{:else}
						<Loader2
							class="{size === 'md' ? 'size-4' : 'size-3.5'} animate-spin text-primary"
							aria-hidden="true"
						/>
					{/if}
				</span>
			</span>
			{#if isReadyToRestart}
				<span
					aria-hidden="true"
					class="absolute -top-0.5 -right-0.5 size-2.5 rounded-full bg-emerald-500 ring-2 ring-card"
				></span>
			{:else if isAvailable}
				<span
					aria-hidden="true"
					class="absolute -top-0.5 -right-0.5 size-2.5 rounded-full bg-primary ring-2 ring-card"
				></span>
			{/if}
		</button>
	</div>

	{#if open}
		<div
			use:portal
			bind:this={cardEl}
			role="dialog"
			tabindex="-1"
			aria-label={t('myaaw.about.indicator_title')}
			data-desktop-update-card
			style={cardStyle}
			onpointerenter={handleCardPointerEnter}
			onpointerleave={handleCardPointerLeave}
			class="fixed z-50 rounded-xl border border-border bg-popover p-3.5 text-popover-foreground shadow-xl ring-1 ring-black/5 dark:ring-white/10"
		>
			<div class="mb-2.5 flex items-start justify-between gap-2">
				<div class="flex min-w-0 items-center gap-2">
					{#if isError}
						<AlertCircle class="size-4 shrink-0 text-destructive" aria-hidden="true" />
					{:else if isReadyToRestart}
						<RotateCw
							class="size-4 shrink-0 text-emerald-600 dark:text-emerald-400"
							aria-hidden="true"
						/>
					{:else if isDone}
						<Check
							class="size-4 shrink-0 text-emerald-600 dark:text-emerald-400"
							aria-hidden="true"
						/>
					{:else if isAvailable}
						<Download class="size-4 shrink-0 text-primary" aria-hidden="true" />
					{:else}
						<Loader2 class="size-4 shrink-0 animate-spin text-primary" aria-hidden="true" />
					{/if}
					<div class="min-w-0">
						<span class="block truncate text-xs font-semibold tracking-tight text-foreground">
							{t('myaaw.about.indicator_title')}
						</span>
						{#if targetVersion}
							<span class="block truncate font-mono text-[10px] text-muted-foreground/80">
								{targetVersion}
							</span>
						{/if}
					</div>
				</div>
				{#if isDone || isError || isAvailable}
					<button
						type="button"
						onclick={handleDismiss}
						title={t('myaaw.about.dismiss')}
						aria-label={t('myaaw.about.dismiss')}
						class="flex size-6 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
					>
						<X class="size-3.5" aria-hidden="true" />
					</button>
				{/if}
			</div>

			<div class="space-y-2.5">
				{#if isAvailable}
					<p class="text-xs leading-relaxed text-muted-foreground">
						{checkResult?.desktopUpdateAvailable
							? t('myaaw.about.auto_check_available_desc')
							: t('myaaw.about.cli_update_available')}
					</p>
					<Button
						size="sm"
						class="w-full"
						disabled={isApplying}
						onclick={() => void handleDownload()}
					>
						<Download class="size-3.5" aria-hidden="true" />
						{t('myaaw.about.download_action')}
					</Button>
				{:else if isError && status}
					<p class="text-xs leading-relaxed break-words text-destructive">
						{status.error || status.message || t('myaaw.about.update_error_title')}
					</p>
				{:else if isReadyToRestart}
					<p class="text-xs leading-relaxed text-muted-foreground">
						{t('myaaw.about.ready_to_restart_desc')}
					</p>
					<Button
						size="sm"
						class="w-full"
						disabled={isApplying}
						onclick={() => void handleRestart()}
					>
						<RotateCw class="size-3.5" aria-hidden="true" />
						{t('myaaw.about.restart_to_update')}
					</Button>
				{:else if isDone && status}
					<p class="text-xs leading-relaxed text-muted-foreground">
						{status.message ||
							(status.cliUpgraded && !status.desktopUpdated
								? t('myaaw.about.update_done_cli')
								: t('myaaw.about.update_done'))}
					</p>
				{:else if status}
					<div class="space-y-0.5">
						<p class="text-xs font-medium text-foreground">
							{desktopUpdatePhaseLabel(status.phase)}
						</p>
						{#if status.phase === 'restarting'}
							<p class="text-[11px] text-muted-foreground">
								{t('myaaw.about.restarting_hint')}
							</p>
						{:else if status.message}
							<p class="text-[11px] break-words text-muted-foreground">
								{status.message}
							</p>
						{/if}
					</div>

					{#if showProgressBar}
						<div class="space-y-1">
							<div class="h-1.5 w-full overflow-hidden rounded-full bg-muted">
								{#if downloadPercent !== null}
									<div
										class="h-full rounded-full bg-primary transition-[width] duration-200"
										style="width: {downloadPercent}%"
									></div>
								{:else}
									<div class="h-full w-1/3 animate-pulse rounded-full bg-primary"></div>
								{/if}
							</div>
							<div
								class="flex items-center justify-between text-[11px] text-muted-foreground tabular-nums"
							>
								<span>
									{#if status.bytesTotal > 0}
										{formatSize(status.bytesDownloaded)} / {formatSize(status.bytesTotal)}
									{:else if status.bytesDownloaded > 0}
										{formatSize(status.bytesDownloaded)}
									{/if}
								</span>
								{#if downloadPercent !== null}
									<span>{downloadPercent}%</span>
								{/if}
							</div>
						</div>
					{/if}
				{/if}

				<div class="border-t border-border/60 pt-2 text-[11px]">
					<button
						type="button"
						onclick={handleOpenDetails}
						class="inline-flex items-center gap-1 font-medium text-primary hover:underline"
					>
						{t('myaaw.about.view_details')}
					</button>
				</div>
			</div>
		</div>
	{/if}
{/if}
