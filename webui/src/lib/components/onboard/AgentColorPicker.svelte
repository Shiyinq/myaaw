<script lang="ts">
	import MascotProfile from '$lib/components/common/MascotProfile.svelte';
	import palette from '$lib/mascot-palette.json';
	import { BLOUB_COLORS, BLOUB_DEFAULT_COLOR, type BloubColor } from '$lib/bloub';
	import { useTranslation } from '$lib/i18n/useTranslation';

	interface Props {
		value?: BloubColor;
		/** Radio group name; only needed when two pickers share a page. */
		name?: string;
		disabled?: boolean;
	}

	let {
		value = $bindable(BLOUB_DEFAULT_COLOR),
		name = 'agent-color',
		disabled = false
	}: Props = $props();

	const { t } = useTranslation();
</script>

<div
	role="radiogroup"
	aria-label={t('myaaw.onboard.agent_color_title')}
	class="grid grid-cols-6 gap-2 sm:grid-cols-12"
>
	{#each BLOUB_COLORS as color (color)}
		{@const label = `${palette[color].name} · ${t(`myaaw.bloub.color.${color}`)}`}
		<label class="block cursor-pointer" title={label}>
			<input
				class="peer sr-only"
				type="radio"
				{name}
				value={color}
				bind:group={value}
				{disabled}
				aria-label={label}
			/>
			<span
				class="flex aspect-square items-center justify-center rounded-xl border bg-background transition-colors hover:bg-muted peer-checked:border-primary peer-checked:bg-accent peer-focus-visible:ring-2 peer-focus-visible:ring-ring/50 peer-disabled:cursor-not-allowed peer-disabled:opacity-50"
			>
				<MascotProfile size={34} {color} />
			</span>
		</label>
	{/each}
</div>
