<script lang="ts">
	import { AlertTriangle, Loader2 } from 'lucide-svelte';
	import * as Dialog from '$lib/components/ui/dialog';
	import { Button } from '$lib/components/ui/button';
	import LoginMeta from './LoginMeta.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import type { AuthLoginItem } from '$lib/types';

	interface Props {
		open?: boolean;
		mode: 'single' | 'all';
		login?: AuthLoginItem | null;
		activeCount?: number;
		loading?: boolean;
		error?: string;
		onConfirm: () => void | Promise<void>;
	}

	let {
		open = $bindable(false),
		mode,
		login = null,
		activeCount = 0,
		loading = false,
		error = '',
		onConfirm
	}: Props = $props();

	const { t } = useTranslation();

	const title = $derived.by(() => {
		if (mode === 'all') return t('myaaw.security.logout_all_title');
		if (login?.current) return t('myaaw.security.revoke_current_title');
		return t('myaaw.security.revoke_title');
	});

	const description = $derived.by(() => {
		if (mode === 'all') {
			return t('myaaw.security.logout_all_desc', { count: activeCount });
		}
		if (login?.current) return t('myaaw.security.revoke_current_desc');
		return t('myaaw.security.revoke_desc');
	});

	const confirmLabel = $derived.by(() => {
		if (mode === 'all') {
			return loading
				? t('myaaw.security.logout_all_loading')
				: t('myaaw.security.logout_all_confirm');
		}
		return loading ? t('myaaw.security.revoking') : t('myaaw.security.revoke_confirm');
	});
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="z-[60] sm:max-w-md">
		<Dialog.Header>
			<Dialog.Title class="flex items-center gap-2 text-base">
				<AlertTriangle class="h-4 w-4 shrink-0 text-destructive dark:text-red-400" />
				<span>{title}</span>
			</Dialog.Title>
			<Dialog.Description class="text-sm leading-relaxed">
				{description}
			</Dialog.Description>
		</Dialog.Header>

		{#if mode === 'single' && login}
			<div class="rounded-xl border bg-muted/30 p-3">
				<LoginMeta {login} showIp={true} showTimestamps={false} />
			</div>
		{/if}

		{#if error}
			<p
				role="alert"
				class="rounded-lg border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive"
			>
				{error}
			</p>
		{/if}

		<Dialog.Footer class="flex-row flex-wrap justify-end gap-2">
			<Button type="button" variant="outline" onclick={() => (open = false)} disabled={loading}>
				{t('common.cancel')}
			</Button>
			<Button
				type="button"
				variant="destructive"
				onclick={() => onConfirm()}
				disabled={loading}
				data-confirm-revoke
			>
				{#if loading}
					<Loader2 class="mr-1.5 h-3.5 w-3.5 animate-spin" />
				{/if}
				{confirmLabel}
			</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
