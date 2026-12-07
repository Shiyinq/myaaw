<script lang="ts">
	import { UserRound } from 'lucide-svelte';
	import { colorOf, type BloubCycle, type BloubMood } from '$lib/bloub';
	import Myaaw from '$lib/components/common/Myaaw.svelte';
	import RuntimeBadge from '$lib/components/common/RuntimeBadge.svelte';
	import type { AgentWorkStatus } from './activity';
	import type { TeamsNode } from '$lib/stores/teams.svelte';
	import { agentSelection } from '$lib/stores/selectedAgent.svelte';

	let {
		node,
		size = 36,
		status
	}: { node: TeamsNode; size?: number; status?: AgentWorkStatus } = $props();
	const agent = $derived(agentSelection.agents.find((entry) => node.id === `agent:${entry.name}`));
	const iconSize = $derived(Math.max(12, Math.round(size * 0.48)));
	const badgeSize = $derived<'xs' | 'sm' | 'md'>(size >= 48 ? 'md' : size <= 24 ? 'xs' : 'sm');
	const mascotMotion = $derived.by<{ mood: BloubMood; cycle?: BloubCycle }>(() => {
		switch (status) {
			case 'working':
				return { mood: 'typing' };
			case 'approval':
				return { mood: 'attentif', cycle: 'notification' };
			case 'stopped':
				return { mood: 'attentif', cycle: 'sleep' };
			case 'idle':
				return { mood: 'attentif', cycle: 'idle' };
			default:
				return { mood: 'attentif' };
		}
	});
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
		<Myaaw
			mood={mascotMotion.mood}
			cycle={mascotMotion.cycle}
			{size}
			color={colorOf(agent?.agent_color ?? node.color)}
		/>
		{#if agent}
			<RuntimeBadge
				runtimeType={agent.runtime_type}
				runtimePreset={agent.runtime_preset}
				size={badgeSize}
				class="-top-1 -left-1"
			/>
			<span
				class={[
					'absolute right-[4%] bottom-[8%] z-10 rounded-full ring-card',
					size >= 48 ? 'size-3 ring-2' : size <= 24 ? 'size-1.5 ring-[1.5px]' : 'size-2 ring-[1.5px]',
					agent.running ? 'bg-emerald-500' : 'bg-muted-foreground/40'
				]}
			></span>
		{/if}
	{/if}
</span>
