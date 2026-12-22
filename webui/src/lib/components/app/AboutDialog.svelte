<script lang="ts">
	import { onDestroy } from 'svelte';
	import { page } from '$app/state';
	import * as Dialog from '$lib/components/ui/dialog';
	import * as Alert from '$lib/components/ui/alert';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Checkbox } from '$lib/components/ui/checkbox';
	import { Separator } from '$lib/components/ui/separator';
	import {
		AlertCircle,
		ArrowRight,
		Check,
		CheckCircle2,
		ChevronDown,
		ChevronRight,
		Copy,
		Download,
		ExternalLink,
		Globe,
		Loader2,
		RefreshCw,
		Terminal
	} from 'lucide-svelte';
	import {
		desktopStore,
		isUpdateActivePhase,
		isVersionOlder,
		type DesktopInfo,
		type DesktopUpdateCheck,
		type DesktopUpdatePhase,
		type DesktopUpdateStatus
	} from '$lib/stores/desktop.svelte';
	import { DEFAULT_API_BASE, isDesktopApp, normalizeApiBase } from '$lib/constants/api';
	import { apiBase } from '$lib/stores/apiBase.svelte';
	import { isAuthenticated } from '$lib/stores/authStatus.svelte';
	import { serverStore } from '$lib/stores/server.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { copyToClipboard } from '$lib/utils/clipboard';
	import { formatSize } from '$lib/utils/format';
	import { openExternalUrl } from '$lib/utils/openExternal';

	interface Props {
		open: boolean;
		autoCheck?: boolean;
	}

	let { open = $bindable(false), autoCheck = false }: Props = $props();

	const { t } = useTranslation();

	let desktopApp = $derived(Boolean(page.data.desktop) || isDesktopApp());

	let remoteServer = $derived.by(() => {
		const normalized = normalizeApiBase(apiBase.value);
		if (normalized === DEFAULT_API_BASE) {
			return { isRemote: false, host: null as string | null };
		}
		try {
			const parsed = new URL(normalized);
			const unwrapped = parsed.hostname.toLowerCase().replace(/^\[|\]$/g, '');
			if (unwrapped === 'localhost' || unwrapped === '127.0.0.1' || unwrapped === '::1') {
				return { isRemote: false, host: null as string | null };
			}
			return { isRemote: true, host: parsed.host || parsed.hostname };
		} catch {
			return { isRemote: false, host: null as string | null };
		}
	});

	let binaryLoading = $state(false);
	let binaryVersion = $state<string | null>(null);

	let desktopInfoLoading = $state(false);
	let desktopInfo = $state<DesktopInfo | null>(null);

	let checkingUpdates = $state(false);
	let checkError = $state<string | null>(null);
	let updateCheck = $state<DesktopUpdateCheck | null>(null);

	let includeLocalCli = $state(false);
	let startingApply = $state(false);
	let updateStatus = $state<DesktopUpdateStatus | null>(null);

	let logsExpanded = $state(false);
	let logsTouchedByUser = $state(false);
	let logsEl = $state<HTMLPreElement | null>(null);

	let copiedCommand = $state(false);
	let copiedTimer: number | undefined;

	let loadAbort: AbortController | null = null;
	let checkAbort: AbortController | null = null;
	let stopEvents: (() => void) | null = null;
	let wasOpen = false;
	let prevAutoCheck = false;
	let prevPhase: DesktopUpdatePhase | null = null;

	let isApplying = $derived(
		startingApply ||
			Boolean(updateStatus && (updateStatus.running || isUpdateActivePhase(updateStatus.phase)))
	);

	let desktopVersionDisplay = $derived.by(() => {
		const version = (desktopInfo?.version || updateCheck?.currentVersion || '').trim();
		if (version) return version;
		return page.data.webuiVersion || t('myaaw.about.unversioned');
	});

	let desktopPlatformDisplay = $derived.by(() => {
		const os = desktopInfo?.os || updateCheck?.os || '';
		const arch = desktopInfo?.arch || updateCheck?.arch || '';
		if (os && arch) return `${os}/${arch}`;
		return os || arch || '';
	});

	let localCliInstalled = $derived(
		Boolean(updateCheck?.localCli.installed || desktopInfo?.localCliInstalled)
	);

	let localCliNeedsUpdate = $derived(
		Boolean(
			updateCheck?.localCli.installed &&
			(updateCheck.localCli.updateAvailable || updateCheck.localCli.webuiUpdateAvailable)
		)
	);

	let desktopUpdateAvailable = $derived(Boolean(updateCheck?.desktopUpdateAvailable));

	let canSelfUpdateDesktop = $derived(
		updateCheck ? updateCheck.canSelfUpdate : (desktopInfo?.canSelfUpdate ?? true)
	);

	let cannotUpdateReason = $derived(
		updateCheck?.cannotUpdateReason || desktopInfo?.cannotUpdateReason || ''
	);

	let willUpdateDesktop = $derived(desktopUpdateAvailable && canSelfUpdateDesktop);
	let willUpgradeCli = $derived(localCliNeedsUpdate && includeLocalCli);
	let anyUpdateAvailable = $derived(desktopUpdateAvailable || localCliNeedsUpdate);

	let remoteBinaryOutdated = $derived(
		Boolean(
			remoteServer.isRemote &&
			updateCheck?.latestVersion &&
			binaryVersion &&
			isVersionOlder(binaryVersion, updateCheck.latestVersion)
		)
	);

	let downloadPercent = $derived.by(() => {
		if (!updateStatus) return null;
		if (updateStatus.bytesTotal > 0) {
			const pct = Math.round((updateStatus.bytesDownloaded / updateStatus.bytesTotal) * 100);
			return Math.max(0, Math.min(100, pct));
		}
		if (typeof updateStatus.progressPercent === 'number') {
			return Math.max(0, Math.min(100, Math.round(updateStatus.progressPercent)));
		}
		return null;
	});

	let showProgressBar = $derived(
		Boolean(
			updateStatus &&
			(updateStatus.phase === 'downloading' ||
				(isApplying && (updateStatus.bytesTotal > 0 || downloadPercent !== null)))
		)
	);

	let primaryActionLabel = $derived.by(() => {
		if (willUpdateDesktop && willUpgradeCli) return t('myaaw.about.update_all_and_restart');
		if (willUpdateDesktop) return t('myaaw.about.update_and_restart');
		return t('myaaw.about.upgrade_local_cli');
	});

	function phaseLabel(phase: DesktopUpdatePhase): string {
		switch (phase) {
			case 'checking':
				return t('myaaw.about.phase_checking');
			case 'upgrading_cli':
				return t('myaaw.about.phase_upgrading_cli');
			case 'downloading':
				return t('myaaw.about.phase_downloading');
			case 'verifying':
				return t('myaaw.about.phase_verifying');
			case 'installing':
				return t('myaaw.about.phase_installing');
			case 'restarting':
				return t('myaaw.about.phase_restarting');
			case 'done':
				return t('myaaw.about.phase_done');
			case 'error':
				return t('myaaw.about.phase_error');
			default:
				return '';
		}
	}

	function detachEvents() {
		stopEvents?.();
		stopEvents = null;
	}

	function applyIncomingStatus(next: DesktopUpdateStatus) {
		const previous = prevPhase;
		prevPhase = next.phase;
		updateStatus = next;

		if (!logsTouchedByUser && next.logs.length > 0) {
			if (next.phase === 'upgrading_cli' || next.phase === 'error') {
				logsExpanded = true;
			}
		}

		const active = next.running || isUpdateActivePhase(next.phase);
		if (!active) {
			detachEvents();
		}

		// When a CLI-only upgrade finishes without restarting the desktop shell,
		// refresh displayed versions and check status so the dialog stays accurate.
		if (next.phase === 'done' && previous !== 'done' && !next.desktopUpdated) {
			void refreshVersionsAfterCliUpgrade();
		}
	}

	function attachEvents() {
		if (stopEvents) return;
		stopEvents = desktopStore.subscribeEvents({
			onStatus: (status) => {
				applyIncomingStatus(status);
			}
		});
	}

	async function fetchBinaryVersion() {
		if (!isAuthenticated.value) {
			binaryVersion = null;
			binaryLoading = false;
			return;
		}
		binaryLoading = true;
		try {
			const info = await serverStore.fetchVersion();
			binaryVersion = info.version?.trim() || null;
		} catch {
			binaryVersion = null;
		} finally {
			binaryLoading = false;
		}
	}

	async function fetchDesktopMetadata(controller: AbortController) {
		const { signal } = controller;
		desktopInfoLoading = true;
		try {
			const info = await desktopStore.getInfo(signal);
			if (loadAbort === controller) {
				desktopInfo = info;
			}
		} catch {
			if (loadAbort === controller && !signal.aborted) {
				desktopInfo = null;
			}
		} finally {
			if (loadAbort === controller) {
				desktopInfoLoading = false;
			}
		}
	}

	async function syncUpdateStatus(signal: AbortSignal) {
		try {
			const status = await desktopStore.getStatus(signal);
			if (signal.aborted) return;
			if (status.phase !== 'idle' || status.running) {
				applyIncomingStatus(status);
				if (status.running || isUpdateActivePhase(status.phase)) {
					attachEvents();
				}
			} else if (!isApplying) {
				updateStatus = null;
				prevPhase = null;
			}
		} catch {
			// Ignore status probe errors if the updater endpoint is unavailable.
		}
	}

	async function refreshVersionsAfterCliUpgrade() {
		await fetchBinaryVersion();
		if (!desktopApp || !open) return;
		try {
			desktopInfo = await desktopStore.getInfo();
		} catch {
			// Keep previous desktop info on error.
		}
		try {
			const refreshed = await desktopStore.checkUpdate();
			updateCheck = refreshed;
			const cliNeeds =
				refreshed.localCli.installed &&
				(refreshed.localCli.updateAvailable || refreshed.localCli.webuiUpdateAvailable);
			includeLocalCli = cliNeeds && !remoteServer.isRemote;
		} catch {
			// Keep last check state if refresh fails.
		}
	}

	async function handleCheckUpdates() {
		if (!desktopApp || checkingUpdates || isApplying) return;
		checkAbort?.abort();
		const controller = new AbortController();
		checkAbort = controller;
		const { signal } = controller;

		checkingUpdates = true;
		checkError = null;
		if (updateStatus && !updateStatus.running && !isUpdateActivePhase(updateStatus.phase)) {
			updateStatus = null;
			prevPhase = null;
		}

		try {
			const result = await desktopStore.checkUpdate(signal);
			if (checkAbort !== controller || signal.aborted) return;
			updateCheck = result;
			const cliNeeds =
				result.localCli.installed &&
				(result.localCli.updateAvailable || result.localCli.webuiUpdateAvailable);
			includeLocalCli = cliNeeds && !remoteServer.isRemote;
		} catch (err) {
			if (checkAbort !== controller || signal.aborted) return;
			checkError = err instanceof Error && err.message ? err.message : t('myaaw.about.check_error');
		} finally {
			if (checkAbort === controller) {
				checkingUpdates = false;
			}
		}
	}

	async function handleApplyUpdate() {
		if (!desktopApp || isApplying) return;
		if (!willUpdateDesktop && !willUpgradeCli) return;

		startingApply = true;
		checkError = null;
		logsTouchedByUser = false;

		try {
			const status = await desktopStore.applyUpdate({
				updateDesktop: willUpdateDesktop,
				upgradeLocalCli: willUpgradeCli
			});
			applyIncomingStatus(status);
			if (status.running || isUpdateActivePhase(status.phase)) {
				attachEvents();
			}
		} catch (err) {
			const message =
				err instanceof Error && err.message ? err.message : t('myaaw.about.update_error_title');
			updateStatus = {
				running: false,
				phase: 'error',
				message: '',
				error: message,
				bytesDownloaded: 0,
				bytesTotal: 0,
				logs: [],
				cliUpgraded: false,
				desktopUpdated: false
			};
			prevPhase = 'error';
		} finally {
			startingApply = false;
		}
	}

	async function handleOpenExternal(event: MouseEvent, href: string | undefined) {
		event.preventDefault();
		if (!href) return;
		await openExternalUrl(href);
	}

	async function handleCopyUpgradeCommand() {
		const ok = await copyToClipboard('myaaw upgrade', 'myaaw upgrade');
		if (ok) {
			copiedCommand = true;
			window.clearTimeout(copiedTimer);
			copiedTimer = window.setTimeout(() => {
				copiedCommand = false;
			}, 2000);
		}
	}

	function toggleLogs() {
		logsTouchedByUser = true;
		logsExpanded = !logsExpanded;
	}

	$effect(() => {
		if (open && !wasOpen) {
			wasOpen = true;
			loadAbort?.abort();
			const controller = new AbortController();
			loadAbort = controller;
			const { signal } = controller;

			void fetchBinaryVersion();

			if (desktopApp) {
				void (async () => {
					await Promise.all([fetchDesktopMetadata(controller), syncUpdateStatus(signal)]);
					if (loadAbort === controller && !signal.aborted && autoCheck && !isApplying) {
						void handleCheckUpdates();
					}
				})();
			}
		} else if (!open && wasOpen) {
			wasOpen = false;
			loadAbort?.abort();
			loadAbort = null;
			checkAbort?.abort();
			checkAbort = null;
			desktopInfoLoading = false;
			checkingUpdates = false;
			detachEvents();
		}
	});

	// If `autoCheck` switches from false to true while the dialog is already open
	// (e.g. clicking "Check for Updates..." from the native menu while About is open),
	// immediately trigger a fresh check.
	$effect(() => {
		if (open && desktopApp && autoCheck && !prevAutoCheck && !isApplying) {
			void handleCheckUpdates();
		}
		prevAutoCheck = autoCheck;
	});

	// Keep the log box scrolled to the newest line while an update is running.
	$effect(() => {
		const count = updateStatus?.logs.length ?? 0;
		if (logsExpanded && logsEl && count > 0) {
			logsEl.scrollTop = logsEl.scrollHeight;
		}
	});

	onDestroy(() => {
		loadAbort?.abort();
		checkAbort?.abort();
		detachEvents();
		window.clearTimeout(copiedTimer);
	});
