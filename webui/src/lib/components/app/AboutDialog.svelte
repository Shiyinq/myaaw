<script lang="ts">
	import { page } from '$app/state';
	import * as Dialog from '$lib/components/ui/dialog';
	import { serverStore } from '$lib/stores/server.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';

	interface Props {
		open: boolean;
	}

	let { open = $bindable(false) }: Props = $props();

	const { t } = useTranslation();
</script>

<Dialog.Root bind:open>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{t('myaaw.about.title')}</Dialog.Title>
			<Dialog.Description>{t('myaaw.about.description')}</Dialog.Description>
		</Dialog.Header>
		<dl class="grid gap-3">
			<div>
				<dt class="text-xs text-muted-foreground">{t('myaaw.about.webui')}</dt>
				<dd class="font-mono break-all">
					{page.data.webuiVersion || t('myaaw.about.unversioned')}
				</dd>
			</div>
			<div>
				<dt class="text-xs text-muted-foreground">{t('myaaw.about.binary')}</dt>
				<dd class="font-mono break-all" aria-live="polite">
					{#await serverStore.fetchVersion()}
						{t('common.loading')}
					{:then info}
						{info.version || t('myaaw.about.unavailable')}
					{:catch}
						{t('myaaw.about.unavailable')}
					{/await}
				</dd>
			</div>
		</dl>
	</Dialog.Content>
</Dialog.Root>
