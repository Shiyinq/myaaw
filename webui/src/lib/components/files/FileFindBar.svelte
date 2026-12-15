<script lang="ts">
	import { ArrowDown, ArrowUp, Search, X } from 'lucide-svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';

	interface Props {
		query: string;
		caseSensitive: boolean;
		matchCount: number;
		activeIndex: number;
		onQueryChange: (value: string) => void;
		onToggleCase: () => void;
		onPrev: (focusTarget?: boolean) => void;
		onNext: (focusTarget?: boolean) => void;
		onClose: () => void;
	}

	let {
		query,
		caseSensitive,
		matchCount,
		activeIndex,
		onQueryChange,
		onToggleCase,
		onPrev,
		onNext,
		onClose
	}: Props = $props();

	const { t } = useTranslation();

	let inputEl = $state<HTMLInputElement | null>(null);

	export function focusAndSelect() {
		inputEl?.focus();
		inputEl?.select();
	}

	function handleKeydown(event: KeyboardEvent) {
		if (event.key === 'Enter') {
			event.preventDefault();
			if (event.shiftKey) {
				onPrev(false);
			} else {
				onNext(false);
			}
		} else if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			onClose();
		}
	}
</script>

<div
	data-find-bar
	role="search"
	aria-label={t('myaaw.files.find_in_file')}
	class="flex shrink-0 flex-wrap items-center gap-1.5 border-b bg-muted/30 px-3 py-1.5"
>
	<div class="relative flex min-w-44 flex-1 items-center sm:max-w-xs">
		<Search class="pointer-events-none absolute left-2.5 h-3.5 w-3.5 text-muted-foreground" />
		<input
			bind:this={inputEl}
			type="text"
			value={query}
			oninput={(event) => onQueryChange((event.currentTarget as HTMLInputElement).value)}
			onkeydown={handleKeydown}
			placeholder={t('myaaw.files.find_placeholder')}
			aria-label={t('myaaw.files.find_in_file')}
			spellcheck="false"
			autocomplete="off"
			class="h-7 w-full rounded-md border border-input bg-background py-1 pr-8 pl-8 text-xs text-foreground shadow-2xs transition-colors outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/30"
		/>
		<button
			type="button"
			onclick={onToggleCase}
			aria-pressed={caseSensitive}
			aria-label={t('myaaw.files.find_match_case')}
			title={t('myaaw.files.find_match_case')}
			class={[
				'absolute right-1 grid h-5 min-w-6 place-items-center rounded px-1 font-mono text-[11px] font-semibold transition-colors',
				caseSensitive
					? 'bg-primary text-primary-foreground'
					: 'text-muted-foreground hover:bg-muted hover:text-foreground'
			]}
		>
			Aa
		</button>
	</div>

	<span
		class={[
			'min-w-14 px-1 text-right font-mono text-[11px] tabular-nums',
			query.length > 0 && matchCount === 0 ? 'text-destructive' : 'text-muted-foreground'
		]}
		aria-live="polite"
		data-find-counter
	>
		{#if query.length > 0}
			{#if matchCount > 0}
				{activeIndex + 1} / {matchCount}
			{:else}
				{t('myaaw.files.find_no_results')}
			{/if}
		{/if}
	</span>

	<div class="flex shrink-0 items-center gap-0.5">
		<button
			type="button"
			disabled={matchCount === 0}
			onclick={() => onPrev(true)}
			title={t('myaaw.files.find_prev')}
			aria-label={t('myaaw.files.find_prev')}
			class="grid h-7 w-7 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:pointer-events-none disabled:opacity-40"
		>
			<ArrowUp class="h-3.5 w-3.5" />
		</button>
		<button
			type="button"
			disabled={matchCount === 0}
			onclick={() => onNext(true)}
			title={t('myaaw.files.find_next')}
			aria-label={t('myaaw.files.find_next')}
			class="grid h-7 w-7 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:pointer-events-none disabled:opacity-40"
		>
			<ArrowDown class="h-3.5 w-3.5" />
		</button>
		<button
			type="button"
			onclick={onClose}
			title={t('myaaw.files.find_close')}
			aria-label={t('myaaw.files.find_close')}
			class="grid h-7 w-7 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
		>
			<X class="h-3.5 w-3.5" />
		</button>
	</div>
</div>
