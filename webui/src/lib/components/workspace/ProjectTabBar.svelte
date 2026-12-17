<script lang="ts">
	import {
		ChevronDown,
		Columns2,
		FileCode2,
		FileDiff,
		FileText,
		FolderGit2,
		GitCompare,
		Image as ImageIcon,
		ListX,
		MessageSquare,
		Music,
		Paperclip,
		SquareTerminal,
		Video,
		X
	} from 'lucide-svelte';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import type { ProjectWorkspaceTab } from '$lib/types';

	interface Props {
		tabs: ProjectWorkspaceTab[];
		terminalOpen: boolean;
		activeTabId: string;
		onSelectChat: () => void;
		onSelectTerminal: () => void;
		onCloseTerminal: () => void;
		onSelectTab: (id: string) => void;
		onCloseTab: (id: string) => void;
		onCloseAllTabs?: () => void;
		onCloseOtherTabs?: (keepId: string) => void;
		splitMode?: boolean;
		onToggleSplit?: () => void;
	}

	let {
		tabs,
		terminalOpen,
		activeTabId,
		onSelectChat,
		onSelectTerminal,
		onCloseTerminal,
		onSelectTab,
		onCloseTab,
		onCloseAllTabs,
		onCloseOtherTabs,
		splitMode = false,
		onToggleSplit
	}: Props = $props();

	const { t } = useTranslation();

	let root = $state<HTMLElement | null>(null);
	let tabStrip = $state<HTMLElement | null>(null);
	let contextMenuEl = $state<HTMLElement | null>(null);
	let gutter = $state(12);
	let contextMenu = $state<{ tabId: string; x: number; y: number } | null>(null);

	const activeFileTabId = $derived(tabs.some((tab) => tab.id === activeTabId) ? activeTabId : '');

	function attachmentIcon(kind: string) {
		switch (kind) {
			case 'image':
				return ImageIcon;
			case 'video':
				return Video;
			case 'audio':
				return Music;
			case 'pdf':
			case 'file':
				return FileText;
			case 'project':
				return FolderGit2;
			default:
				return Paperclip;
		}
	}

	function handleCloseAllTabs() {
		contextMenu = null;
		if (onCloseAllTabs) {
			onCloseAllTabs();
			return;
		}
		for (const tab of [...tabs]) {
			onCloseTab(tab.id);
		}
	}

	function handleCloseOtherTabs(keepId: string) {
		contextMenu = null;
		if (!keepId) return;
		if (onCloseOtherTabs) {
			onCloseOtherTabs(keepId);
			return;
		}
		for (const tab of [...tabs]) {
			if (tab.id !== keepId) onCloseTab(tab.id);
		}
	}

	function openContextMenu(event: MouseEvent, tabId: string) {
		event.preventDefault();
		const menuWidth = 176;
		const menuHeight = 112;
		const x = Math.max(8, Math.min(event.clientX, window.innerWidth - menuWidth - 8));
		const y = Math.max(8, Math.min(event.clientY, window.innerHeight - menuHeight - 8));
		contextMenu = { tabId, x, y };
	}

	$effect(() => {
		if (!contextMenu) return;
		const close = () => {
			contextMenu = null;
		};
		const onPointerDown = (event: PointerEvent) => {
			const target = event.target as Node | null;
			if (target && contextMenuEl?.contains(target)) return;
			close();
		};
		const onKeyDown = (event: KeyboardEvent) => {
			if (event.key === 'Escape') {
				event.preventDefault();
				close();
			}
		};
		window.addEventListener('pointerdown', onPointerDown, true);
		window.addEventListener('keydown', onKeyDown);
		window.addEventListener('resize', close);
		window.addEventListener('blur', close);
		return () => {
			window.removeEventListener('pointerdown', onPointerDown, true);
			window.removeEventListener('keydown', onKeyDown);
			window.removeEventListener('resize', close);
			window.removeEventListener('blur', close);
		};
	});

	function measureGutter() {
		if (!root) return;
		const bar = document.querySelector('header');
		const rootRect = root.getBoundingClientRect();
		if (!bar) {
			gutter = 12;
			return;
		}
		const barRect = bar.getBoundingClientRect();
		if (barRect.bottom <= rootRect.top + 1) {
			gutter = 12;
			return;
		}
		const edges = [...bar.querySelectorAll('button, a')]
			.map((el) => el.getBoundingClientRect())
			.filter((rect) => rect.width > 0 && rect.left > window.innerWidth / 2)
			.map((rect) => rect.left);
		const actionLeft = edges.length > 0 ? Math.min(...edges) : window.innerWidth;
		gutter = Math.max(12, Math.round(rootRect.right - actionLeft + 8));
	}

	$effect(() => {
		const el = root;
		if (!el) return;
		measureGutter();
		const observer = new ResizeObserver(() => measureGutter());
		observer.observe(el);
		const bar = document.querySelector('header');
		if (bar) observer.observe(bar);
		window.addEventListener('resize', measureGutter);
		return () => {
			observer.disconnect();
			window.removeEventListener('resize', measureGutter);
		};
	});

	$effect(() => {
		const currentId = activeTabId;
		const strip = tabStrip;
		if (!currentId || !strip) return;
		const activeEl = strip.querySelector<HTMLElement>(`[data-tab-id="${CSS.escape(currentId)}"]`);
		activeEl?.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'smooth' });
	});

	function onTabStripWheel(event: WheelEvent) {
		const strip = tabStrip;
		if (!strip) return;
		if (Math.abs(event.deltaY) > Math.abs(event.deltaX) && strip.scrollWidth > strip.clientWidth) {
			event.preventDefault();
			strip.scrollLeft += event.deltaY;
		}
	}
