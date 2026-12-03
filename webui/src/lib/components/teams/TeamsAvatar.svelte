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
	const badgeSize = $derived<'xs' | 'sm' | 'md'>(size >= 48 ? 'md' : size <= 24 ? 'xs' : 'sm');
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
				class="-top-1 -left-1"
			/>
			<span
				class={[
					'absolute right-[6%] bottom-[14%] rounded-full ring-card',
					size >= 48 ? 'size-3 ring-2' : size <= 24 ? 'size-1.5 ring-[1.5px]' : 'size-2 ring-2',
					agent.running ? 'bg-emerald-500' : 'bg-muted-foreground/40'
				]}
			></span>
		{/if}
	{/if}
</span>
