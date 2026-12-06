<script lang="ts">
	import portrait from '$lib/images/myaaw-profile.svg?inline';

	let { class: className = '' }: { class?: string } = $props();
</script>

<!-- Keep the main portrait available when a separately fetched mascot image fails. -->
<img src={portrait} width="96" height="96" alt="" class={className} draggable="false" />
