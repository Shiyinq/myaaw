<script lang="ts">
	import { browser } from '$app/environment';
	import { Bot, FolderGit2, FolderOpen, MessageSquarePlus, Paperclip, Users } from 'lucide-svelte';
	import { isMacDesktopApp } from '$lib/constants/api';
	import { rightRailSlot } from '$lib/stores';
	import { macWindowControlsStyle } from '$lib/stores/preferences.svelte';
	import type { ChatRightPanelKind } from '$lib/stores/projectWorkspace.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { formatShortcut } from '$lib/utils/keys';
	import { cn } from '$lib/utils';

	interface Props {
		/** Active panel currently open in the unified right sidebar, or null when hidden. */
		activePanel: ChatRightPanelKind | null;
		/** Show Info button (false in Classic mode where the left sidebar owns it). */
		showInfoAndNewChat?: boolean;
		/** Show the bottom New Chat action (defaults to `showInfoAndNewChat`; set false in Group rooms). */
		showNewChat?: boolean;
		/** Icon style for the top Info button (`'bot'` in 1-on-1 chat, `'group'` in Group rooms). */
		infoKind?: 'bot' | 'group';
		/** Optional label override for the top Info button (defaults to `myaaw.chat.bot_info`). */
		infoLabel?: string;
		/** Show the Project action, including the folder picker when no project is attached. */
		showProject?: boolean;
		hasProject?: boolean;
		hasGit?: boolean;
		workingDir?: string;
		attachmentCount?: number;
		onToggleInfo: () => void;
		onToggleProject: () => void;
		onToggleAttachments: () => void;
		onNewChat?: () => void;
	}

	let {
		activePanel,
		showInfoAndNewChat = true,
		showNewChat,
		infoKind = 'bot',
		infoLabel = '',
		showProject = false,
		hasProject = false,
		hasGit = false,
		workingDir = '',
		attachmentCount = 0,
		onToggleInfo,
		onToggleProject,
		onToggleAttachments,
		onNewChat
	}: Props = $props();

	const { t } = useTranslation();
	const attachmentsActive = $derived(activePanel === 'attachments');
	const resolvedInfoLabel = $derived(infoLabel || t('myaaw.chat.bot_info'));
	const resolvedShowNewChat = $derived(Boolean(onNewChat) && (showNewChat ?? showInfoAndNewChat));

	const WIDE_MEDIA_QUERY = '(min-width: 768px)';
	let wide = $state(
		browser && typeof window.matchMedia === 'function'
			? window.matchMedia(WIDE_MEDIA_QUERY).matches
			: false
	);
	const isMacDesktop = $derived(
		isMacDesktopApp() || (browser && document.documentElement.dataset.desktopMacos === '1')
	);
	const dockInShell = $derived(isMacDesktop && wide && macWindowControlsStyle.value === 'titlebar');
	const uid = $props.id();
	const rightRailSlotId = `chat-right-activity-bar-${uid}`;

	$effect(() => {
		if (!browser || typeof window.matchMedia !== 'function') return;
		const query = window.matchMedia(WIDE_MEDIA_QUERY);
		const sync = () => {
			wide = query.matches;
		};
		sync();
		query.addEventListener('change', sync);
		return () => query.removeEventListener('change', sync);
	});

	$effect(() => {
		if (!dockInShell) {
			rightRailSlot.clear(rightRailSlotId);
			return;
		}
		rightRailSlot.set({ id: rightRailSlotId, content: railContent });
		return () => rightRailSlot.clear(rightRailSlotId);
	});
	const itemClass = (active: boolean) =>
		cn(
			'relative grid size-9 shrink-0 place-items-center rounded-lg transition-colors focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:outline-none',
			active
				? 'bg-accent text-accent-foreground shadow-2xs'
				: 'text-muted-foreground hover:bg-muted hover:text-foreground'
		);
</script>

{#snippet railContent()}
	<nav
		data-right-activity-bar
		aria-label={resolvedInfoLabel}
		class="relative z-40 hidden h-full w-12 shrink-0 flex-col items-center gap-1 border-l bg-card/70 py-2.5 md:flex"
	>
		{#if showInfoAndNewChat}
			{@const active = activePanel === 'info'}
			<button
				type="button"
				class={itemClass(active)}
				onclick={onToggleInfo}
				title={`${resolvedInfoLabel} (${formatShortcut('mod+shift+h')})`}
				aria-label={resolvedInfoLabel}
				aria-pressed={active}
				aria-keyshortcuts="Control+Shift+H Meta+Shift+H"
			>
				{#if infoKind === 'group'}
					<Users class="h-4.5 w-4.5" />
				{:else}
					<Bot class="h-4.5 w-4.5" />
				{/if}
			</button>
		{/if}

		{#if showProject}
			{@const active = activePanel === 'project' && hasProject}
			<button
				type="button"
				class={itemClass(active)}
				onclick={onToggleProject}
				title={workingDir
					? `${t('myaaw.workspace.tab_project')}: ${workingDir}`
					: t('myaaw.workspace.attach_tooltip')}
				aria-label={t('myaaw.workspace.tab_project')}
				aria-pressed={active}
			>
				{#if hasProject && hasGit}
					<FolderGit2 class={cn('h-4.5 w-4.5', hasProject && !active && 'text-primary')} />
				{:else}
					<FolderOpen class={cn('h-4.5 w-4.5', hasProject && !active && 'text-primary')} />
				{/if}
			</button>
		{/if}

		<button
			type="button"
			class={itemClass(attachmentsActive)}
			onclick={onToggleAttachments}
			title={`${t('myaaw.chat.attachments_open')} (${formatShortcut('mod+shift+a')})`}
			aria-label={t('myaaw.chat.attachments_open')}
			aria-pressed={attachmentsActive}
			aria-keyshortcuts="Control+Shift+A Meta+Shift+A"
		>
			<Paperclip class="h-4.5 w-4.5" />
			{#if attachmentCount > 0}
				<span
					class="absolute top-0.5 right-0.5 grid min-w-4 place-items-center rounded-full bg-primary px-1 text-[9px] leading-4 font-semibold text-primary-foreground tabular-nums"
				>
					{attachmentCount > 99 ? '99+' : attachmentCount}
				</span>
			{/if}
		</button>

		{#if resolvedShowNewChat && onNewChat}
			<div class="my-0.5 h-px w-5 bg-border/60" role="separator"></div>
			<button
				type="button"
				class={itemClass(false)}
				onclick={onNewChat}
				title={t('myaaw.chat.new')}
				aria-label={t('myaaw.chat.new')}
			>
				<MessageSquarePlus class="h-4.5 w-4.5" />
			</button>
		{/if}
	</nav>
{/snippet}

{#if !dockInShell}
	{@render railContent()}
{/if}
