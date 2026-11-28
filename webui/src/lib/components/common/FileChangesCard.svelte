<script lang="ts">
	import { ChevronDown, FileDiff, GitCompareArrows } from 'lucide-svelte';
	import { Button } from '$lib/components/ui/button';
	import { cn } from '$lib/utils';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import type { FileChange } from '$lib/types';

	interface Props {
		/** Files the turn created, edited, or removed. */
		changes: FileChange[];
		/** Opens the review surface for the workspace; the button hides when absent. */
		onReview?: () => void;
		/** Opens one file's diff; rows stop being buttons when absent. */
		onOpenChange?: (change: FileChange) => void;
		/** Smaller type for tight surfaces such as group bubbles. */
		compact?: boolean;
		/** Absolute project root, so a row can show the file's full directory. */
		baseDir?: string;
	}

	let { changes, onReview, onOpenChange, compact = false, baseDir = '' }: Props = $props();

	const { t } = useTranslation();

	let expanded = $state(true);

	const rootDir = $derived(baseDir.replace(/\\/g, '/').replace(/\/+$/, ''));

	const totalAdditions = $derived(
		changes.reduce((sum, change) => sum + (change.additions ?? 0), 0)
	);
	const totalDeletions = $derived(
		changes.reduce((sum, change) => sum + (change.deletions ?? 0), 0)
	);
	const summary = $derived(
		changes.length === 1
			? t('myaaw.chat.file_changed_one')
			: t('myaaw.chat.files_changed', { count: changes.length })
	);

	function splitPath(path: string): { name: string; dir: string } {
		const normalized = path.replace(/\\/g, '/');
		const index = normalized.lastIndexOf('/');
		if (index < 0) return { name: normalized, dir: '' };
		return { name: normalized.slice(index + 1), dir: normalized.slice(0, index) };
	}

	/** The directory a row shows: absolute when the project root is known. */
	function directoryOf(path: string): string {
		const { dir } = splitPath(path);
		if (!rootDir) return dir;
		return dir ? `${rootDir}/${dir}` : rootDir;
	}

	function fullPathOf(path: string): string {
		return rootDir ? `${rootDir}/${path}` : path;
	}

	/** Keeps the end of a long path visible, like the IDE change cards. */
	function pathClasses(small: boolean): string {
		// `direction: rtl` moves the ellipsis to the left edge while
		// `unicode-bidi: plaintext` keeps the path itself in reading order, so a
		// long directory keeps its most specific tail visible on narrow screens.
		return cn(
			'min-w-0 flex-1 truncate text-left font-mono text-muted-foreground/70 [direction:rtl] [unicode-bidi:plaintext]',
			small ? 'text-[10px]' : 'text-[10.5px]'
		);
	}

	function statusMeta(kind?: string): { letter: string; label: string; class: string } {
		switch (kind) {
			case 'added':
				return {
					letter: 'A',
					label: t('myaaw.chat.file_added'),
					class: 'text-emerald-600 dark:text-emerald-400'
				};
			case 'deleted':
				return {
					letter: 'D',
					label: t('myaaw.chat.file_deleted'),
					class: 'text-rose-600 dark:text-rose-400'
				};
			case 'renamed':
				return {
					letter: 'R',
					label: t('myaaw.chat.file_renamed'),
					class: 'text-blue-600 dark:text-blue-400'
				};
			default:
				return {
					letter: 'M',
					label: t('myaaw.chat.file_modified'),
					class: 'text-amber-600 dark:text-amber-400'
				};
		}
	}
</script>

{#snippet row(
	name: string,
	dir: string,
	absolute: string,
	status: { letter: string; label: string; class: string },
	change: FileChange
)}
	<span
		class={cn('w-3 shrink-0 font-mono text-[10px] font-bold', status.class)}
		title={status.label}>{status.letter}</span
	>
	<span class="max-w-[45%] shrink-0 truncate font-medium" title={absolute}>{name}</span>
	{#if dir}
		<span class={pathClasses(compact)} title={absolute}>{dir}</span>
	{:else}
		<span class="min-w-0 flex-1"></span>
	{/if}
	<span class="shrink-0 font-mono text-[10.5px] tabular-nums">
		{#if (change.additions ?? 0) > 0}
			<span class="text-emerald-600 dark:text-emerald-400">+{change.additions}</span>
		{/if}
		{#if (change.deletions ?? 0) > 0}
			<span class="ml-1 text-rose-600 dark:text-rose-400">-{change.deletions}</span>
		{/if}
	</span>
{/snippet}

<div
	class={cn(
		'mt-2 overflow-hidden rounded-xl border bg-card/60',
		compact ? 'text-[11px]' : 'text-xs'
	)}
>
	<div class="flex items-center gap-1.5 py-1 pr-1.5 pl-2.5">
		<button
			type="button"
			class="flex min-w-0 flex-1 items-center gap-1.5 text-left"
			aria-expanded={expanded}
			title={t('myaaw.chat.files_toggle')}
			onclick={() => (expanded = !expanded)}
		>
			<FileDiff class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
			<span class="min-w-0 truncate font-medium">{summary}</span>
			<span class="shrink-0 font-mono text-[11px] tabular-nums">
				<span class="text-emerald-600 dark:text-emerald-400">+{totalAdditions}</span>
				<span class="ml-1 text-rose-600 dark:text-rose-400">-{totalDeletions}</span>
			</span>
			<ChevronDown
				class={cn(
					'h-3.5 w-3.5 shrink-0 text-muted-foreground transition-transform',
					expanded && 'rotate-180'
				)}
			/>
		</button>
		{#if onReview}
			<Button
				variant="outline"
				size="sm"
				class="h-6 shrink-0 gap-1 px-2 text-[11px] font-medium"
				onclick={onReview}
				title={t('myaaw.chat.files_review_title')}
			>
				<GitCompareArrows class="h-3 w-3" />
				{t('myaaw.chat.files_review')}
			</Button>
		{/if}
	</div>

	{#if expanded}
		<ul class="divide-y border-t">
			{#each changes as change (change.path)}
				{@const parts = splitPath(change.path)}
				{@const status = statusMeta(change.kind)}
				{@const absolute = fullPathOf(change.path)}
				<li>
					{#if onOpenChange}
						<button
							type="button"
							class="flex w-full items-center gap-2 px-2.5 py-1.5 text-left transition-colors hover:bg-muted/60"
							title={`${t('myaaw.chat.files_open')} · ${absolute}`}
							onclick={() => onOpenChange(change)}
						>
							{@render row(parts.name, directoryOf(change.path), absolute, status, change)}
						</button>
					{:else}
						<div class="flex w-full items-center gap-2 px-2.5 py-1.5" title={absolute}>
							{@render row(parts.name, directoryOf(change.path), absolute, status, change)}
						</div>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</div>
