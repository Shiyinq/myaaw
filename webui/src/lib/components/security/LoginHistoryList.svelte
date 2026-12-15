<script lang="ts">
	import { History, Loader2 } from 'lucide-svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import EmptyState from '$lib/components/common/EmptyState.svelte';
	import LoginMeta, {
		formatLoginIp,
		formatRelativeTime,
		formatRevokedReason
	} from './LoginMeta.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { formatFullDateTime } from '$lib/utils/format';
	import type { AuthLoginItem } from '$lib/types';

	interface Props {
		logins: AuthLoginItem[];
		loading?: boolean;
		loadingMore?: boolean;
		hasMore?: boolean;
		onLoadMore: () => void;
	}

	let {
		logins,
		loading = false,
		loadingMore = false,
		hasMore = false,
		onLoadMore
	}: Props = $props();

	const { t } = useTranslation();

	function endedTimestamp(login: AuthLoginItem): string | null | undefined {
		if (login.status === 'revoked') {
			return login.revoked_at ?? login.last_seen_at;
		}
		return login.expires_at ?? login.last_seen_at;
	}

	function endedLabel(login: AuthLoginItem): string {
		const ts = endedTimestamp(login);
		const relative = formatRelativeTime(ts, t);
		if (login.status === 'revoked') {
			return t('myaaw.security.revoked_at', { time: relative });
		}
		return t('myaaw.security.expired_at', { time: relative });
	}
</script>

{#if loading}
	<div class="space-y-2.5" aria-busy="true">
		{#each [0, 1, 2] as idx (idx)}
			<div class="flex items-center justify-between gap-3 rounded-xl border bg-background/40 p-3.5">
				<div class="flex min-w-0 flex-1 items-center gap-3">
					<Skeleton class="h-8 w-8 shrink-0 rounded-lg" />
					<div class="min-w-0 flex-1 space-y-2">
						<Skeleton class="h-4 w-44 max-w-full" />
						<Skeleton class="h-3 w-32 max-w-full" />
					</div>
				</div>
				<Skeleton class="h-5 w-16 shrink-0 rounded-full" />
			</div>
		{/each}
	</div>
{:else if logins.length === 0}
	<EmptyState
		title={t('myaaw.security.empty_history_title')}
		description={t('myaaw.security.empty_history_desc')}
		icon={History}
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
					<th class="w-[20%] px-4 py-2.5">{t('myaaw.security.col_ip')}</th>
					<th class="w-[22%] px-4 py-2.5">{t('myaaw.security.col_status')}</th>
					<th class="w-[22%] px-4 py-2.5">{t('myaaw.security.col_activity')}</th>
				</tr>
			</thead>
			<tbody class="divide-y">
				{#each logins as login (login.id)}
					{@const reason = formatRevokedReason(login.revoked_reason, t)}
					{@const endTs = endedTimestamp(login)}
					<tr class="transition-colors hover:bg-muted/20" data-history-login-id={login.id}>
						<td class="px-4 py-3 align-top">
							<LoginMeta {login} showIp={false} showTimestamps={false} />
						</td>
						<td class="px-4 py-3 align-top">
							<span class="block font-mono text-xs text-muted-foreground [overflow-wrap:anywhere]">
								{formatLoginIp(login, t)}
							</span>
						</td>
						<td class="px-4 py-3 align-top">
							<div class="space-y-1">
								{#if login.status === 'revoked'}
									<Badge variant="destructive" class="h-5 px-2 text-[11px] dark:text-red-300">
										{t('myaaw.security.status_revoked')}
									</Badge>
								{:else}
									<Badge variant="secondary" class="h-5 px-2 text-[11px]">
										{t('myaaw.security.status_expired')}
									</Badge>
								{/if}
								{#if reason}
									<p class="text-[11px] text-muted-foreground [overflow-wrap:anywhere]">
										{reason}
									</p>
								{/if}
							</div>
						</td>
						<td class="px-4 py-3 align-top text-xs text-muted-foreground">
							<div class="space-y-0.5">
								{#if endTs}
									<p>
										<time datetime={endTs} title={formatFullDateTime(endTs)}>
											{endedLabel(login)}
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
							</div>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>

	<!-- Mobile & tablet stacked cards -->
	<div class="space-y-2.5 lg:hidden">
		{#each logins as login (login.id)}
			{@const reason = formatRevokedReason(login.revoked_reason, t)}
			{@const endTs = endedTimestamp(login)}
			<div
				class="space-y-2.5 rounded-xl border bg-background/40 p-3.5"
				data-history-card-id={login.id}
			>
				<LoginMeta {login} showIp={true} showTimestamps={false} />
				<div class="flex flex-wrap items-center justify-between gap-2 border-t pt-2.5">
					<div class="flex min-w-0 flex-wrap items-center gap-1.5">
						{#if login.status === 'revoked'}
							<Badge variant="destructive" class="h-5 px-2 text-[11px] dark:text-red-300">
								{t('myaaw.security.status_revoked')}
							</Badge>
						{:else}
							<Badge variant="secondary" class="h-5 px-2 text-[11px]">
								{t('myaaw.security.status_expired')}
							</Badge>
						{/if}
						{#if reason}
							<span class="text-xs text-muted-foreground [overflow-wrap:anywhere]">
								{reason}
							</span>
						{/if}
					</div>
					<div class="text-xs text-muted-foreground">
						{#if endTs}
							<time datetime={endTs} title={formatFullDateTime(endTs)}>
								{endedLabel(login)}
							</time>
						{/if}
					</div>
				</div>
				{#if login.created_at}
					<p class="text-[11px] text-muted-foreground/80">
						<time datetime={login.created_at} title={formatFullDateTime(login.created_at)}>
							{t('myaaw.security.signed_in', {
								time: formatRelativeTime(login.created_at, t)
							})}
						</time>
					</p>
				{/if}
			</div>
		{/each}
	</div>

	{#if hasMore}
		<div class="flex justify-center pt-2">
			<Button
				type="button"
				variant="outline"
				size="sm"
				disabled={loadingMore}
				onclick={onLoadMore}
				class="gap-1.5"
			>
				{#if loadingMore}
					<Loader2 class="h-3.5 w-3.5 animate-spin" />
					{t('myaaw.security.loading_more')}
				{:else}
					{t('myaaw.security.load_more')}
				{/if}
			</Button>
		</div>
	{/if}
{/if}
