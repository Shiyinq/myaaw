<script lang="ts">
	import type { BloubColor, BloubMood } from '$lib/bloub';
	import type { Snippet } from 'svelte';
	import { agentSelection } from '$lib/stores';
	import Myaaw from './Myaaw.svelte';

	let {
		mood = 'curieux',
		color,
		size = 96,
		fallback
	}: {
		mood?: BloubMood;
		color?: BloubColor;
		size?: number;
		fallback?: Snippet;
	} = $props();

	// A quiet loop stays visible for as long as the empty state is on screen.
	const cycle = $derived(
		mood === 'curieux' || mood === 'confus' ? 'idle2' : mood === 'heureux' ? 'idle' : undefined
	);
</script>

<Myaaw
	framing="full"
	{mood}
	{cycle}
	color={color ?? agentSelection.color}
	{size}
	{fallback}
	tight
/>
