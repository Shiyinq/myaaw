<script lang="ts">
	import * as Empty from '$lib/components/ui/empty';
	import EmptyMascot from './EmptyMascot.svelte';
	import type { BloubColor, BloubMood } from '$lib/bloub';
	import { cn } from '$lib/utils';
	import type { LucideIcon } from '$lib/types/icons';

	interface Props {
		title: string;
		description: string;
		icon?: LucideIcon;
		/** Selects the mascot's pose. */
		bloub?: BloubMood;
		/** Overrides the palette; defaults to the selected agent's colour. */
		color?: BloubColor;
		class?: string;
		children?: any;
	}

	let {
		title,
		description,
		icon: IconComponent,
		bloub,
		color,
		class: className,
		children
	}: Props = $props();
</script>

<Empty.Root
	class={cn(
		'border-2 border-dashed bg-muted/5 min-h-87.5 animate-in fade-in zoom-in-95 duration-500',
		className
	)}
>
	<Empty.Header>
		<EmptyMascot mood={bloub} {color}>
			{#snippet fallback()}
				{#if IconComponent}
					<IconComponent class="h-10 w-10 text-muted-foreground/70" />
				{/if}
			{/snippet}
		</EmptyMascot>
		<Empty.Title class="text-xl font-bold">{title}</Empty.Title>
		<Empty.Description class="max-w-70 leading-relaxed">
			{description}
		</Empty.Description>
	</Empty.Header>

	{#if children}
		<Empty.Content class="mt-8">
			{@render children()}
		</Empty.Content>
	{/if}
</Empty.Root>
