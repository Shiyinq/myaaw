<script lang="ts" module>
	import { formatFullDateTime, formatShortDateTime } from '$lib/utils/format';
	import type { AuthLoginItem } from '$lib/types';

	type TranslateFn = (key: string, params?: Record<string, string | number>) => string;

	const LOOPBACK_IPS = new Set(['127.0.0.1', '::1', 'localhost', 'lokal', 'local']);

	export function formatLoginIp(login: AuthLoginItem, t: TranslateFn): string {
		const raw = (login.last_ip ?? '').trim();
		if (login.is_local || LOOPBACK_IPS.has(raw.toLowerCase())) {
			return t('myaaw.security.local_ip');
		}
		return raw || '—';
	}

	export function formatClientLabel(client: string, t: TranslateFn): string {
		if (client === 'desktop') return t('myaaw.security.client_desktop');
		if (client === 'web') return t('myaaw.security.client_web');
		if (client === 'api') return t('myaaw.security.client_api');
		return client || t('myaaw.security.client_api');
	}

	export function formatBrowserOs(login: AuthLoginItem, t: TranslateFn): string {
		const browser = login.browser?.trim() || t('myaaw.security.unknown_browser');
		const os = login.os?.trim() || t('myaaw.security.unknown_os');
		return `${browser} · ${os}`;
	}

	export function formatRelativeTime(iso: string | null | undefined, t: TranslateFn): string {
		if (!iso) return '—';
		const date = new Date(iso);
		if (Number.isNaN(date.getTime())) return iso;

		const diffSec = Math.max(0, Math.floor((Date.now() - date.getTime()) / 1000));
		if (diffSec < 60) return t('myaaw.security.time_just_now');
		if (diffSec < 3600) {
			return t('myaaw.security.time_minutes_ago', { count: Math.floor(diffSec / 60) });
		}
		if (diffSec < 86400) {
			return t('myaaw.security.time_hours_ago', { count: Math.floor(diffSec / 3600) });
		}
		if (diffSec < 30 * 86400) {
			return t('myaaw.security.time_days_ago', { count: Math.floor(diffSec / 86400) });
		}
		return formatShortDateTime(iso);
	}

	export function formatRevokedReason(reason: string | null | undefined, t: TranslateFn): string {
		switch (reason) {
			case 'logout':
				return t('myaaw.security.reason_logout');
			case 'logout_all':
				return t('myaaw.security.reason_logout_all');
			case 'reuse':
				return t('myaaw.security.reason_reuse');
			case 'password_change':
				return t('myaaw.security.reason_password_change');
			default:
				return '';
		}
	}
</script>

<script lang="ts">
	import { Globe, Laptop, Terminal } from 'lucide-svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import LoginExpiryPopover from './LoginExpiryPopover.svelte';

	interface Props {
		login: AuthLoginItem;
		showIp?: boolean;
		showTimestamps?: boolean;
	}

	let { login, showIp = true, showTimestamps = true }: Props = $props();

	const { t } = useTranslation();

	const deviceName = $derived((login.device_name ?? '').trim());
	const browserOs = $derived(formatBrowserOs(login, t));
	const clientLabel = $derived(formatClientLabel(login.client, t));
	const displayIp = $derived(formatLoginIp(login, t));
	const primaryTitle = $derived(deviceName || browserOs);
	const isCurrentActive = $derived(login.current && login.status === 'active');
</script>

<div class="flex min-w-0 items-start gap-3">
	<span
		class={[
			'mt-0.5 grid h-8 w-8 shrink-0 place-items-center rounded-lg border',
			isCurrentActive
				? 'border-primary/30 bg-primary/10 text-primary'
				: 'bg-card text-muted-foreground'
		]}
		aria-hidden="true"
	>
		{#if login.client === 'desktop'}
			<Laptop class="h-4 w-4" />
		{:else if login.client === 'web'}
			<Globe class="h-4 w-4" />
		{:else}
			<Terminal class="h-4 w-4" />
		{/if}
	</span>

	<div class="min-w-0 flex-1 space-y-1">
		<p class="text-sm leading-snug font-medium text-foreground [overflow-wrap:anywhere]">
			{primaryTitle}
		</p>

		<div class="flex flex-wrap items-center gap-1.5">
			<Badge
				variant="outline"
				class="h-[18px] px-1.5 py-0 text-[10px] leading-none font-normal whitespace-nowrap text-muted-foreground"
			>
				{clientLabel}
			</Badge>
			{#if login.current}
				<Badge
					variant="outline"
					data-current-device-badge
					class="h-[18px] border-primary/35 bg-primary/10 px-1.5 py-0 text-[10px] leading-none font-medium whitespace-nowrap text-primary"
				>
					{t('myaaw.security.this_device')}
				</Badge>
			{/if}
			{#if deviceName}
				<span class="text-xs text-muted-foreground [overflow-wrap:anywhere]">
					{browserOs}
				</span>
			{/if}
		</div>

		{#if showIp}
			<p class="font-mono text-xs text-muted-foreground [overflow-wrap:anywhere]">
				{displayIp}
			</p>
		{/if}

		{#if showTimestamps}
			<div class="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
				{#if isCurrentActive}
					<span
						class="inline-flex items-center gap-1.5 font-medium text-emerald-600 dark:text-emerald-400"
					>
						<span class="h-1.5 w-1.5 rounded-full bg-emerald-500" aria-hidden="true"></span>
						{t('myaaw.security.active_now')}
					</span>
				{:else if login.last_seen_at}
					<time datetime={login.last_seen_at} title={formatFullDateTime(login.last_seen_at)}>
						{t('myaaw.security.last_active', { time: formatRelativeTime(login.last_seen_at, t) })}
					</time>
				{/if}

				{#if login.created_at}
					<time datetime={login.created_at} title={formatFullDateTime(login.created_at)}>
						{t('myaaw.security.signed_in', { time: formatRelativeTime(login.created_at, t) })}
					</time>
				{/if}

				{#if login.status === 'active' && login.expires_at}
					<LoginExpiryPopover {login} />
				{/if}
			</div>
		{/if}
	</div>
</div>
