<script lang="ts">
	import { browser } from '$app/environment';
	import { Check, ChevronDown, FileDiff, GitCompareArrows, Loader2, Undo2 } from 'lucide-svelte';
	import { Button } from '$lib/components/ui/button';
	import { cn } from '$lib/utils';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import type { FileChange } from '$lib/types';

	type RevertResult = { reverted: string[]; skipped: string[] };
	type RowState = 'kept' | 'reverted';

	interface Props {
		/** Files the turn created, edited, or removed. */
		changes: FileChange[];
		/** Opens the review surface for the workspace; the button hides when absent. */
		onReview?: () => void;
		/** Opens one file's diff; rows stop being buttons when absent. */
		onOpenChange?: (change: FileChange) => void;
		/** Reverts files to before the turn; enables Reject when present. */
		onReject?: (paths: string[]) => Promise<RevertResult | null>;
		/** Kept/rejected actions are offered only for the turn still on disk. */
		actionsEnabled?: boolean;
		/** Smaller type for tight surfaces such as group bubbles. */
		compact?: boolean;
		/** Absolute project root, so a row can show the file's full directory. */
		baseDir?: string;
		/** Stable id used to remember kept/reverted rows across reloads. */
		persistKey?: string;
	}

	let {
		changes,
		onReview,
		onOpenChange,
		onReject,
		actionsEnabled = false,
		compact = false,
		baseDir = '',
		persistKey = ''
	}: Props = $props();

	const { t } = useTranslation();

	let expanded = $state(true);
	let busy = $state(false);
	let resolved = $state<Record<string, RowState>>({});

	const rootDir = $derived(baseDir.replace(/\\/g, '/').replace(/\/+$/, ''));
	const storageKey = $derived(persistKey ? `myaaw_file_changes:${persistKey}` : '');
	const pending = $derived(changes.filter((change) => !resolved[change.path]));
	const keptCount = $derived(changes.filter((change) => resolved[change.path] === 'kept').length);
	const revertedCount = $derived(
		changes.filter((change) => resolved[change.path] === 'reverted').length
	);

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
	const resolvedLabel = $derived(
		keptCount > 0 && revertedCount === 0
			? t('myaaw.chat.files_kept')
			: revertedCount > 0 && keptCount === 0
				? t('myaaw.chat.files_reverted')
				: t('myaaw.chat.files_reviewed')
	);

	let loadedKey = '';
	$effect(() => {
		const key = storageKey;
		if (!browser || !key || key === loadedKey) return;
		loadedKey = key;
		try {
			const raw = localStorage.getItem(key);
			resolved = raw ? (JSON.parse(raw) as Record<string, RowState>) : {};
		} catch {
			resolved = {};
		}
	});

	function persistResolved() {
		if (!browser || !storageKey) return;
		try {
			localStorage.setItem(storageKey, JSON.stringify(resolved));
		} catch {
			// Storage can be full or disabled; the in-memory state still works.
		}
	}

	function keep(paths: string[]) {
		if (paths.length === 0) return;
		const next = { ...resolved };
		for (const path of paths) next[path] = 'kept';
		resolved = next;
		persistResolved();
	}

	async function reject(paths: string[]) {
		if (!onReject || paths.length === 0 || busy) return;
		busy = true;
		try {
			const result = await onReject(paths);
			if (!result) return;
			const next = { ...resolved };
			for (const path of result.reverted) next[path] = 'reverted';
			resolved = next;
			persistResolved();
		} finally {
			busy = false;
		}
	}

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

