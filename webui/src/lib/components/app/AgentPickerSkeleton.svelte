<script lang="ts">
	import { useTranslation } from '$lib/i18n/useTranslation';

	const { t } = useTranslation();

	let { compact }: { compact: boolean } = $props();
</script>

<div
	role="status"
	aria-label={t('common.loading')}
	class={[
		'skeleton-group-delayed flex items-center rounded-md',
		compact ? 'h-10 w-full justify-center px-0' : 'h-9 gap-3 border border-input px-2'
	]}
>
	<div
		aria-hidden="true"
		class="size-5 shrink-0 animate-pulse rounded-full bg-muted motion-reduce:animate-none"
	></div>
	{#if !compact}
		<div
			aria-hidden="true"
			class="h-3 w-24 animate-pulse rounded bg-muted motion-reduce:animate-none"
		></div>
	{/if}
</div>
