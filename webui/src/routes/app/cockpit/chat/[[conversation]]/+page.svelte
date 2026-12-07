<script lang="ts">
	import { agentSelection } from '$lib/stores';
	import ChatPage from '../../../chat/[[conversation]]/+page.svelte';
</script>

<svelte:head>
	{#if agentSelection.selected}
		<title>Myaaw | {agentSelection.selected}</title>
	{/if}
</svelte:head>

<ChatPage />
