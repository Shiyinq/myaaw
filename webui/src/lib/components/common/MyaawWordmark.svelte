<script lang="ts">
	import { cn } from '$lib/utils';

	interface Props {
		/** Optical size preset tuned for Fraunces Soft Wonky proportions. */
		size?: 'sm' | 'md' | 'lg' | 'xl' | 'hero';
		class?: string;
	}

	let { size = 'lg', class: className = '' }: Props = $props();

	const sizeClasses: Record<NonNullable<Props['size']>, string> = {
		sm: 'myaaw-wordmark-sm text-base leading-[1.25]',
		md: 'myaaw-wordmark-md text-[1.28125rem] leading-[1.16]',
		lg: 'myaaw-wordmark-lg text-[1.625rem] leading-[1.22]',
		xl: 'myaaw-wordmark-xl text-[1.875rem] leading-[1.26]',
		hero: 'myaaw-wordmark-hero text-4xl leading-[1.28]'
	};
</script>

<span class={cn('myaaw-wordmark', sizeClasses[size], className)}>Myaaw</span>
