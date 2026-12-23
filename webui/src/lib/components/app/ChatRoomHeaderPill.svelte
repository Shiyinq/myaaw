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
						'mobile-glass-control mobile-press h-10 rounded-full px-3.5 md:h-11 md:border md:border-border/75 md:bg-card/85 md:px-4 md:shadow-sm md:backdrop-blur-md terminal:rounded-none md:frost-card',
						onclick && 'md:hover:bg-card/95',
						active && 'ring-1 ring-primary/35 md:border-ring/45 md:bg-card/95 md:ring-0'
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
		<span
			class="truncate text-[14px] leading-tight font-semibold tracking-[-0.015em] text-foreground md:text-[13px] md:tracking-tight"
		>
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
		<span
			class="truncate text-[14px] leading-tight font-semibold tracking-[-0.015em] text-foreground md:text-[13px] md:tracking-tight"
		>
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
