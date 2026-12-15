<script lang="ts">
	import { Popover } from 'bits-ui';
	import { Info } from 'lucide-svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { formatFullDateTime, formatShortDateTime } from '$lib/utils/format';
	import type { AuthLoginItem } from '$lib/types';

	interface Props {
		login: AuthLoginItem;
	}

	let { login }: Props = $props();

	const { t } = useTranslation();

	function formatTimeUntil(iso: string | null | undefined): string {
		if (!iso) return '';
		const date = new Date(iso);
		if (Number.isNaN(date.getTime())) return '';

		const diffSec = Math.floor((date.getTime() - Date.now()) / 1000);
		if (diffSec <= 0) return t('myaaw.security.status_expired');
		if (diffSec < 3600) return t('myaaw.security.expires_soon');
		if (diffSec < 86400) {
			return t('myaaw.security.expires_in', {
				time: t('myaaw.security.time_hours_left', { count: Math.ceil(diffSec / 3600) })
			});
		}
		const days = Math.ceil(diffSec / 86400);
		if (days <= 90) {
			return t('myaaw.security.expires_in', {
				time: t('myaaw.security.time_days_left', { count: days })
			});
		}
		return t('myaaw.security.expires', { time: formatShortDateTime(iso) });
	}

	const label = $derived(formatTimeUntil(login.expires_at));
</script>

{#if login.expires_at && label}
	<Popover.Root>
		<Popover.Trigger
			type="button"
			data-login-expiry
			class="inline-flex cursor-pointer items-center gap-1 rounded-sm text-left text-[11px] text-muted-foreground/90 transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
		>
			<span class="underline decoration-dotted underline-offset-2">{label}</span>
			<Info class="h-3 w-3 shrink-0 opacity-75" aria-hidden="true" />
		</Popover.Trigger>

		<Popover.Portal>
			<Popover.Content
				side="top"
				align="start"
				sideOffset={6}
				collisionPadding={12}
				data-login-expiry-popover
				class="frost-popover z-[70] w-64 max-w-[calc(100vw-2rem)] rounded-lg border bg-popover p-3 text-xs text-popover-foreground shadow-lg ring-1 ring-(--surface-ring) outline-none data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95"
			>
				<div class="space-y-2">
					<div class="space-y-1.5">
						<div class="flex items-start justify-between gap-2">
							<span class="shrink-0 text-muted-foreground">
								{t('myaaw.security.expiry_idle_label')}
							</span>
							<time
								datetime={login.expires_at}
								class="text-right font-medium text-foreground tabular-nums"
							>
								{formatFullDateTime(login.expires_at)}
							</time>
						</div>

						{#if login.absolute_expires_at}
							<div class="flex items-start justify-between gap-2">
								<span class="shrink-0 text-muted-foreground">
									{t('myaaw.security.expiry_max_label')}
								</span>
								<time
									datetime={login.absolute_expires_at}
									class="text-right font-medium text-foreground tabular-nums"
								>
									{formatFullDateTime(login.absolute_expires_at)}
								</time>
							</div>
						{/if}
					</div>

					<p class="border-t pt-2 text-[11px] leading-relaxed text-muted-foreground">
						{t('myaaw.security.expiry_policy_note')}
					</p>
				</div>
			</Popover.Content>
		</Popover.Portal>
	</Popover.Root>
{/if}