{#snippet rowActions(change: FileChange)}
	<div
		class="flex shrink-0 items-center gap-0.5 transition-opacity sm:opacity-0 sm:group-hover/row:opacity-100 sm:group-focus-within/row:opacity-100 [@media(hover:none)]:opacity-100"
	>
		{#if onOpenChange}
			<button
				type="button"
				class="rounded px-1.5 py-0.5 text-[10.5px] font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
				onclick={() => onOpenChange?.(change)}
			>
				{t('myaaw.chat.files_review')}
			</button>
		{/if}
		<button
			type="button"
			class="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10.5px] font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
			title={t('myaaw.chat.files_keep_title')}
			aria-label={t('myaaw.chat.files_keep_title')}
			onclick={() => keep([change.path])}
		>
			<Check class="h-3 w-3" />
			<span class="hidden sm:inline">{t('myaaw.chat.files_keep')}</span>
		</button>
		<button
			type="button"
			class="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10.5px] font-medium text-muted-foreground transition-colors hover:bg-destructive/10 hover:text-destructive disabled:opacity-50"
			title={t('myaaw.chat.files_reject_title')}
			aria-label={t('myaaw.chat.files_reject_title')}
			disabled={busy}
			onclick={() => void reject([change.path])}
		>
			{#if busy}
				<Loader2 class="h-3 w-3 animate-spin" />
			{:else}
				<Undo2 class="h-3 w-3" />
			{/if}
			<span class="hidden sm:inline">{t('myaaw.chat.files_reject')}</span>
		</button>
	</div>
{/snippet}

{#snippet row(
	name: string,
	dir: string,
	absolute: string,
	status: { letter: string; label: string; class: string },
	change: FileChange,
	state: RowState | undefined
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
	<span
		class={cn(
			'shrink-0 font-mono text-[10.5px] tabular-nums',
			state === 'reverted' && 'line-through opacity-50'
		)}
	>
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
			{#if pending.length === 0 && changes.length > 0}
				<span
					class="inline-flex shrink-0 items-center gap-0.5 rounded-full border bg-muted/60 px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
				>
					<Check class="h-2.5 w-2.5" />
					{resolvedLabel}
				</span>
			{/if}
			<ChevronDown
				class={cn(
					'h-3.5 w-3.5 shrink-0 text-muted-foreground transition-transform',
					expanded && 'rotate-180'
				)}
			/>
		</button>

		{#if actionsEnabled && onReject && pending.length > 0}
			<button
				type="button"
				class="inline-flex h-6 shrink-0 items-center gap-1 rounded-md border px-1.5 text-[11px] font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-50"
				title={t('myaaw.chat.files_keep_all_title')}
				aria-label={t('myaaw.chat.files_keep_all_title')}
				disabled={busy}
				onclick={() => keep(pending.map((change) => change.path))}
			>
				<Check class="h-3 w-3" />
				<span class="hidden sm:inline">{t('myaaw.chat.files_keep_all')}</span>
			</button>
			<button
				type="button"
				class="inline-flex h-6 shrink-0 items-center gap-1 rounded-md border px-1.5 text-[11px] font-medium text-muted-foreground transition-colors hover:border-destructive/40 hover:bg-destructive/10 hover:text-destructive disabled:opacity-50"
				title={t('myaaw.chat.files_reject_all_title')}
				aria-label={t('myaaw.chat.files_reject_all_title')}
				disabled={busy}
				onclick={() => void reject(pending.map((change) => change.path))}
			>
				{#if busy}
					<Loader2 class="h-3 w-3 animate-spin" />
				{:else}
					<Undo2 class="h-3 w-3" />
				{/if}
				<span class="hidden sm:inline">{t('myaaw.chat.files_reject_all')}</span>
			</button>
		{/if}

		{#if onReview}
			<Button
				variant="outline"
				size="sm"
				class="h-6 shrink-0 gap-1 px-2 text-[11px] font-medium"
				onclick={onReview}
				title={t('myaaw.chat.files_review_title')}
				aria-label={t('myaaw.chat.files_review_title')}
			>
				<GitCompareArrows class="h-3 w-3" />
				<span class="hidden sm:inline">{t('myaaw.chat.files_review')}</span>
			</Button>
		{/if}
	</div>

	{#if expanded}
		<ul class="divide-y border-t">
			{#each changes as change (change.path)}
				{@const parts = splitPath(change.path)}
				{@const status = statusMeta(change.kind)}
				{@const absolute = fullPathOf(change.path)}
				{@const state = resolved[change.path]}
				<li class="group/row flex items-center gap-2 px-2.5 py-1.5">
					{#if onOpenChange}
						<button
							type="button"
							class="flex min-w-0 flex-1 items-center gap-2 text-left"
							title={`${t('myaaw.chat.files_open')} · ${absolute}`}
							onclick={() => onOpenChange?.(change)}
						>
							{@render row(parts.name, directoryOf(change.path), absolute, status, change, state)}
						</button>
					{:else}
						<div class="flex min-w-0 flex-1 items-center gap-2" title={absolute}>
							{@render row(parts.name, directoryOf(change.path), absolute, status, change, state)}
						</div>
					{/if}

					{#if state === 'kept'}
						<span
							class="shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
						>
							{t('myaaw.chat.files_kept')}
						</span>
					{:else if state === 'reverted'}
						<span
							class="shrink-0 rounded-full border border-destructive/30 px-1.5 py-0.5 text-[10px] font-medium text-destructive"
						>
							{t('myaaw.chat.files_reverted')}
						</span>
					{:else if actionsEnabled && onReject}
						{@render rowActions(change)}
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</div>
