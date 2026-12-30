<script lang="ts">
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { AlertCircle, CheckCircle2, Download, Loader2, RotateCw, X } from 'lucide-svelte';
	import DesktopUpdateRail from '$lib/components/app/DesktopUpdateRail.svelte';
	import { Button } from '$lib/components/ui/button';
	import { isDesktopApp } from '$lib/constants/api';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { desktopUpdatePhaseLabel, desktopUpdateStore } from '$lib/stores/desktopUpdate.svelte';
	import { formatSize } from '$lib/utils/format';

	interface Props {
		/** Icon-only collapsed sidebar rail (56px wide): shows a circular ring + popover. */
		compact?: boolean;
	}

	let { compact = false }: Props = $props();

	const { t } = useTranslation();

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

	const showProgressBar = $derived(
		Boolean(
			!isAvailable &&
			status &&
			(status.phase === 'downloading' ||
				(isApplying && (status.bytesTotal > 0 || downloadPercent !== null)))
		)
	);

	// Swap immediately to compact when collapsing so the wide card never gets
	// squeezed inside the shrinking 56px sidebar; delay revealing the expanded
	// card until the 200ms width animation finishes.
	let showCompact = $state(untrack(() => compact));
	$effect(() => {
		const target = compact;
		if (target === showCompact) return;
		if (target) {
			showCompact = true;
			return;
		}
		const timer = setTimeout(() => {
			showCompact = false;
		}, 180);
		return () => clearTimeout(timer);
	});
</script>

{#if visible && (status || isAvailable)}
	{#if showCompact}
		<div
			data-desktop-update-sidebar-compact
			class="flex shrink-0 flex-col items-center px-2 pt-1 pb-0.5"
		>
			<div class="mb-2 h-px w-6 bg-border" aria-hidden="true"></div>
			<DesktopUpdateRail size="md" />
		</div>
	{:else}
		<div data-desktop-update-sidebar class="mx-3 mb-1.5 shrink-0">
			<div
				class={[
					'rounded-xl border px-2.5 py-2 text-left transition-colors',
					isError
						? 'border-destructive/35 bg-destructive/8'
						: isReadyToRestart || isDone
							? 'border-emerald-500/35 bg-emerald-500/8'
							: isAvailable
								? 'border-primary/30 bg-primary/8'
								: 'border-border/75 bg-muted/35 hover:bg-muted/55'
				]}
			>
				<div class="flex items-start gap-2">
					<button
						type="button"
						onclick={() => desktopUpdateStore.openAbout(false)}
						class="flex min-w-0 flex-1 items-start gap-2 text-left focus-visible:outline-none"
					>
						{#if isError}
							<AlertCircle class="mt-0.5 size-3.5 shrink-0 text-destructive" aria-hidden="true" />
						{:else if isReadyToRestart}
							<RotateCw
								class="mt-0.5 size-3.5 shrink-0 text-emerald-600 dark:text-emerald-400"
								aria-hidden="true"
							/>
						{:else if isDone}
							<CheckCircle2
								class="mt-0.5 size-3.5 shrink-0 text-emerald-600 dark:text-emerald-400"
								aria-hidden="true"
							/>
						{:else if isAvailable || status?.phase === 'downloading'}
							<Download class="mt-0.5 size-3.5 shrink-0 text-primary" aria-hidden="true" />
						{:else}
							<Loader2
								class="mt-0.5 size-3.5 shrink-0 animate-spin text-primary"
								aria-hidden="true"
							/>
						{/if}

						<div class="min-w-0 flex-1">
							<div class="flex items-center justify-between gap-1.5">
								<span class="truncate text-xs font-medium text-foreground">
									{#if isAvailable}
										{checkResult?.desktopUpdateAvailable
											? t('myaaw.about.update_available')
											: t('myaaw.about.cli_update_available')}
									{:else if status}
										{desktopUpdatePhaseLabel(status.phase)}
									{/if}
								</span>
								{#if isApplying && downloadPercent !== null}
									<span class="shrink-0 text-[11px] font-medium text-muted-foreground tabular-nums">
										{downloadPercent}%
									</span>
								{:else if isReadyToRestart && targetVersion}
									<span
										class="shrink-0 font-mono text-[10px] text-emerald-700 dark:text-emerald-400"
									>
										{targetVersion}
									</span>
								{:else if isAvailable && targetVersion}
									<span class="shrink-0 font-mono text-[10px] text-primary">
										{targetVersion}
									</span>
								{/if}
							</div>

							{#if isAvailable}
								<p class="mt-0.5 truncate text-[11px] text-muted-foreground">
									{t('myaaw.about.auto_check_available_short')}
								</p>
							{:else if isError && status}
								<p class="mt-0.5 line-clamp-2 text-[11px] leading-snug text-destructive">
									{status.error || status.message || t('myaaw.about.update_error_title')}
								</p>
							{:else if isDone && status}
								<p class="mt-0.5 truncate text-[11px] text-muted-foreground">
									{status.message ||
										(status.cliUpgraded && !status.desktopUpdated
											? t('myaaw.about.update_done_cli')
											: t('myaaw.about.update_done'))}
								</p>
							{:else if isReadyToRestart}
								<p class="mt-0.5 truncate text-[11px] text-muted-foreground">
									{t('myaaw.about.ready_to_restart_short')}
								</p>
							{:else if status && status.bytesTotal > 0}
								<p class="mt-0.5 truncate text-[11px] text-muted-foreground tabular-nums">
									{formatSize(status.bytesDownloaded)} / {formatSize(status.bytesTotal)}
								</p>
							{:else if status?.message}
								<p class="mt-0.5 truncate text-[11px] text-muted-foreground">
									{status.message}
								</p>
							{/if}
						</div>
					</button>

					{#if isDone || isError || isAvailable}
						<button
							type="button"
							onclick={() => desktopUpdateStore.dismiss()}
							title={t('myaaw.about.dismiss')}
							aria-label={t('myaaw.about.dismiss')}
							class="-mt-0.5 -mr-1 flex size-5 shrink-0 items-center justify-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
						>
							<X class="size-3" aria-hidden="true" />
						</button>
					{/if}
				</div>

				{#if showProgressBar}
					<div class="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-muted">
						{#if downloadPercent !== null}
							<div
								class="h-full rounded-full bg-primary transition-[width] duration-200"
								style="width: {downloadPercent}%"
							></div>
						{:else}
							<div class="h-full w-1/3 animate-pulse rounded-full bg-primary"></div>
						{/if}
					</div>
				{/if}

				{#if isReadyToRestart}
					<Button
						size="xs"
						class="mt-2 w-full"
						disabled={isApplying}
						onclick={() => void desktopUpdateStore.restartToUpdate()}
					>
						<RotateCw class="size-3" aria-hidden="true" />
						{t('myaaw.about.restart_to_update')}
					</Button>
				{:else if isAvailable}
					<Button
						size="xs"
						class="mt-2 w-full"
						disabled={isApplying}
						onclick={() => void desktopUpdateStore.startAvailableUpdate()}
					>
						<Download class="size-3" aria-hidden="true" />
						{t('myaaw.about.download_action')}
					</Button>
				{/if}
			</div>
		</div>
	{/if}
{/if}
