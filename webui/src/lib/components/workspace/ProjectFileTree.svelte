<script lang="ts">
	import {
		Check,
		ChevronDown,
		ChevronRight,
		ChevronsDownUp,
		Copy,
		File as FileIcon,
		FileCode2,
		FilePlus2,
		Folder,
		FolderOpen,
		FolderPlus,
		Loader2,
		Pencil,
		Search,
		Trash2,
		X
	} from 'lucide-svelte';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { filesStore, type FileSearchMatch } from '$lib/stores/files.svelte';
	import { askConfirm } from '$lib/stores/confirm.svelte';
	import { toastStore } from '$lib/stores';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { getErrorMessage } from '$lib/utils/api';
	import { setWorkspaceFileDragData } from '$lib/utils/fileDrag';
	import { buildGitStatusMaps, gitStatusLetter, gitStatusTextClass } from './gitUi';
	import ProjectSidebarSkeleton from './ProjectSidebarSkeleton.svelte';
	import type { FileEntry, GitStatusResponse } from '$lib/types';

	interface Props {
		agent: string;
		conversationId: string;
		childrenMap: Record<string, FileEntry[]>;
		expanded: Record<string, boolean>;
		loadingDir: Record<string, boolean>;
		filesError?: string;
		pending?: boolean;
		gitStatus: GitStatusResponse | null;
		activeFilePath?: string;
		onToggleDir: (entry: FileEntry) => void;
		onCollapseAll: () => void;
		onOpenFile: (virtualPath: string) => void;
		onRefresh: () => Promise<void> | void;
		onFileRenamed?: (fromPath: string, toPath: string) => void;
		onFileDeleted?: (deletedPath: string) => void;
	}

	let {
		agent,
		conversationId,
		childrenMap,
		expanded,
		loadingDir,
		filesError = '',
		pending = false,
		gitStatus,
		activeFilePath = '',
		onToggleDir,
		onCollapseAll,
		onOpenFile,
		onRefresh,
		onFileRenamed,
		onFileDeleted
	}: Props = $props();

	const { t } = useTranslation();

	const SEARCH_DEBOUNCE_MS = 200;
	const SEARCH_LIMIT = 200;

	let filter = $state('');
	let creatingKind = $state<'file' | 'folder' | null>(null);
	let createName = $state('');
	let creating = $state(false);

	let renamingPath = $state('');
	let renameDraft = $state('');
	let renaming = $state(false);

	let searchResults = $state<FileSearchMatch[]>([]);
	let searching = $state(false);
	let searchError = $state('');
	let searchCompletedQuery = $state('');
	let searchRefreshVersion = $state(0);
	let searchSeq = 0;

	let draggingPath = $state('');

	const searchQuery = $derived(filter.trim());
	const isSearchActive = $derived(searchQuery.length > 0);
	const gitMaps = $derived(buildGitStatusMaps(gitStatus));
	const hasExpandedSubdirs = $derived(
		Object.entries(expanded).some(([dir, open]) => dir !== '/project' && open)
	);

	interface FlatRow {
		entry: FileEntry;
		depth: number;
	}

	interface HighlightPart {
		text: string;
		match: boolean;
	}

	interface NormalizedSearchItem {
		virtualPath: string;
		relPath: string;
		name: string;
		parentDir: string;
		isDir: boolean;
		size: number;
	}

	const flatRows = $derived.by(() => {
		const rows: FlatRow[] = [];
		const walk = (dirPath: string, depth: number) => {
			const entries = childrenMap[dirPath] ?? [];
			for (const entry of entries) {
				if (entry.name === '.git') continue;
				rows.push({ entry, depth });
				if (entry.is_dir && expanded[entry.path]) {
					walk(entry.path, depth + 1);
				}
			}
		};
		walk('/project', 0);
		return rows;
	});

	const normalizedSearchItems = $derived.by((): NormalizedSearchItem[] => {
		return searchResults.map((match) => {
			const rawPath = match.path || '';
			const relPath = (match.rel_path || rawPath.replace(/^\/project\/?/, '')).replace(/^\/+/, '');
			const virtualPath = rawPath.startsWith('/project')
				? rawPath
				: relPath
					? `/project/${relPath}`
					: '/project';
			const slashIdx = relPath.lastIndexOf('/');
			const name = match.name || (slashIdx >= 0 ? relPath.slice(slashIdx + 1) : relPath);
			const parentDir = slashIdx >= 0 ? relPath.slice(0, slashIdx) : '';
			return {
				virtualPath,
				relPath: relPath || name,
				name,
				parentDir,
				isDir: Boolean(match.is_dir),
				size: match.size ?? 0
			};
		});
	});

	$effect(() => {
		const query = searchQuery;
		const activeAgent = agent;
		const activeConv = conversationId;
		void searchRefreshVersion;

		if (!query) {
			searchSeq += 1;
			searchResults = [];
			searching = false;
			searchError = '';
			searchCompletedQuery = '';
			return;
		}
		if (!activeAgent || !activeConv) {
			return;
		}

		const seq = ++searchSeq;
		const controller = new AbortController();
		searching = true;
		searchError = '';

		const timer = setTimeout(() => {
			void (async () => {
				try {
					const res = await filesStore.search(activeAgent, query, '/project', activeConv, {
						mode: 'name',
						limit: SEARCH_LIMIT,
						signal: controller.signal
					});
					if (seq !== searchSeq || controller.signal.aborted) return;
					searchResults = res.matches ?? [];
					searchCompletedQuery = query;
				} catch (err) {
					if (seq !== searchSeq || controller.signal.aborted) return;
					if (err instanceof DOMException && err.name === 'AbortError') return;
					searchError = getErrorMessage(err);
					searchResults = [];
					searchCompletedQuery = query;
				} finally {
					if (seq === searchSeq && !controller.signal.aborted) {
						searching = false;
					}
				}
			})();
		}, SEARCH_DEBOUNCE_MS);

		return () => {
			clearTimeout(timer);
			controller.abort();
		};
	});

	function splitHighlight(text: string, query: string): HighlightPart[] {
		const needle = query.trim();
		if (!needle || !text) return [{ text, match: false }];
		const lowerText = text.toLowerCase();
		const lowerNeedle = needle.toLowerCase();
		if (lowerText.length !== text.length) {
			return [{ text, match: false }];
		}
		const parts: HighlightPart[] = [];
		let cursor = 0;
		while (cursor < text.length) {
			const idx = lowerText.indexOf(lowerNeedle, cursor);
			if (idx < 0) {
				parts.push({ text: text.slice(cursor), match: false });
				break;
			}
			if (idx > cursor) {
				parts.push({ text: text.slice(cursor, idx), match: false });
			}
			parts.push({ text: text.slice(idx, idx + lowerNeedle.length), match: true });
			cursor = idx + lowerNeedle.length;
		}
		return parts.length > 0 ? parts : [{ text, match: false }];
	}

	function relativePathOf(virtualPath: string, fallbackName: string): string {
		return virtualPath.replace(/^\/project\/?/, '').replace(/^\/+/, '') || fallbackName;
	}

	function handleRowDragStart(event: DragEvent, virtualPath: string, name: string, isDir: boolean) {
		const target = event.target as HTMLElement | null;
		if (target?.closest('[data-row-actions]')) {
			event.preventDefault();
			return;
		}
		setWorkspaceFileDragData(event, {
			path: relativePathOf(virtualPath, name),
			name,
			isDir
		});
		draggingPath = virtualPath;
	}

	function handleRowDragEnd() {
		draggingPath = '';
	}

	function isCodeFile(name: string): boolean {
		return /\.(ts|tsx|js|jsx|svelte|go|py|rs|java|kt|c|cpp|h|css|scss|html|json|yaml|yml|toml|sql|sh)$/i.test(
			name
		);
	}

	function parentDirOf(virtualPath: string): string {
		const idx = virtualPath.lastIndexOf('/');
		return idx <= 0 ? '/project' : virtualPath.slice(0, idx);
	}

	async function handleCreate(event: SubmitEvent) {
		event.preventDefault();
		const rel = createName.trim().replace(/^\/+/, '');
		if (!rel || !creatingKind || !agent || !conversationId) return;
		creating = true;
		try {
			const virtualPath = `/project/${rel}`;
			if (creatingKind === 'folder') {
				await filesStore.mkdir(agent, virtualPath, '/project', conversationId);
			} else {
				await filesStore.write(agent, virtualPath, '', '/project', conversationId);
				onOpenFile(virtualPath);
			}
			creatingKind = null;
			createName = '';
			await onRefresh();
			searchRefreshVersion += 1;
		} catch (err) {
			toastStore.error(getErrorMessage(err));
		} finally {
			creating = false;
		}
	}

	function startRename(entry: FileEntry) {
		renamingPath = entry.path;
		renameDraft = entry.name;
	}

	function cancelRename() {
		renamingPath = '';
		renameDraft = '';
	}

	async function commitRename(entry: FileEntry) {
		const nextName = renameDraft.trim().replace(/^\/+|\/+$/g, '');
		if (!nextName || nextName === entry.name || nextName.includes('/')) {
			cancelRename();
			return;
		}
		const targetPath = `${parentDirOf(entry.path)}/${nextName}`;
		renaming = true;
		try {
			await filesStore.rename(
				agent,
				entry.path,
				targetPath,
				parentDirOf(entry.path),
				conversationId
			);
			toastStore.success(t('myaaw.workspace.renamed'));
			onFileRenamed?.(entry.path, targetPath);
			cancelRename();
			await onRefresh();
			searchRefreshVersion += 1;
		} catch (err) {
			toastStore.error(getErrorMessage(err));
		} finally {
			renaming = false;
		}
	}

	async function handleDelete(entry: FileEntry) {
		const rel = relativePathOf(entry.path, entry.name);
		const confirmed = await askConfirm({
			title: t('myaaw.workspace.delete_confirm_title', { name: entry.name }),
			message: entry.is_dir
				? t('myaaw.workspace.delete_confirm_folder', { path: rel })
				: t('myaaw.workspace.delete_confirm_file', { path: rel }),
			confirmText: t('myaaw.workspace.delete'),
			variant: 'destructive'
		});
		if (!confirmed) return;

		try {
			await filesStore.remove(
				agent,
				entry.path,
				parentDirOf(entry.path),
				entry.is_dir,
				conversationId
			);
			toastStore.success(t('myaaw.workspace.deleted'));
			onFileDeleted?.(entry.path);
			await onRefresh();
			searchRefreshVersion += 1;
		} catch (err) {
			toastStore.error(getErrorMessage(err));
		}
	}

	async function copyRelativePathText(rel: string) {
		try {
			await navigator.clipboard.writeText(rel);
			toastStore.success(t('myaaw.workspace.path_copied'));
		} catch {
			// Ignore clipboard failures in restricted contexts.
		}
	}

	async function copyRelativePath(entry: FileEntry) {
		await copyRelativePathText(relativePathOf(entry.path, entry.name));
	}
