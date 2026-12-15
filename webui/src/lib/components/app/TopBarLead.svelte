<script lang="ts">
	import { onMount } from 'svelte';
	import type { Snippet } from 'svelte';
	import { topBarLeadSlot } from '$lib/stores';

	interface Props {
		id: string;
		children: Snippet;
	}

	let { id, children }: Props = $props();

	onMount(() => {
		topBarLeadSlot.set({ id, content: children });
		return () => topBarLeadSlot.clear(id);
	});
</script>
