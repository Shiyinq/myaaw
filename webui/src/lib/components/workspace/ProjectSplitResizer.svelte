<script lang="ts">
	import { useTranslation } from '$lib/i18n/useTranslation';

	interface Props {
		ratio: number;
		onRatioChange: (ratio: number) => void;
	}

	let { ratio, onRatioChange }: Props = $props();

	const { t } = useTranslation();

	let handle = $state<HTMLElement | null>(null);
	let dragging = $state(false);

	function startResize(event: PointerEvent) {
		const el = handle;
		const grid = el?.closest('[role="group"]') ?? el?.parentElement;
		if (!el || !grid) return;
		event.preventDefault();
		dragging = true;
		el.setPointerCapture(event.pointerId);
		const rect = grid.getBoundingClientRect();

		const onMove = (ev: PointerEvent) => {
			if (rect.width <= 0) return;
			onRatioChange((ev.clientX - rect.left) / rect.width);
		};

		const onUp = (ev: PointerEvent) => {
			dragging = false;
			el.removeEventListener('pointermove', onMove);
			el.removeEventListener('pointerup', onUp);
			el.removeEventListener('pointercancel', onUp);
			if (el.hasPointerCapture(ev.pointerId)) el.releasePointerCapture(ev.pointerId);
		};

		el.addEventListener('pointermove', onMove);
		el.addEventListener('pointerup', onUp);
		el.addEventListener('pointercancel', onUp);
	}

	function onKeydown(event: KeyboardEvent) {
		if (event.key === 'ArrowLeft') {
			event.preventDefault();
			onRatioChange(ratio - 0.03);
		} else if (event.key === 'ArrowRight') {
			event.preventDefault();
			onRatioChange(ratio + 0.03);
		} else if (event.key === 'Home') {
			event.preventDefault();
			onRatioChange(0.2);
		} else if (event.key === 'End') {
			event.preventDefault();
			onRatioChange(0.8);
		}
	}
</script>

<div
	bind:this={handle}
	role="slider"
	aria-orientation="vertical"
	aria-label={t('myaaw.workspace.split_resize_hint')}
	aria-valuemin={20}
	aria-valuemax={80}
	aria-valuenow={Math.round(ratio * 100)}
	tabindex="0"
	class={[
		'group/split-resize relative z-10 col-start-2 row-start-2 hidden cursor-col-resize touch-none items-stretch justify-end transition-colors select-none focus-visible:outline-none md:flex',
		dragging && 'bg-primary/10'
	]}
	onpointerdown={startResize}
	ondblclick={() => onRatioChange(0.5)}
	onkeydown={onKeydown}
	title={t('myaaw.workspace.split_resize_hint')}
>
	<span
		class={[
			'h-full w-px transition-[width,background-color]',
			dragging
				? 'w-0.5 bg-primary'
				: 'bg-border/60 group-hover/split-resize:w-0.5 group-hover/split-resize:bg-primary/70 group-focus-visible/split-resize:w-0.5 group-focus-visible/split-resize:bg-primary/70'
		]}
	></span>
</div>