</script>

<Dialog.Root bind:open>
	<Dialog.Content
		class={desktopApp ? 'sm:max-w-md max-h-[85vh] overflow-y-auto' : undefined}
		showCloseButton={!isApplying}
		onInteractOutside={(event) => {
			if (isApplying) event.preventDefault();
		}}
		onEscapeKeydown={(event) => {
			if (isApplying) event.preventDefault();
		}}
	>
		<Dialog.Header>
			<Dialog.Title>{t('myaaw.about.title')}</Dialog.Title>
			<Dialog.Description>
				{desktopApp ? t('myaaw.about.description_desktop') : t('myaaw.about.description')}
			</Dialog.Description>
		</Dialog.Header>

		<dl class="grid gap-3">
			{#if desktopApp}
				<div>
					<dt class="text-xs text-muted-foreground">{t('myaaw.about.desktop_app')}</dt>
					<dd
						class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-sm break-all"
					>
						{#if desktopInfoLoading && !desktopInfo && !updateCheck}
							<span class="text-muted-foreground">{t('common.loading')}</span>
						{:else}
							<span>{desktopVersionDisplay}</span>
							{#if desktopPlatformDisplay}
								<span
									class="rounded bg-muted px-1.5 py-0.5 text-[11px] font-normal text-muted-foreground"
								>
									{desktopPlatformDisplay}
								</span>
							{/if}
						{/if}
					</dd>
				</div>
			{:else}
				<div>
					<dt class="text-xs text-muted-foreground">{t('myaaw.about.webui')}</dt>
					<dd class="mt-0.5 font-mono text-sm break-all">
						{page.data.webuiVersion || t('myaaw.about.unversioned')}
					</dd>
				</div>
			{/if}

			<div>
				<dt class="text-xs text-muted-foreground">{t('myaaw.about.binary')}</dt>
				<dd
					class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-sm break-all"
					aria-live="polite"
				>
					{#if binaryLoading}
						<span class="text-muted-foreground">{t('common.loading')}</span>
					{:else}
						<span>{binaryVersion || t('myaaw.about.unavailable')}</span>
					{/if}
					{#if remoteServer.isRemote}
						<Badge
							variant="secondary"
							class="font-sans text-[11px] bg-sky-500/15 text-sky-700 dark:text-sky-300"
						>
							<Globe class="size-3" aria-hidden="true" />
							{t('myaaw.about.remote_badge')}
						</Badge>
						{#if remoteServer.host}
							<span class="font-sans text-xs text-muted-foreground break-all">
								{remoteServer.host}
							</span>
						{/if}
					{/if}
				</dd>
			</div>

			{#if desktopApp && remoteServer.isRemote && localCliInstalled}
				<div>
					<dt class="text-xs text-muted-foreground">{t('myaaw.about.local_cli')}</dt>
					<dd
						class="mt-0.5 font-mono text-sm break-all"
						title={desktopInfo?.localCliPath || undefined}
					>
						{updateCheck?.localCli.currentVersion || t('myaaw.about.installed')}
					</dd>
				</div>
			{/if}
		</dl>

		{#if desktopApp}
			<Separator />

			<section class="space-y-3" aria-label={t('myaaw.about.updates_title')}>
				<div class="flex items-center justify-between gap-2">
					<h3 class="text-xs font-medium tracking-wide text-muted-foreground uppercase">
						{t('myaaw.about.updates_title')}
					</h3>
					<Button
						variant="outline"
						size="sm"
						disabled={checkingUpdates || isApplying}
						onclick={() => void handleCheckUpdates()}
					>
						<RefreshCw
							class="size-3.5 {checkingUpdates ? 'animate-spin' : ''}"
							aria-hidden="true"
						/>
						{checkingUpdates ? t('myaaw.about.checking_updates') : t('myaaw.about.check_updates')}
					</Button>
				</div>

				{#if checkError && !checkingUpdates}
					<Alert.Root variant="destructive">
						<AlertCircle class="size-4" aria-hidden="true" />
						<Alert.Description class="text-xs">{checkError}</Alert.Description>
					</Alert.Root>
				{/if}

				{#if updateStatus && updateStatus.phase !== 'idle'}
					<div class="space-y-2.5 rounded-lg border bg-muted/25 p-3" aria-live="polite">
						{#if updateStatus.phase === 'error'}
							<Alert.Root variant="destructive" class="border-0 bg-transparent p-0">
								<AlertCircle class="size-4" aria-hidden="true" />
								<Alert.Title class="text-xs font-semibold">
									{t('myaaw.about.update_error_title')}
								</Alert.Title>
								<Alert.Description class="text-xs break-words">
									{updateStatus.error || updateStatus.message}
								</Alert.Description>
							</Alert.Root>
						{:else if updateStatus.phase === 'done'}
							<div class="flex items-start gap-2 text-emerald-700 dark:text-emerald-400">
								<CheckCircle2 class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
								<div class="min-w-0 space-y-0.5">
									<p class="text-xs font-medium">{t('myaaw.about.phase_done')}</p>
									<p class="text-xs text-muted-foreground">
										{updateStatus.message ||
											(updateStatus.cliUpgraded && !updateStatus.desktopUpdated
												? t('myaaw.about.update_done_cli')
												: t('myaaw.about.update_done'))}
									</p>
								</div>
							</div>
						{:else}
							<div class="flex items-start gap-2">
								<Loader2
									class="mt-0.5 size-4 shrink-0 animate-spin text-primary"
									aria-hidden="true"
								/>
								<div class="min-w-0 flex-1 space-y-0.5">
									<p class="text-xs font-medium text-foreground">
										{phaseLabel(updateStatus.phase)}
									</p>
									{#if updateStatus.phase === 'restarting'}
										<p class="text-xs text-muted-foreground">
											{t('myaaw.about.restarting_hint')}
										</p>
									{:else if updateStatus.message}
										<p class="text-xs text-muted-foreground break-words">
											{updateStatus.message}
										</p>
									{/if}
								</div>
							</div>
						{/if}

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
										{#if updateStatus.bytesTotal > 0}
											{formatSize(updateStatus.bytesDownloaded)} / {formatSize(
												updateStatus.bytesTotal
											)}
										{:else if updateStatus.bytesDownloaded > 0}
											{formatSize(updateStatus.bytesDownloaded)}
										{/if}
									</span>
									{#if downloadPercent !== null}
										<span>{downloadPercent}%</span>
									{/if}
								</div>
							</div>
						{/if}

						{#if updateStatus.logs.length > 0}
							<div class="space-y-1.5 pt-0.5">
								<button
									type="button"
									class="inline-flex items-center gap-1 text-[11px] font-medium text-muted-foreground transition-colors hover:text-foreground"
									onclick={toggleLogs}
								>
									{#if logsExpanded}
										<ChevronDown class="size-3.5" aria-hidden="true" />
										{t('myaaw.about.logs_toggle_hide', { count: updateStatus.logs.length })}
									{:else}
										<ChevronRight class="size-3.5" aria-hidden="true" />
										{t('myaaw.about.logs_toggle_show', { count: updateStatus.logs.length })}
									{/if}
								</button>
								{#if logsExpanded}
									<pre
										bind:this={logsEl}
										class="max-h-36 overflow-auto rounded-md border bg-background/80 p-2 font-mono text-[11px] leading-relaxed whitespace-pre-wrap break-all text-muted-foreground">{updateStatus.logs.join(
											'\n'
										)}</pre>
								{/if}
							</div>
						{/if}

						{#if isApplying}
							<p class="text-[11px] text-muted-foreground">
								{t('myaaw.about.applying_close_hint')}
							</p>
						{/if}
					</div>
				{/if}

				{#if updateCheck && !isApplying}
					{#if !anyUpdateAvailable}
						<div
							class="flex items-start justify-between gap-3 rounded-lg border bg-muted/20 px-3 py-2.5"
						>
							<div class="flex items-start gap-2 min-w-0">
								<CheckCircle2
									class="mt-0.5 size-4 shrink-0 text-emerald-600 dark:text-emerald-400"
									aria-hidden="true"
								/>
								<div class="min-w-0 space-y-0.5">
									<p class="text-xs font-medium text-foreground">{t('myaaw.about.up_to_date')}</p>
									{#if updateCheck.latestVersion}
										<p class="font-mono text-[11px] text-muted-foreground">
											{t('myaaw.about.up_to_date_detail', {
												version: updateCheck.latestVersion
											})}
										</p>
									{/if}
								</div>
							</div>
							{#if updateCheck.releaseUrl}
								<a
									href={updateCheck.releaseUrl}
									target="_blank"
									rel="noopener noreferrer"
									onclick={(e) => void handleOpenExternal(e, updateCheck?.releaseUrl)}
									class="inline-flex shrink-0 items-center gap-1 text-xs text-muted-foreground transition-colors hover:text-primary hover:underline"
								>
									{t('myaaw.about.release_notes')}
									<ExternalLink class="size-3" aria-hidden="true" />
								</a>
							{/if}
						</div>
					{:else}
						<div class="space-y-3 rounded-lg border bg-muted/20 p-3">
							<div class="flex flex-wrap items-start justify-between gap-2">
								<div class="min-w-0 space-y-1">
									<p class="text-xs font-medium text-foreground">
										{desktopUpdateAvailable
											? t('myaaw.about.update_available')
											: t('myaaw.about.cli_update_available')}
									</p>
									<div class="flex flex-wrap items-center gap-1.5 font-mono text-xs">
										<span class="text-muted-foreground">
											{desktopUpdateAvailable
												? updateCheck.currentVersion || desktopVersionDisplay
												: updateCheck.localCli.currentVersion || t('myaaw.about.installed')}
										</span>
										<ArrowRight class="size-3 text-muted-foreground" aria-hidden="true" />
										<span class="font-semibold text-foreground">{updateCheck.latestVersion}</span>
										{#if desktopUpdateAvailable && updateCheck.desktopAssetSize > 0}
											<span class="font-sans text-[11px] text-muted-foreground">
												({formatSize(updateCheck.desktopAssetSize)})
											</span>
										{/if}
									</div>
								</div>
								{#if updateCheck.releaseUrl}
									<a
										href={updateCheck.releaseUrl}
										target="_blank"
										rel="noopener noreferrer"
										onclick={(e) => void handleOpenExternal(e, updateCheck?.releaseUrl)}
										class="inline-flex shrink-0 items-center gap-1 text-xs text-primary hover:underline"
									>
										{t('myaaw.about.release_notes')}
										<ExternalLink class="size-3" aria-hidden="true" />
									</a>
								{/if}
							</div>

							{#if desktopUpdateAvailable && !canSelfUpdateDesktop}
								<div
									class="rounded-md border border-amber-500/30 bg-amber-500/10 px-2.5 py-2 text-xs text-amber-800 dark:text-amber-300"
								>
									{cannotUpdateReason || t('myaaw.about.cannot_self_update')}
								</div>
							{/if}

							{#if localCliNeedsUpdate}
								<label class="flex items-start gap-2.5 cursor-pointer select-none">
									<Checkbox bind:checked={includeLocalCli} class="mt-0.5" />
									<span class="min-w-0 space-y-0.5">
										<span class="block text-xs font-medium leading-snug text-foreground">
											{desktopUpdateAvailable
												? t('myaaw.about.also_upgrade_cli')
												: t('myaaw.about.upgrade_cli_only_label')}
										</span>
										<span class="block text-[11px] leading-relaxed text-muted-foreground">
											{remoteServer.isRemote
												? t('myaaw.about.cli_upgrade_remote_hint', {
														host: remoteServer.host ?? ''
													})
												: t('myaaw.about.cli_upgrade_local_hint')}
										</span>
									</span>
								</label>
							{/if}

							<div class="flex flex-wrap items-center gap-2 pt-0.5">
								{#if willUpdateDesktop || localCliNeedsUpdate}
									<Button
										size="sm"
										disabled={!willUpdateDesktop && !willUpgradeCli}
										onclick={() => void handleApplyUpdate()}
									>
										<Download class="size-3.5" aria-hidden="true" />
										{primaryActionLabel}
									</Button>
								{/if}

								{#if desktopUpdateAvailable && !canSelfUpdateDesktop && updateCheck.releaseUrl}
									<Button
										variant={willUpgradeCli ? 'outline' : 'default'}
										size="sm"
										onclick={(e) => void handleOpenExternal(e, updateCheck?.releaseUrl)}
									>
										<ExternalLink class="size-3.5" aria-hidden="true" />
										{t('myaaw.about.open_release_page')}
									</Button>
								{/if}
							</div>
						</div>
					{/if}

					{#if remoteBinaryOutdated && updateCheck.latestVersion}
						<div
							class="space-y-2 rounded-lg border border-sky-500/25 bg-sky-500/10 px-3 py-2.5 text-xs"
						>
							<div class="flex items-start gap-2">
								<Terminal
									class="mt-0.5 size-3.5 shrink-0 text-sky-700 dark:text-sky-300"
									aria-hidden="true"
								/>
								<div class="min-w-0 space-y-0.5">
									<p class="font-medium text-sky-900 dark:text-sky-200">
										{t('myaaw.about.remote_outdated_title')}
									</p>
									<p class="leading-relaxed text-sky-900/80 dark:text-sky-200/80">
										{t('myaaw.about.remote_outdated_desc', {
											host: remoteServer.host ?? '',
											current: binaryVersion ?? '',
											latest: updateCheck.latestVersion
										})}
									</p>
								</div>
							</div>
							<div class="pl-5">
								<Button variant="outline" size="xs" onclick={() => void handleCopyUpgradeCommand()}>
									{#if copiedCommand}
										<Check class="size-3" aria-hidden="true" />
										{t('myaaw.about.copied_upgrade_cmd')}
									{:else}
										<Copy class="size-3" aria-hidden="true" />
										{t('myaaw.about.copy_upgrade_cmd')}
									{/if}
								</Button>
							</div>
						</div>
					{/if}
				{/if}
			</section>
		{/if}
	</Dialog.Content>
</Dialog.Root>
