<script lang="ts">
	import { colorOf, profileSrc } from '$lib/bloub';

	let {
		color,
		size,
		class: className = ''
	}: { color?: string | null; size: number; class?: string } = $props();
</script>

<img
	src={profileSrc(colorOf(color))}
	width={size}
	height={size}
	alt=""
	draggable="false"
	class={['block shrink-0 select-none dark:drop-shadow-[0_0_0.6px_#fff0cd]', className]}
/>
