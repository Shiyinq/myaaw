<script lang="ts">
	import { UserRound } from 'lucide-svelte';
	import { colorOf } from '$lib/bloub';
	import Bloub from '$lib/components/common/Bloub.svelte';
	import RuntimeBadge from '$lib/components/common/RuntimeBadge.svelte';
	import type { TeamsNode } from '$lib/stores/teams.svelte';
	import { agentSelection } from '$lib/stores/selectedAgent.svelte';

	let { node, size = 36 }: { node: TeamsNode; size?: number } = $props();
	const agent = $derived(agentSelection.agents.find((entry) => node.id === `agent:${entry.name}`));
	const iconSize = $derived(Math.max(12, Math.round(size * 0.48)));
	const badgeSize = $derived(size >= 48 ? 'md' : 'sm');
</script>

<span
	class="pointer-events-none relative grid shrink-0 place-items-center"
	style:width={`${size}px`}
	style:height={`${size}px`}
	aria-hidden="true"
>
	{#if node.kind === 'user'}
		<span class="grid size-full place-items-center rounded-full bg-muted text-muted-foreground">
			<UserRound style={`width:${iconSize}px;height:${iconSize}px;`} />
		</span>
	{:else}
		<Bloub mood="attentif" {size} color={colorOf(agent?.agent_color ?? node.color)} />
		{#if agent}
			<RuntimeBadge
				runtimeType={agent.runtime_type}
				runtimePreset={agent.runtime_preset}
				size={badgeSize}
				class={size <= 24 ? '-top-1.5 -left-1.5 scale-75' : '-top-1 -left-1'}
			/>
			<span
				class={[
					'absolute right-0 bottom-0 rounded-full ring-2 ring-card',
					size >= 48 ? 'size-3' : 'size-2.5',
					agent.running ? 'bg-emerald-500' : 'bg-muted-foreground/40'
				]}
			></span>
		{/if}
	{/if}
</span>
