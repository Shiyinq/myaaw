<script lang="ts">
	import AttachmentPreview from '$lib/components/app/AttachmentPreview.svelte';
	import ProjectDrawer from '$lib/components/app/ProjectDrawer.svelte';
	import FileViewerPane from '$lib/components/files/FileViewerPane.svelte';
	import type { FileAskQuotePayload } from './FileSelectionAsk.svelte';
	import GitDiffViewer from './GitDiffViewer.svelte';
	import GitMultiDiffViewer from './GitMultiDiffViewer.svelte';
	import type { ConversationAttachment, ProjectWorkspaceTab } from '$lib/types';

	interface Props {
		agent: string;
		conversationId: string;
		activeTab: ProjectWorkspaceTab | null;
		refreshKey?: number;
		onCloseTab: (id: string) => void;
		onOpenFile: (virtualPath: string) => void;
		onSaved?: () => void;
		onAskQuote?: (quote: FileAskQuotePayload) => void;
		onGitChanged?: () => void;
		onShowInChat?: (item: ConversationAttachment) => void;
	}

	let {
		agent,
		conversationId,
		activeTab,
		refreshKey = 0,
		onCloseTab,
		onOpenFile,
		onSaved,
		onAskQuote,
		onGitChanged,
		onShowInChat
	}: Props = $props();

	const handleGitChanged = $derived(onGitChanged ?? onSaved);
</script>

{#if activeTab}
	<div class="min-h-0 flex-1 bg-background">
		{#if activeTab.kind === 'file'}
			{#key activeTab.id}
				<FileViewerPane
					{agent}
					path={activeTab.path}
					{conversationId}
					embedded
					onClose={() => onCloseTab(activeTab.id)}
					{onSaved}
					{onAskQuote}
				/>
			{/key}
		{:else if activeTab.kind === 'multi-diff' && conversationId}
			{#key activeTab.id}
				<GitMultiDiffViewer
					{agent}
					{conversationId}
					scope={activeTab.scope}
					commit={activeTab.commit}
					{refreshKey}
					embedded
					onClose={() => onCloseTab(activeTab.id)}
					{onOpenFile}
					{onAskQuote}
					onGitChanged={handleGitChanged}
				/>
			{/key}
		{:else if activeTab.kind === 'diff' && conversationId}
			{#key activeTab.id}
				<GitDiffViewer
					{agent}
					{conversationId}
					path={activeTab.path}
					staged={activeTab.staged}
					untracked={activeTab.untracked}
					commit={activeTab.commit}
					embedded
					onClose={() => onCloseTab(activeTab.id)}
					{onOpenFile}
					{onAskQuote}
					onGitChanged={handleGitChanged}
				/>
			{/key}
		{:else if activeTab.kind === 'attachment'}
			{#key activeTab.id}
				{#if activeTab.attachment.kind === 'project'}
					<ProjectDrawer
						{agent}
						path={activeTab.attachment.path}
						name={activeTab.attachment.file_name}
						projectType={activeTab.attachment.project_type}
						embedded
						onClose={() => onCloseTab(activeTab.id)}
					/>
				{:else}
					<AttachmentPreview
						{agent}
						item={activeTab.attachment}
						embedded
						onClose={() => onCloseTab(activeTab.id)}
						onShowInChat={(item) => onShowInChat?.(item)}
					/>
				{/if}
			{/key}
		{/if}
	</div>
{/if}
