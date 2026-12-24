<script lang="ts">
	import { FileCode2, Folder } from 'lucide-svelte';
	import type { WorkspaceFileRef } from '$lib/utils/fileDrag';

	interface Props {
		refs: WorkspaceFileRef[];
		workingDir?: string;
		/** Add spacing below the chips when the message also has text. */
		spaced?: boolean;
		onOpenFile?: (virtualPath: string) => void;
	}

	let { refs, workingDir, spaced = false, onOpenFile }: Props = $props();
</script>

<div class={['flex flex-wrap items-center gap-1.5', spaced && 'mb-1.5']} data-message-file-refs>
	{#each refs as ref (ref.path)}
		{#if !ref.isDir && workingDir && onOpenFile}
			<button
				type="button"
				class="inline-flex max-w-60 items-center gap-1 rounded-md border border-sky-500/30 bg-sky-500/12 px-2 py-0.5 text-xs font-medium text-sky-600 transition-colors hover:bg-sky-500/20 dark:text-sky-400"
				title={ref.path}
				onclick={() => onOpenFile(`/project/${ref.path}`)}
			>
				<FileCode2 class="h-3 w-3 shrink-0" />
				<span class="min-w-0 truncate">{ref.name}</span>
			</button>
		{:else}
			<span
				class="inline-flex max-w-60 items-center gap-1 rounded-md border border-sky-500/30 bg-sky-500/12 px-2 py-0.5 text-xs font-medium text-sky-600 dark:text-sky-400"
				title={ref.path}
			>
				{#if ref.isDir}
					<Folder class="h-3 w-3 shrink-0" />
				{:else}
					<FileCode2 class="h-3 w-3 shrink-0" />
				{/if}
				<span class="min-w-0 truncate">{ref.name}</span>
			</span>
		{/if}
	{/each}
</div>
