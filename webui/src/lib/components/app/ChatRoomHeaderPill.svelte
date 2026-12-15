<script lang="ts">
	import { cn } from '$lib/utils';

	interface Props {
		title: string;
		subtitle?: string;
		/** Highlights the subtitle with the active primary accent (e.g. while replying). */
		subtitleActive?: boolean;
		/** Highlights the pill border while the linked inspector drawer is open. */
		active?: boolean;
		/** Borderless docked presentation for mobile workspace headers when a file/tab bar is open. */
		flat?: boolean;
		tooltip?: string;
		ariaLabel?: string;
		onclick?: () => void;
		class?: string;
	}

	let {
		title,
		subtitle = '',
		subtitleActive = false,
		active = false,
		flat = false,
		tooltip = '',
		ariaLabel = '',
		onclick,
		class: className = ''
	}: Props = $props();

	const pillClass = $derived(
		cn(
			'pointer-events-auto inline-flex min-w-0 max-w-full flex-col justify-center text-left transition-colors focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none',
			flat
				? cn('rounded-lg px-1.5 py-1', onclick && 'hover:bg-muted/70', active && 'bg-muted/80')
				: cn(
						'h-11 rounded-full border border-border/75 bg-card/85 px-4 shadow-sm backdrop-blur-md terminal:rounded-none frost-card',
						onclick && 'hover:bg-card/95',
						active && 'border-ring/45 bg-card/95'
					),
			className
		)
	);
</script>

{#if onclick}
	<button
		type="button"
		data-chat-room-pill
		class={pillClass}
		{onclick}
		title={tooltip || title}
		aria-label={ariaLabel || tooltip || title}
		aria-pressed={active}
	>
		<span class="truncate text-[13px] leading-tight font-semibold tracking-tight text-foreground">
			{title}
		</span>
		{#if subtitle}
			<span
				class={cn(
					'mt-0.5 truncate text-[11px] leading-tight',
					subtitleActive ? 'font-medium text-primary' : 'text-muted-foreground'
				)}
			>
				{subtitle}
			</span>
		{/if}
	</button>
{:else}
	<div data-chat-room-pill class={pillClass} title={tooltip || title}>
		<span class="truncate text-[13px] leading-tight font-semibold tracking-tight text-foreground">
			{title}
		</span>
		{#if subtitle}
			<span
				class={cn(
					'mt-0.5 truncate text-[11px] leading-tight',
					subtitleActive ? 'font-medium text-primary' : 'text-muted-foreground'
				)}
			>
				{subtitle}
			</span>
		{/if}
	</div>
{/if}
