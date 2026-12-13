<script lang="ts">
	import { untrack } from 'svelte';
	import { AlertCircle, History, LogOut, RefreshCw, ShieldCheck } from 'lucide-svelte';
	import { authStore, toastStore } from '$lib/stores';
	import { getErrorMessage } from '$lib/utils/api';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import LoginActiveList from '$lib/components/security/LoginActiveList.svelte';
	import LoginHistoryList from '$lib/components/security/LoginHistoryList.svelte';
	import RevokeLoginDialog from '$lib/components/security/RevokeLoginDialog.svelte';
	import * as Dialog from '$lib/components/ui/dialog';
	import { Button } from '$lib/components/ui/button';
	import * as Tabs from '$lib/components/ui/tabs';
	import type { AuthLoginItem } from '$lib/types';

	const HISTORY_PAGE_SIZE = 20;

	interface Props {
		open?: boolean;
		onClose?: () => void;
	}

	let { open = $bindable(false), onClose }: Props = $props();

	const { t } = useTranslation();

	let activeTab = $state<'active' | 'history'>('active');

	let activeLogins = $state<AuthLoginItem[]>([]);
	let activeLoading = $state(false);
	let activeError = $state('');

	let historyLogins = $state<AuthLoginItem[]>([]);
	let historyLoading = $state(false);
	let historyLoadingMore = $state(false);
	let historyError = $state('');
	let historyCursor = $state('');

	let confirmOpen = $state(false);
	let confirmMode = $state<'single' | 'all'>('single');
	let selectedLogin = $state<AuthLoginItem | null>(null);
	let confirmLoading = $state(false);
	let confirmError = $state('');
	let revokingId = $state<string | null>(null);

	const refreshing = $derived(activeLoading || historyLoading);

	let wasOpen = false;
	$effect(() => {
		if (open) {
			wasOpen = true;
			untrack(() => {
				activeTab = 'active';
				confirmOpen = false;
				confirmError = '';
				selectedLogin = null;
				void reloadAll();
			});
		} else if (wasOpen) {
			wasOpen = false;
			untrack(() => {
				confirmOpen = false;
				confirmError = '';
				selectedLogin = null;
				onClose?.();
			});
		}
	});

	async function loadActive() {
		activeLoading = true;
		activeError = '';
		try {
			const res = await authStore.listLogins({ status: 'active', limit: 50 });
			activeLogins = res.logins ?? [];
		} catch (err) {
			activeError = getErrorMessage(err) || t('myaaw.security.error_load');
		} finally {
			activeLoading = false;
		}
	}

	async function loadHistory(reset = true) {
		if (reset) {
			historyLoading = true;
			historyError = '';
		} else {
			if (!historyCursor || historyLoadingMore) return;
			historyLoadingMore = true;
			historyError = '';
		}

		try {
			const res = await authStore.listLogins({
				status: 'history',
				limit: HISTORY_PAGE_SIZE,
				cursor: reset ? undefined : historyCursor
			});
			const incoming = res.logins ?? [];
			if (reset) {
				historyLogins = incoming;
			} else {
				const seen = new Set(historyLogins.map((item) => item.id));
				historyLogins = [...historyLogins, ...incoming.filter((item) => !seen.has(item.id))];
			}
			historyCursor = res.next_cursor ?? '';
		} catch (err) {
			historyError = getErrorMessage(err) || t('myaaw.security.error_load');
		} finally {
			historyLoading = false;
			historyLoadingMore = false;
		}
	}

	async function reloadAll() {
		await Promise.all([loadActive(), loadHistory(true)]);
	}

	function openRevokeDialog(login: AuthLoginItem) {
		selectedLogin = login;
		confirmMode = 'single';
		confirmError = '';
		confirmOpen = true;
	}

	function openLogoutAllDialog() {
		selectedLogin = null;
		confirmMode = 'all';
		confirmError = '';
		confirmOpen = true;
	}

	async function handleConfirm() {
		confirmLoading = true;
		confirmError = '';

		try {
			if (confirmMode === 'all') {
				await authStore.logoutAll();
				confirmOpen = false;
				open = false;
				toastStore.success(t('myaaw.security.logout_all_success'));
				return;
			}

			const target = selectedLogin;
			if (!target) {
				confirmOpen = false;
				return;
			}

			revokingId = target.id;
			await authStore.revokeLogin(target.id, target.current);

			if (target.current) {
				confirmOpen = false;
				open = false;
				selectedLogin = null;
				toastStore.success(t('myaaw.security.revoke_success'));
				return;
			}

			activeLogins = activeLogins.filter((item) => item.id !== target.id);
			const revokedEntry: AuthLoginItem = {
				...target,
				status: 'revoked',
				revoked_at: new Date().toISOString(),
				revoked_reason: 'logout',
				current: false
			};
			historyLogins = [
				revokedEntry,
				...historyLogins.filter((item) => item.id !== revokedEntry.id)
			];

			confirmOpen = false;
			selectedLogin = null;
			toastStore.success(t('myaaw.security.revoke_success'));
		} catch (err) {
			confirmError = getErrorMessage(err);
		} finally {
			confirmLoading = false;
			revokingId = null;
		}
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content
		data-manage-logins-dialog
		onInteractOutside={(event) => {
			if (
				confirmOpen ||
				(event.target instanceof Element && event.target.closest('[data-login-expiry-popover]'))
			) {
				event.preventDefault();
			}
		}}
		onEscapeKeydown={(event) => {
			if (confirmOpen || document.querySelector('[data-login-expiry-popover]')) {
				event.preventDefault();
			}
		}}
		class="inset-0 top-0 left-0 flex h-dvh max-h-dvh w-screen max-w-none translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-none bg-background p-0 ring-0 sm:inset-auto sm:top-1/2 sm:left-1/2 sm:h-auto sm:max-h-[85vh] sm:w-full sm:max-w-3xl sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-xl sm:bg-popover sm:ring-1"
	>
		<Dialog.Header
			class="shrink-0 border-b px-4 py-3.5 pr-12 text-left sm:border-b-0 sm:px-5 sm:pt-5 sm:pb-2"
		>
			<Dialog.Title class="flex items-center gap-2">
				<ShieldCheck class="h-4 w-4 text-primary" />
				{t('myaaw.security.title')}
			</Dialog.Title>
			<Dialog.Description>{t('myaaw.security.subtitle')}</Dialog.Description>
		</Dialog.Header>

		<Tabs.Root bind:value={activeTab} class="flex min-h-0 flex-1 flex-col overflow-hidden">
			<div
				class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b px-4 py-2 sm:px-5"
			>
				<Tabs.List variant="line" class="flex-wrap justify-start">
					<Tabs.Trigger value="active" class="gap-1.5" data-tab="active">
						<ShieldCheck class="h-3.5 w-3.5" />
						<span>{t('myaaw.security.tab_active')}</span>
						{#if !activeLoading || activeLogins.length > 0}
							<span
								class="rounded-full bg-muted px-1.5 py-0.5 text-[10px] leading-none font-medium text-muted-foreground tabular-nums"
								data-active-count
							>
								{activeLogins.length}
							</span>
						{/if}
					</Tabs.Trigger>
					<Tabs.Trigger value="history" class="gap-1.5" data-tab="history">
						<History class="h-3.5 w-3.5" />
						<span>{t('myaaw.security.tab_history')}</span>
						{#if historyLogins.length > 0}
							<span
								class="rounded-full bg-muted px-1.5 py-0.5 text-[10px] leading-none font-medium text-muted-foreground tabular-nums"
								data-history-count
							>
								{historyLogins.length}{historyCursor ? '+' : ''}
							</span>
						{/if}
					</Tabs.Trigger>
				</Tabs.List>

				<Button
					type="button"
					variant="ghost"
					size="sm"
					disabled={refreshing}
					onclick={reloadAll}
					data-refresh-logins
					class="gap-1.5 text-muted-foreground hover:text-foreground"
				>
					<RefreshCw class={refreshing ? 'h-3.5 w-3.5 animate-spin' : 'h-3.5 w-3.5'} />
					<span>{t('common.refresh')}</span>
				</Button>
			</div>

			<div class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-4 sm:px-5 sm:py-3">
				<Tabs.Content value="active" class="mt-0 space-y-3">
					<div class="space-y-0.5">
						<h3 class="text-sm font-semibold text-foreground">
							{t('myaaw.security.active_heading')}
						</h3>
						<p class="text-xs text-muted-foreground">
							{t('myaaw.security.active_desc')}
						</p>
					</div>

					{#if activeError}
						<div
							role="alert"
							class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-destructive/30 bg-destructive/10 px-3.5 py-2.5 text-sm text-destructive dark:text-red-300"
						>
							<span class="flex min-w-0 items-center gap-2">
								<AlertCircle class="h-4 w-4 shrink-0" />
								<span class="[overflow-wrap:anywhere]">{activeError}</span>
							</span>
							<Button type="button" size="sm" variant="outline" onclick={loadActive}>
								{t('myaaw.security.retry')}
							</Button>
						</div>
					{/if}

					<LoginActiveList
						logins={activeLogins}
						loading={activeLoading}
						{revokingId}
						onRevoke={openRevokeDialog}
					/>
				</Tabs.Content>

				<Tabs.Content value="history" class="mt-0 space-y-3">
					<div class="space-y-0.5">
						<h3 class="text-sm font-semibold text-foreground">
							{t('myaaw.security.history_heading')}
						</h3>
						<p class="text-xs text-muted-foreground">
							{t('myaaw.security.history_desc')}
						</p>
					</div>

					{#if historyError}
						<div
							role="alert"
							class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-destructive/30 bg-destructive/10 px-3.5 py-2.5 text-sm text-destructive dark:text-red-300"
						>
							<span class="flex min-w-0 items-center gap-2">
								<AlertCircle class="h-4 w-4 shrink-0" />
								<span class="[overflow-wrap:anywhere]">{historyError}</span>
							</span>
							<Button
								type="button"
								size="sm"
								variant="outline"
								onclick={() => loadHistory(historyLogins.length === 0)}
							>
								{t('myaaw.security.retry')}
							</Button>
						</div>
					{/if}

					<LoginHistoryList
						logins={historyLogins}
						loading={historyLoading}
						loadingMore={historyLoadingMore}
						hasMore={Boolean(historyCursor)}
						onLoadMore={() => loadHistory(false)}
					/>
				</Tabs.Content>
			</div>
		</Tabs.Root>

		<Dialog.Footer
			class="mx-0 mb-0 shrink-0 flex-row flex-wrap justify-end gap-2 rounded-none border-t bg-muted/40 px-4 py-3.5 sm:rounded-b-xl sm:px-5 sm:py-3.5"
		>
			<Button
				type="button"
				variant="outline"
				size="sm"
				onclick={() => (open = false)}
				disabled={confirmLoading}
				data-close-logins
			>
				{t('common.close')}
			</Button>
			<Button
				type="button"
				variant="outline"
				size="sm"
				disabled={activeLoading || activeLogins.length === 0 || confirmLoading}
				onclick={openLogoutAllDialog}
				data-logout-all
				class="w-fit gap-1.5 border-destructive/30 text-destructive hover:border-destructive/50 hover:bg-destructive/15 hover:text-destructive dark:border-red-400/35 dark:text-red-400 dark:hover:border-red-400/60 dark:hover:bg-red-500/15 dark:hover:text-red-300"
			>
				<LogOut class="h-3.5 w-3.5" />
				{t('myaaw.security.logout_all')}
			</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>

<RevokeLoginDialog
	bind:open={confirmOpen}
	mode={confirmMode}
	login={selectedLogin}
	activeCount={activeLogins.length}
	loading={confirmLoading}
	error={confirmError}
	onConfirm={handleConfirm}
/>