</script>

<!-- Unified workspace tab bar: pinned [Chat | Terminal] on the left + scrollable open files/diffs -->
<div
	bind:this={root}
	class="col-span-full flex h-10 shrink-0 items-center gap-1.5 pl-2"
	style:padding-right="{gutter}px"
>
	<!-- Pinned left group: Chat and Terminal always stay visible regardless of file tab scroll -->
	<div
		class={[
			'flex shrink-0 items-center gap-1',
			tabs.length > 0 && 'border-r border-border/50 pr-1.5'
		]}
	>
		<button
			type="button"
			data-tab-id="chat"
			class={[
				'flex shrink-0 items-center gap-1.5 rounded-md border px-2 py-1 text-xs font-medium transition-colors',
				activeTabId === 'chat' || splitMode
					? 'border-border/80 bg-muted/70 text-foreground'
					: 'border-transparent bg-transparent text-muted-foreground hover:bg-muted/50 hover:text-foreground'
			]}
			onclick={onSelectChat}
			title={t('myaaw.nav.chat')}
		>
			<MessageSquare class="h-3.5 w-3.5 shrink-0" />
			<span>{t('myaaw.nav.chat')}</span>
		</button>

		{#if terminalOpen}
			{@const termSelected = activeTabId === 'terminal'}
			<div
				data-tab-id="terminal"
				class={[
					'flex shrink-0 items-center gap-0.5 rounded-md border text-xs transition-colors',
					termSelected
						? 'border-border/80 bg-muted/70 text-foreground'
						: 'border-transparent bg-transparent text-muted-foreground hover:bg-muted/50 hover:text-foreground'
				]}
			>
				<button
					type="button"
					class="flex items-center gap-1.5 py-1 pr-1 pl-2 text-left font-medium"
					onclick={onSelectTerminal}
					title={t('myaaw.nav.terminal')}
				>
					<SquareTerminal class="h-3.5 w-3.5 shrink-0 text-primary" />
					<span>{t('myaaw.nav.terminal')}</span>
				</button>
				<button
					type="button"
					class="mr-0.5 grid h-5 w-5 shrink-0 place-items-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
					onclick={onCloseTerminal}
					aria-label={t('common.close')}
					title={t('common.close')}
				>
					<X class="h-3 w-3" />
				</button>
			</div>
		{/if}
	</div>

	<!-- Scrollable / swipeable strip for open files, single diffs, and multi-diffs -->
	<div
		bind:this={tabStrip}
		role="tablist"
		onwheel={onTabStripWheel}
		class="flex min-w-0 flex-1 touch-pan-x items-center gap-1 overflow-x-auto [scrollbar-width:none] [-ms-overflow-style:none] [&::-webkit-scrollbar]:hidden"
	>
		{#each tabs as tab (tab.id)}
			{@const selected = tab.id === activeTabId}
			<div
				role="tab"
				aria-selected={selected}
				tabindex={selected ? 0 : -1}
				data-tab-id={tab.id}
				oncontextmenu={(event) => openContextMenu(event, tab.id)}
				class={[
					'group/tab flex max-w-52 shrink-0 items-center gap-0.5 rounded-md border text-xs transition-colors',
					selected
						? 'border-border/80 bg-muted/70 text-foreground'
						: 'border-transparent bg-transparent text-muted-foreground hover:bg-muted/50 hover:text-foreground'
				]}
			>
				<button
					type="button"
					class="flex min-w-0 flex-1 items-center gap-1.5 py-1 pr-1 pl-2 text-left"
					onclick={() => onSelectTab(tab.id)}
					title={tab.kind === 'multi-diff'
						? tab.label
						: tab.path.replace(/^\/project\/?/, '') || tab.label}
				>
					{#if tab.kind === 'multi-diff'}
						<FileDiff class="h-3.5 w-3.5 shrink-0 text-primary" />
					{:else if tab.kind === 'diff'}
						<GitCompare class="h-3.5 w-3.5 shrink-0 text-amber-600 dark:text-amber-400" />
					{:else if tab.kind === 'attachment'}
						{@const AttachmentIcon = attachmentIcon(tab.attachment.kind)}
						<AttachmentIcon class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
					{:else}
						<FileCode2 class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
					{/if}
					<span class="truncate font-medium">{tab.label}</span>
					{#if tab.kind === 'diff' && tab.commit}
						<span class="shrink-0 font-mono text-[10px] text-muted-foreground">
							@{tab.commit.slice(0, 6)}
						</span>
					{:else if tab.kind === 'diff' && tab.staged}
						<span class="shrink-0 text-[10px] text-emerald-600 dark:text-emerald-400">S</span>
					{/if}
				</button>
				<button
					type="button"
					class="mr-0.5 grid h-5 w-5 shrink-0 place-items-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
					onclick={() => onCloseTab(tab.id)}
					aria-label={t('common.close')}
					title={t('common.close')}
				>
					<X class="h-3 w-3" />
				</button>
			</div>
		{/each}
	</div>

	<!-- Pinned right action control: always reachable regardless of horizontal tab scroll -->
	{#if tabs.length > 0 || onToggleSplit}
		<div
			class={[
				'shrink-0 items-center gap-0.5 border-l border-border/50 pl-1.5',
				tabs.length > 0 ? 'flex' : 'hidden md:flex'
			]}
		>
			{#if onToggleSplit}
				<button
					type="button"
					data-testid="toggle-split-view"
					class={[
						'hidden h-7 w-7 shrink-0 place-items-center rounded-md transition-colors md:grid',
						splitMode
							? 'bg-primary/15 text-primary hover:bg-primary/20'
							: 'text-muted-foreground hover:bg-muted hover:text-foreground'
					]}
					onclick={onToggleSplit}
					aria-label={splitMode
						? t('myaaw.workspace.split_view_off')
						: t('myaaw.workspace.split_view')}
					title={splitMode ? t('myaaw.workspace.split_view_off') : t('myaaw.workspace.split_view')}
					aria-pressed={splitMode}
				>
					<Columns2 class="h-3.5 w-3.5" />
				</button>
			{/if}

			{#if tabs.length > 0}
				<button
					type="button"
					data-testid="close-all-tabs"
					class="grid h-7 w-7 shrink-0 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
					onclick={handleCloseAllTabs}
					aria-label={t('myaaw.workspace.close_all_tabs')}
					title={t('myaaw.workspace.close_all_tabs')}
				>
					<ListX class="h-3.5 w-3.5" />
				</button>

				{#if tabs.length >= 2}
					<DropdownMenu.Root>
						<DropdownMenu.Trigger>
							{#snippet child({ props })}
								<button
									{...props}
									type="button"
									data-testid="tab-actions-menu"
									class="grid h-7 w-5 shrink-0 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
									aria-label={t('myaaw.workspace.tab_actions')}
									title={t('myaaw.workspace.tab_actions')}
								>
									<ChevronDown class="h-3.5 w-3.5" />
								</button>
							{/snippet}
						</DropdownMenu.Trigger>
						<DropdownMenu.Content align="end" class="w-44">
							<DropdownMenu.Item
								disabled={!activeFileTabId}
								onclick={() => handleCloseOtherTabs(activeFileTabId)}
							>
								{t('myaaw.workspace.close_other_tabs')}
							</DropdownMenu.Item>
							<DropdownMenu.Item onclick={handleCloseAllTabs}>
								{t('myaaw.workspace.close_all_tabs')}
							</DropdownMenu.Item>
						</DropdownMenu.Content>
					</DropdownMenu.Root>
				{/if}
			{/if}
		</div>
	{/if}
</div>

{#if contextMenu}
	{@const menuTabId = contextMenu.tabId}
	<div
		bind:this={contextMenuEl}
		role="menu"
		class="fixed z-50 min-w-40 rounded-md border bg-popover p-1 text-popover-foreground shadow-md"
		style:left="{contextMenu.x}px"
		style:top="{contextMenu.y}px"
	>
		<button
			type="button"
			role="menuitem"
			class="flex w-full items-center rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground"
			onclick={() => {
				contextMenu = null;
				onCloseTab(menuTabId);
			}}
		>
			{t('common.close')}
		</button>
		<button
			type="button"
			role="menuitem"
			disabled={tabs.length <= 1}
			class="flex w-full items-center rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground disabled:pointer-events-none disabled:opacity-50"
			onclick={() => handleCloseOtherTabs(menuTabId)}
		>
			{t('myaaw.workspace.close_other_tabs')}
		</button>
		<div class="my-1 h-px bg-border"></div>
		<button
			type="button"
			role="menuitem"
			class="flex w-full items-center rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground"
			onclick={handleCloseAllTabs}
		>
			{t('myaaw.workspace.close_all_tabs')}
		</button>
	</div>
{/if}
