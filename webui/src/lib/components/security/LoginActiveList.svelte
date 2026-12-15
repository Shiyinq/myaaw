<script lang="ts">
	import { Loader2, LogOut, ShieldCheck } from 'lucide-svelte';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import EmptyState from '$lib/components/common/EmptyState.svelte';
	import LoginExpiryPopover from './LoginExpiryPopover.svelte';
	import LoginMeta, { formatLoginIp, formatRelativeTime } from './LoginMeta.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { formatFullDateTime } from '$lib/utils/format';
	import type { AuthLoginItem } from '$lib/types';

	interface Props {
		logins: AuthLoginItem[];
		loading?: boolean;
		revokingId?: string | null;
		onRevoke: (login: AuthLoginItem) => void;
	}

	let { logins, loading = false, revokingId = null, onRevoke }: Props = $props();

	const { t } = useTranslation();

	const onlyCurrentDevice = $derived(logins.length === 1 && logins[0]?.current === true);
</script>

{#if loading}
	<div class="space-y-2.5" aria-busy="true">
		{#each [0, 1, 2] as idx (idx)}
			<div class="flex items-center justify-between gap-3 rounded-xl border bg-background/40 p-3.5">
				<div class="flex min-w-0 flex-1 items-center gap-3">
					<Skeleton class="h-8 w-8 shrink-0 rounded-lg" />
					<div class="min-w-0 flex-1 space-y-2">
						<Skeleton class="h-4 w-40 max-w-full" />
						<Skeleton class="h-3 w-28 max-w-full" />
					</div>
				</div>
				<Skeleton class="h-8 w-20 shrink-0 rounded-md" />
			</div>
		{/each}
	</div>
{:else if logins.length === 0}
	<EmptyState
		title={t('myaaw.security.empty_active_title')}
		description={t('myaaw.security.empty_active_desc')}
		icon={ShieldCheck}
		class="min-h-56"
	/>
{:else}
	<!-- Desktop table -->
	<div class="hidden overflow-x-auto rounded-xl border bg-background/40 lg:block">
		<table class="w-full border-collapse text-left text-sm">
			<thead>
				<tr
					class="border-b bg-muted/30 text-[11px] font-medium tracking-wider text-muted-foreground uppercase"
				>
					<th class="px-4 py-2.5">{t('myaaw.security.col_device')}</th>
					<th class="w-[18%] px-4 py-2.5">{t('myaaw.security.col_ip')}</th>
					<th class="w-[26%] px-4 py-2.5">{t('myaaw.security.col_activity')}</th>
					<th class="w-px px-4 py-2.5 text-right whitespace-nowrap"
						>{t('myaaw.security.col_action')}</th
					>
				</tr>
			</thead>
			<tbody class="divide-y">
				{#each logins as login (login.id)}
					<tr class="transition-colors hover:bg-muted/20" data-login-id={login.id}>
						<td class="px-4 py-3 align-top">
							<LoginMeta {login} showIp={false} showTimestamps={false} />
						</td>
						<td class="px-4 py-3 align-top">
							<span class="block font-mono text-xs text-foreground [overflow-wrap:anywhere]">
								{formatLoginIp(login, t)}
							</span>
						</td>
						<td class="px-4 py-3 align-top text-xs text-muted-foreground">
							<div class="space-y-0.5">
								{#if login.current}
									<p
										class="inline-flex items-center gap-1.5 font-medium text-emerald-600 dark:text-emerald-400"
									>
										<span class="h-1.5 w-1.5 rounded-full bg-emerald-500" aria-hidden="true"></span>
										{t('myaaw.security.active_now')}
									</p>
								{:else if login.last_seen_at}
									<p>
										<time
											datetime={login.last_seen_at}
											title={formatFullDateTime(login.last_seen_at)}
										>
											{t('myaaw.security.last_active', {
												time: formatRelativeTime(login.last_seen_at, t)
											})}
										</time>
									</p>
								{/if}
								{#if login.created_at}
									<p class="text-[11px] text-muted-foreground/80">
										<time datetime={login.created_at} title={formatFullDateTime(login.created_at)}>
											{t('myaaw.security.signed_in', {
												time: formatRelativeTime(login.created_at, t)
											})}
										</time>
									</p>
								{/if}
								{#if login.expires_at}
									<div>
										<LoginExpiryPopover {login} />
									</div>
								{/if}
							</div>
						</td>
						<td class="px-4 py-3 text-right align-top">
							<Button
								type="button"
								variant="outline"
								size="sm"
								disabled={revokingId === login.id}
								data-revoke-login={login.id}
								class="gap-1.5 border-destructive/30 text-destructive hover:border-destructive/50 hover:bg-destructive/15 hover:text-destructive dark:border-red-400/35 dark:text-red-400 dark:hover:border-red-400/60 dark:hover:bg-red-500/15 dark:hover:text-red-300"
								onclick={() => onRevoke(login)}
							>
								{#if revokingId === login.id}
									<Loader2 class="h-3.5 w-3.5 animate-spin" />
								{:else}
									<LogOut class="h-3.5 w-3.5" />
								{/if}
								{t('myaaw.security.revoke')}
							</Button>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>

	<!-- Mobile & tablet stacked cards -->
	<div class="space-y-2.5 lg:hidden">
		{#each logins as login (login.id)}
			<div class="space-y-3 rounded-xl border bg-background/40 p-3.5" data-login-card-id={login.id}>
				<LoginMeta {login} showIp={true} showTimestamps={true} />
				<div class="flex justify-end border-t pt-2.5">
					<Button
						type="button"
						variant="outline"
						size="sm"
						disabled={revokingId === login.id}
						data-revoke-login-mobile={login.id}
						class="gap-1.5 border-destructive/30 text-destructive hover:border-destructive/50 hover:bg-destructive/15 hover:text-destructive dark:border-red-400/35 dark:text-red-400 dark:hover:border-red-400/60 dark:hover:bg-red-500/15 dark:hover:text-red-300"
						onclick={() => onRevoke(login)}
					>
						{#if revokingId === login.id}
							<Loader2 class="h-3.5 w-3.5 animate-spin" />
						{:else}
							<LogOut class="h-3.5 w-3.5" />
						{/if}
						{t('myaaw.security.revoke')}
					</Button>
				</div>
			</div>
		{/each}
	</div>

	{#if onlyCurrentDevice}
		<p class="pt-1 text-xs text-muted-foreground">
			{t('myaaw.security.only_this_device_note')}
		</p>
	{/if}
{/if}
