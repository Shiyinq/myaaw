<script lang="ts">
	import { Loader2, RefreshCw } from 'lucide-svelte';
	import { Button } from '$lib/components/ui/button';

	interface Props {
		label: string;
		icon: any;
		onclick: () => void;
		loading?: boolean;
		disabled?: boolean;
		variant?: 'default' | 'outline' | 'secondary' | 'ghost' | 'destructive' | 'link';
	}

	let {
		label,
		icon: Icon,
		onclick,
		loading = false,
		disabled = false,
		variant = 'ghost'
	}: Props = $props();

	let tone = $derived(
		variant === 'ghost'
			? 'border border-border/75 bg-card/85 text-muted-foreground shadow-sm backdrop-blur-md hover:bg-card/95 hover:text-foreground dark:border-border/75 dark:bg-card/85 dark:hover:bg-card/95 terminal:rounded-none frost-card'
			: variant === 'outline'
				? 'border border-border/75 bg-card/85 text-foreground shadow-sm backdrop-blur-md hover:bg-card/95 dark:border-border/75 dark:bg-card/85 dark:hover:bg-card/95 terminal:rounded-none frost-card'
				: variant === 'destructive'
					? 'border border-destructive/30 shadow-sm backdrop-blur-md terminal:rounded-none'
					: 'shadow-sm terminal:rounded-none'
	);
</script>

<Button
	{variant}
	size="sm"
	data-topbar-button
	data-topbar-variant={variant}
	data-topbar-refresh={Icon === RefreshCw ? 'true' : undefined}
	class={['hidden h-11 shrink-0 gap-2 rounded-full px-4 text-[13px] sm:inline-flex', tone]}
	{onclick}
	disabled={disabled || loading}
	title={label}
	aria-label={label}
>
	{#if loading}
		<Loader2 class="h-3.5 w-3.5 animate-spin" />
	{:else}
		<Icon class="h-3.5 w-3.5" />
	{/if}
	<span data-topbar-label>{label}</span>
</Button>
<Button
	{variant}
	size="icon-sm"
	class={[
		'mobile-press size-10 shrink-0 rounded-full sm:hidden',
		variant === 'ghost' || variant === 'outline'
			? 'mobile-glass-control text-foreground hover:text-foreground'
			: tone
	]}
	{onclick}
	disabled={disabled || loading}
	aria-label={label}
	title={label}
>
	{#if loading}
		<Loader2 class="size-[18px] animate-spin" />
	{:else}
		<Icon class="size-[18px]" />
	{/if}
</Button>