</script>

<div class="flex shrink-0 items-center gap-1 border-b px-2.5 py-1.5" inert={pending}>
	<div class="relative flex-1">
		{#if searching}
			<Loader2
				class="pointer-events-none absolute top-1/2 left-2 h-3 w-3 -translate-y-1/2 animate-spin text-muted-foreground"
			/>
		{:else}
			<Search
				class="pointer-events-none absolute top-1/2 left-2 h-3 w-3 -translate-y-1/2 text-muted-foreground"
			/>
		{/if}
		<Input
			bind:value={filter}
			placeholder={t('myaaw.workspace.filter_files')}
			class={['h-7 pl-6.5 text-xs', filter && 'pr-6']}
			onkeydown={(event) => {
				if (event.key === 'Escape' && filter) {
					event.preventDefault();
					filter = '';
				}
			}}
		/>
		{#if filter}
			<button
				type="button"
				class="absolute top-1/2 right-1.5 grid h-4 w-4 -translate-y-1/2 place-items-center rounded text-muted-foreground hover:bg-muted hover:text-foreground"
				onclick={() => (filter = '')}
				aria-label={t('common.close')}
				title={t('common.close')}
			>
				<X class="h-3 w-3" />
			</button>
		{/if}
	</div>
	<Button
		variant="ghost"
		size="icon-sm"
		onclick={() => {
			creatingKind = creatingKind === 'file' ? null : 'file';
			createName = '';
		}}
		title={t('myaaw.workspace.new_file')}
		aria-label={t('myaaw.workspace.new_file')}
	>
		<FilePlus2 class="h-3.5 w-3.5" />
	</Button>
	<Button
		variant="ghost"
		size="icon-sm"
		onclick={() => {
			creatingKind = creatingKind === 'folder' ? null : 'folder';
			createName = '';
		}}
		title={t('myaaw.workspace.new_folder')}
		aria-label={t('myaaw.workspace.new_folder')}
	>
		<FolderPlus class="h-3.5 w-3.5" />
	</Button>
	<Button
		variant="ghost"
		size="icon-sm"
		disabled={!hasExpandedSubdirs}
		onclick={onCollapseAll}
		title={t('myaaw.workspace.git_collapse_all')}
		aria-label={t('myaaw.workspace.git_collapse_all')}
	>
		<ChevronsDownUp class="h-3.5 w-3.5" />
	</Button>
</div>

{#if creatingKind}
	<form class="flex items-center gap-1 border-b bg-muted/30 px-2.5 py-1.5" onsubmit={handleCreate}>
		<Input
			bind:value={createName}
			placeholder={creatingKind === 'file'
				? t('myaaw.workspace.new_file_placeholder')
				: t('myaaw.workspace.new_folder_placeholder')}
			class="h-7 flex-1 text-xs"
			autofocus
		/>
		<Button
			type="submit"
			size="sm"
			class="h-7 px-2 text-xs"
			disabled={creating || !createName.trim()}
		>
			{t('common.create')}
		</Button>
	</form>
{/if}

<div class="min-h-0 flex-1 overflow-y-auto px-1.5 py-1.5">
	{#if isSearchActive}
		{#if searchError}
			<p class="p-2 text-xs text-destructive">{searchError}</p>
		{:else if searching && normalizedSearchItems.length === 0}
			<div class="flex items-center justify-center gap-2 p-4 text-xs text-muted-foreground">
				<Loader2 class="h-3.5 w-3.5 animate-spin" />
				<span>{t('myaaw.workspace.searching_files')}</span>
			</div>
		{:else if !searching && searchCompletedQuery === searchQuery && normalizedSearchItems.length === 0}
			<p class="p-3 text-center text-xs text-muted-foreground">
				{t('myaaw.workspace.no_matches')}
			</p>
		{:else}
			<div class="space-y-0.5" role="listbox" data-testid="file-search-results">
				{#each normalizedSearchItems as item (item.virtualPath)}
					{@const fileBadge = item.isDir ? undefined : gitMaps.files[item.virtualPath]}
					{@const dirCode = item.isDir ? gitMaps.dirs[item.virtualPath] : undefined}
					{@const isActive = !item.isDir && activeFilePath === item.virtualPath}
					{@const isDragging = draggingPath === item.virtualPath}
					{@const nameParts = splitHighlight(item.name, searchQuery)}
					{@const parentParts = item.parentDir ? splitHighlight(item.parentDir, searchQuery) : []}

					<div
						role="option"
						aria-selected={isActive}
						tabindex={-1}
						draggable="true"
						data-draggable-file="true"
						data-file-path={item.relPath}
						ondragstart={(event) =>
							handleRowDragStart(event, item.virtualPath, item.name, item.isDir)}
						ondragend={handleRowDragEnd}
						class={[
							'group/row relative flex select-none items-center rounded-md pr-1 transition-colors hover:bg-muted/70',
							isActive && 'bg-primary/10 text-foreground',
							isDragging && 'bg-sky-500/5 opacity-50 ring-1 ring-sky-500/50'
						]}
					>
						<button
							type="button"
							class="flex min-w-0 flex-1 items-start gap-2 px-2 py-1.5 text-left leading-tight"
							onclick={() => {
								if (!item.isDir) {
									onOpenFile(item.virtualPath);
								}
							}}
							title={`${item.relPath} — ${t('myaaw.workspace.drag_to_chat')}`}
						>
							{#if item.isDir}
								<Folder class="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" />
							{:else if isCodeFile(item.name)}
								<FileCode2 class="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" />
							{:else}
								<FileIcon class="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" />
							{/if}
							<span class="min-w-0 flex-1">
								<span
									class={[
										'block truncate text-[13px]',
										fileBadge
											? gitStatusTextClass(fileBadge.code)
											: dirCode
												? gitStatusTextClass(dirCode)
												: ''
									]}
								>
									{#each nameParts as part, idx (idx)}
										{#if part.match}
											<mark class="rounded-xs bg-primary/20 px-0.5 font-semibold text-foreground"
												>{part.text}</mark
											>
										{:else}
											{part.text}
										{/if}
									{/each}
								</span>
								{#if item.parentDir}
									<span class="block truncate font-mono text-[11px] text-muted-foreground">
										{#each parentParts as part, idx (idx)}
											{#if part.match}
												<mark class="rounded-xs bg-primary/15 px-0.5 text-foreground"
													>{part.text}</mark
												>
											{:else}
												{part.text}
											{/if}
										{/each}
									</span>
								{/if}
							</span>
						</button>

						<div
							data-row-actions="true"
							class="pointer-events-none absolute top-1/2 right-5 flex -translate-y-1/2 items-center gap-0.5 rounded-md bg-muted/95 px-0.5 opacity-0 shadow-2xs transition-opacity group-focus-within/row:pointer-events-auto group-focus-within/row:opacity-100 group-hover/row:pointer-events-auto group-hover/row:opacity-100 [@media(hover:none)]:pointer-events-auto [@media(hover:none)]:static [@media(hover:none)]:translate-y-0 [@media(hover:none)]:bg-transparent [@media(hover:none)]:px-0 [@media(hover:none)]:opacity-100 [@media(hover:none)]:shadow-none"
						>
							<button
								type="button"
								class="grid h-5 w-5 place-items-center rounded text-muted-foreground hover:bg-background hover:text-foreground"
								onclick={() => void copyRelativePathText(item.relPath)}
								title={t('myaaw.workspace.copy_path')}
								aria-label={t('myaaw.workspace.copy_path')}
							>
								<Copy class="h-3 w-3" />
							</button>
						</div>

						{#if fileBadge}
							<span
								class={[
									'ml-1 w-4 shrink-0 text-center font-mono text-[10px] font-bold',
									gitStatusTextClass(fileBadge.code)
								]}
							>
								{gitStatusLetter(fileBadge.code)}
							</span>
						{:else if dirCode}
							<span
								class={[
									'mr-1 ml-1 h-1.5 w-1.5 shrink-0 rounded-full bg-current opacity-75',
									gitStatusTextClass(dirCode)
								]}
							></span>
						{/if}
					</div>
				{/each}
			</div>
		{/if}
	{:else}
		{#if filesError}
			<p class="p-2 text-xs text-destructive">{filesError}</p>
		{/if}
		{#if !childrenMap['/project']}
			{#if !filesError}
				<ProjectSidebarSkeleton variant="files" />
			{/if}
		{:else if flatRows.length === 0}
			<p class="p-3 text-center text-xs text-muted-foreground">
				{t('myaaw.workspace.dir_empty_hint')}
			</p>
		{:else}
			<div class="space-y-0.5" role="tree">
				{#each flatRows as row (row.entry.path)}
					{@const fileBadge = row.entry.is_dir ? undefined : gitMaps.files[row.entry.path]}
					{@const dirCode = row.entry.is_dir ? gitMaps.dirs[row.entry.path] : undefined}
					{@const isActive = !row.entry.is_dir && activeFilePath === row.entry.path}
					{@const isRenaming = renamingPath === row.entry.path}
					{@const isDragging = draggingPath === row.entry.path}
					{@const relPath = relativePathOf(row.entry.path, row.entry.name)}

					{#if isRenaming}
						<form
							class="flex items-center gap-1 rounded-md bg-muted/60 py-0.5 pr-1"
							style:padding-left="{8 + row.depth * 14}px"
							onsubmit={(e) => {
								e.preventDefault();
								void commitRename(row.entry);
							}}
						>
							<Input
								bind:value={renameDraft}
								placeholder={t('myaaw.workspace.rename_placeholder')}
								class="h-7 flex-1 px-1.5 text-[13px]"
								autofocus
								onkeydown={(e) => {
									if (e.key === 'Escape') {
										e.preventDefault();
										cancelRename();
									}
								}}
							/>
							<button
								type="submit"
								disabled={renaming}
								class="grid h-6 w-6 shrink-0 place-items-center rounded text-emerald-600 hover:bg-muted dark:text-emerald-400"
								aria-label={t('common.save')}
							>
								<Check class="h-3 w-3" />
							</button>
							<button
								type="button"
								onclick={cancelRename}
								class="grid h-6 w-6 shrink-0 place-items-center rounded text-muted-foreground hover:bg-muted"
								aria-label={t('common.cancel')}
							>
								<X class="h-3 w-3" />
							</button>
						</form>
					{:else}
						<div
							role="treeitem"
							aria-selected={isActive}
							aria-expanded={row.entry.is_dir ? Boolean(expanded[row.entry.path]) : undefined}
							tabindex={-1}
							draggable="true"
							data-draggable-file="true"
							data-file-path={relPath}
							ondragstart={(event) =>
								handleRowDragStart(event, row.entry.path, row.entry.name, row.entry.is_dir)}
							ondragend={handleRowDragEnd}
							class={[
								'group/row relative flex select-none items-center rounded-md pr-1 transition-colors hover:bg-muted/70',
								isActive && 'bg-primary/10 text-foreground',
								isDragging && 'bg-sky-500/5 opacity-50 ring-1 ring-sky-500/50'
							]}
						>
							<button
								type="button"
								class="flex min-w-0 flex-1 items-center gap-2 py-1.5 text-left text-[13px] leading-tight"
								style:padding-left="{8 + row.depth * 14}px"
								onclick={() =>
									row.entry.is_dir ? onToggleDir(row.entry) : onOpenFile(row.entry.path)}
								title={`${relPath} — ${t('myaaw.workspace.drag_to_chat')}`}
							>
								{#if row.entry.is_dir}
									{#if loadingDir[row.entry.path]}
										<Loader2 class="h-3.5 w-3.5 shrink-0 animate-spin text-muted-foreground" />
									{:else if expanded[row.entry.path]}
										<ChevronDown class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
									{:else}
										<ChevronRight class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
									{/if}
									{#if expanded[row.entry.path]}
										<FolderOpen class="h-4 w-4 shrink-0 text-muted-foreground" />
									{:else}
										<Folder class="h-4 w-4 shrink-0 text-muted-foreground" />
									{/if}
								{:else}
									<span class="w-3.5 shrink-0"></span>
									{#if isCodeFile(row.entry.name)}
										<FileCode2 class="h-4 w-4 shrink-0 text-muted-foreground" />
									{:else}
										<FileIcon class="h-4 w-4 shrink-0 text-muted-foreground" />
									{/if}
								{/if}
								<span
									class={[
										'min-w-0 flex-1 truncate',
										fileBadge
											? gitStatusTextClass(fileBadge.code)
											: dirCode
												? gitStatusTextClass(dirCode)
												: ''
									]}
								>
									{row.entry.name}
								</span>
							</button>

							<div
								data-row-actions="true"
								class="pointer-events-none absolute top-1/2 right-5 flex -translate-y-1/2 items-center gap-0.5 rounded-md bg-muted/95 px-0.5 opacity-0 shadow-2xs transition-opacity group-focus-within/row:pointer-events-auto group-focus-within/row:opacity-100 group-hover/row:pointer-events-auto group-hover/row:opacity-100 [@media(hover:none)]:pointer-events-auto [@media(hover:none)]:static [@media(hover:none)]:translate-y-0 [@media(hover:none)]:bg-transparent [@media(hover:none)]:px-0 [@media(hover:none)]:opacity-100 [@media(hover:none)]:shadow-none"
							>
								<button
									type="button"
									class="grid h-5 w-5 place-items-center rounded text-muted-foreground hover:bg-background hover:text-foreground"
									onclick={() => void copyRelativePath(row.entry)}
									title={t('myaaw.workspace.copy_path')}
									aria-label={t('myaaw.workspace.copy_path')}
								>
									<Copy class="h-3 w-3" />
								</button>
								<button
									type="button"
									class="grid h-5 w-5 place-items-center rounded text-muted-foreground hover:bg-background hover:text-foreground"
									onclick={() => startRename(row.entry)}
									title={t('myaaw.workspace.rename')}
									aria-label={t('myaaw.workspace.rename')}
								>
									<Pencil class="h-3 w-3" />
								</button>
								<button
									type="button"
									class="grid h-5 w-5 place-items-center rounded text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
									onclick={() => void handleDelete(row.entry)}
									title={t('myaaw.workspace.delete')}
									aria-label={t('myaaw.workspace.delete')}
								>
									<Trash2 class="h-3 w-3" />
								</button>
							</div>

							{#if fileBadge}
								<span
									class={[
										'ml-1 w-4 shrink-0 text-center font-mono text-[10px] font-bold',
										gitStatusTextClass(fileBadge.code)
									]}
								>
									{gitStatusLetter(fileBadge.code)}
								</span>
							{:else if dirCode}
								<span
									class={[
										'mr-1 ml-1 h-1.5 w-1.5 shrink-0 rounded-full bg-current opacity-75',
										gitStatusTextClass(dirCode)
									]}
								></span>
							{/if}
						</div>
					{/if}
				{/each}
			</div>
		{/if}
	{/if}
</div>
