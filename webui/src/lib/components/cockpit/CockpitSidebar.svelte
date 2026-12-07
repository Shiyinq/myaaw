<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		ChevronDown,
		ChevronRight,
		DoorOpen,
		LayoutDashboard,
		Network,
		PanelsTopLeft,
		ShieldAlert
	} from 'lucide-svelte';
	import SidebarBrand from '$lib/components/app/SidebarBrand.svelte';
	import Myaaw from '$lib/components/common/Myaaw.svelte';
	import RuntimeBadge from '$lib/components/common/RuntimeBadge.svelte';
	import KanbanProjectsList from '$lib/components/kanban/KanbanProjectsList.svelte';
	import KanbanSidebar from '$lib/components/kanban/KanbanSidebar.svelte';
	import TeamsSidebar from '$lib/components/teams/TeamsSidebar.svelte';
	import { resolveAgentActivity } from '$lib/components/teams/activity';
	import { colorOf, type BloubCycle, type BloubMood } from '$lib/bloub';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { agentSelection, toastStore } from '$lib/stores';
	import { approvalQueue } from '$lib/stores/approvalQueue.svelte';
	import { botPreviews } from '$lib/stores/botPreviews.svelte';
	import { conversationsStore } from '$lib/stores/conversations.svelte';
	import { kanbanStore } from '$lib/stores/kanban.svelte';
	import { TEAM_AGENT_DRAG_TYPE, teamsStore } from '$lib/stores/teams.svelte';
	import { unreadChats } from '$lib/stores/unreadChats.svelte';

	let {
		compact = false,
		showExit,
		isTeams,
		isKanban = false,
		onClose
	}: {
		compact?: boolean;
		showExit: boolean;
		isTeams: boolean;
		isKanban?: boolean;
		onClose: () => void;
	} = $props();

	const { t } = useTranslation();

	function agentMotion(name: string, running: boolean): { mood: BloubMood; cycle?: BloubCycle } {
		if (!running) return { mood: 'attentif', cycle: 'sleep' };
		const activity = resolveAgentActivity(name);
		if (activity.status === 'approval') return { mood: 'attentif', cycle: 'notification' };
		if (activity.status === 'working') return { mood: 'typing' };
		return { mood: 'attentif', cycle: 'idle' };
	}

	let mainAgentsCollapsed = $state(false);

	const items = [
		{ href: '/app/cockpit', label: 'myaaw.cockpit.overview', icon: LayoutDashboard },
		{ href: '/app/cockpit/teams', label: 'myaaw.nav.teams', icon: Network },
		{ href: '/app/cockpit/kanban', label: 'myaaw.cockpit.kanban', icon: PanelsTopLeft }
	];

	const colorDots: Record<string, string> = {
		violet: 'bg-violet-500',
		bleu: 'bg-blue-500',
		vert: 'bg-emerald-500',
		ambre: 'bg-amber-500',
		rose: 'bg-rose-500',
		turquoise: 'bg-teal-500'
	};

	const isCockpitChat = $derived(
		page.url.pathname === '/app/cockpit/chat' || page.url.pathname.startsWith('/app/cockpit/chat/')
	);

	/** Top-level agents directly connected under Root ("user") in the Team graph. */
	const rootAgents = $derived.by(() => {
		const seen = new Set<string>();
		const list: Array<{
			name: string;
			label: string;
			color: ReturnType<typeof colorOf>;
			running: boolean;
			runtimeType?: string;
			runtimePreset?: string;
		}> = [];
		for (const edge of teamsStore.edges) {
			if (edge.parent !== 'user') continue;
			const name = edge.child.startsWith('agent:') ? edge.child.slice('agent:'.length) : edge.child;
			if (!name || seen.has(name)) continue;
			seen.add(name);
			const reg = agentSelection.agents.find((a) => a.name === name);
			list.push({
				name,
				label: edge.label?.trim() || '',
				color: colorOf(reg?.agent_color),
				running: Boolean(reg?.running),
				runtimeType: reg?.runtime_type,
				runtimePreset: reg?.runtime_preset
			});
		}
		return list;
	});

	const rootAgentsApprovalTotal = $derived(
		rootAgents.reduce((sum, a) => sum + approvalQueue.list(a.name).length, 0)
	);
	const rootAgentsUnreadTotal = $derived(
		rootAgents.reduce((sum, a) => sum + unreadChats.count(a.name), 0)
	);

	function readLastConversation(name: string): string {
		if (typeof localStorage === 'undefined') return '';
		try {
			const raw = localStorage.getItem('myaaw_last_conversation');
			if (!raw) return '';
			const parsed: unknown = JSON.parse(raw);
			if (parsed && typeof parsed === 'object') {
				return (parsed as Record<string, string>)[name] ?? '';
			}
		} catch {
			// Ignore malformed localStorage state.
		}
		return '';
	}

	function openRootAgentChat(agentName: string) {
		const switched = agentSelection.selected !== agentName;
		agentSelection.select(agentName);
		if (isCockpitChat && switched) {
			// ChatPage's agent-switch effect will reset cleanly and restore the target agent's last session.
			void goto('/app/cockpit/chat');
			onClose();
			return;
		}
		const targetId =
			readLastConversation(agentName) || botPreviews.get(agentName)?.conversationId || '';
		const targetHref = targetId
			? `/app/cockpit/chat/${encodeURIComponent(targetId)}`
			: '/app/cockpit/chat';
		if (!isCockpitChat || page.url.pathname !== targetHref) {
			void goto(targetHref);
		}
		onClose();
	}

	const observedUnreadAgents = new Set<string>();

	// Seed unread counters for direct root agents even when the user entered
	// Cockpit directly without visiting BotsSidebar first.
	$effect(() => {
		const names = rootAgents.map((a) => a.name);
		for (const name of names) {
			if (observedUnreadAgents.has(name)) continue;
			observedUnreadAgents.add(name);
			void (async () => {
				try {
					const res = await conversationsStore.fetchList(name, { limit: 10 });
					const rows = res.conversations ?? [];
					if (rows.length > 0) {
						unreadChats.observe(name, rows, unreadChats.revision());
						const top = rows[0];
						if (top && !botPreviews.get(name)?.conversationId) {
							botPreviews.seed(name, {
								conversationId: top.id,
								text: '',
								title: top.title ?? '',
								updatedAt: top.updated_at ?? ''
							});
						}
					}
				} catch {
					// Ignore offline or stopped agents.
				}
			})();
		}
	});

	onMount(() => {
		if (!teamsStore.loaded && !teamsStore.loading) {
			void teamsStore.hydrate();
		}
		if (
			!kanbanStore.loaded &&
			!kanbanStore.loading &&
			!page.params.project &&
			page.url.pathname !== '/app/cockpit' &&
			page.url.pathname !== '/app/cockpit/kanban'
		) {
			void kanbanStore.fetchOverview();
		}
	});

	// Match BotsSidebar: wait for the 200ms width transition before swapping rail content.
	let contentCompact = $state(untrack(() => compact));
	$effect(() => {
		const target = compact;
		if (target === contentCompact) return;
		// Expanding: swap to the full layout immediately so rows grow from the left edge
		// while the width animates. Collapsing: wait for the width transition to finish.
		if (!target) {
			contentCompact = false;
			return;
		}
		const timer = setTimeout(() => (contentCompact = target), 200);
		return () => clearTimeout(timer);
	});
</script>

<!-- Exact same brand header & collapse/expand toggle as the main Bots/Studio sidebar -->
<SidebarBrand {compact} badge={t('myaaw.cockpit.badge')} {onClose} />

<div class={['shrink-0 border-b pb-3', contentCompact ? 'px-2' : 'px-3']}>
	<nav aria-label={t('myaaw.cockpit.title')} class="space-y-1">
		{#each items as item (item.href)}
			{@const active =
				item.href === '/app/cockpit'
					? page.url.pathname === item.href
					: page.url.pathname === item.href || page.url.pathname.startsWith(`${item.href}/`)}
			{@const approvalBadge =
				item.href === '/app/cockpit/kanban' ? kanbanStore.pendingApprovalCount : 0}
			<a
				href={item.href}
				onclick={onClose}
				title={contentCompact ? t(item.label) : undefined}
				aria-label={contentCompact ? t(item.label) : undefined}
				aria-current={active ? 'page' : undefined}
				class={[
					'flex items-center rounded-md text-sm transition-colors',
					contentCompact ? 'relative h-10 w-full justify-center' : 'gap-2 px-2.5 py-1.5',
					active
						? 'bg-accent font-medium text-accent-foreground'
						: 'text-muted-foreground hover:bg-muted hover:text-foreground'
				]}
			>
				<item.icon class="size-4 shrink-0" />
				{#if contentCompact && approvalBadge > 0}
					<span
						class="absolute top-0.5 right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-amber-500 px-1 text-[9px] font-bold text-white tabular-nums"
					>
						{approvalBadge}
					</span>
				{:else if !contentCompact}
					<span class="min-w-0 flex-1 truncate">{t(item.label)}</span>
					{#if approvalBadge > 0}
						<span
							class="inline-flex shrink-0 items-center gap-0.5 rounded-full bg-amber-500/20 px-1.5 py-0.5 text-[10px] font-semibold text-amber-700 tabular-nums dark:text-amber-300"
						>
							<ShieldAlert class="size-2.5" />
							{approvalBadge}
						</span>
					{/if}
				{/if}
			</a>
		{/each}
	</nav>
</div>

{#if rootAgents.length > 0}
	{#if contentCompact}
		<div class="shrink-0 space-y-1 border-b px-2 py-2">
			{#each rootAgents as agent (agent.name)}
				{@const active = isCockpitChat && agentSelection.selected === agent.name}
				{@const pendingApprovals = approvalQueue.list(agent.name).length}
				{@const unread = unreadChats.count(agent.name)}
				{@const compactTotal = pendingApprovals + unread}
				{@const motion = agentMotion(agent.name, agent.running)}
				<button
					type="button"
					onclick={() => openRootAgentChat(agent.name)}
					title={agent.label ? `${agent.name} · ${agent.label}` : agent.name}
					aria-label={agent.name}
					aria-current={active ? 'page' : undefined}
					class={[
						'relative flex h-10 w-full items-center justify-center rounded-md text-left text-sm transition-colors',
						active
							? 'bg-accent font-medium text-accent-foreground'
							: unread > 0 || pendingApprovals > 0
								? 'font-medium text-foreground hover:bg-muted'
								: 'text-muted-foreground hover:bg-muted hover:text-foreground'
					]}
				>
					<span class="relative grid size-7 shrink-0 place-items-center">
						<Myaaw mood={motion.mood} cycle={motion.cycle} size={28} color={agent.color} />
						<RuntimeBadge
							runtimeType={agent.runtimeType}
							runtimePreset={agent.runtimePreset}
							class="-top-1.5 -left-1.5"
						/>
						<span
							aria-hidden="true"
							class={[
								'absolute -right-0.5 bottom-0 z-10 size-2 rounded-full ring-[1.5px] ring-card',
								agent.running ? 'bg-emerald-500' : 'bg-muted-foreground/40'
							]}
						></span>
					</span>
					{#if compactTotal > 0}
						<span
							class={[
								'absolute top-0.5 right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full px-1 text-[9px] font-bold tabular-nums',
								pendingApprovals > 0
									? 'bg-amber-500 text-white'
									: 'bg-primary text-primary-foreground'
							]}
						>
							{compactTotal > 99 ? '99+' : compactTotal}
						</span>
					{/if}
				</button>
			{/each}
		</div>
	{:else}
		<div class={['shrink-0 border-b p-3', mainAgentsCollapsed ? 'pb-2' : 'space-y-1.5']}>
			<div class="flex shrink-0 items-center justify-between gap-2 px-1">
				<button
					type="button"
					class="inline-flex min-w-0 items-center gap-1 text-xs font-semibold text-foreground transition-colors hover:text-primary"
					aria-expanded={!mainAgentsCollapsed}
					onclick={() => (mainAgentsCollapsed = !mainAgentsCollapsed)}
				>
					{#if mainAgentsCollapsed}
						<ChevronRight class="size-3.5 shrink-0" />
					{:else}
						<ChevronDown class="size-3.5 shrink-0" />
					{/if}
					<span class="truncate">{t('myaaw.cockpit.main_agents')}</span>
					{#if mainAgentsCollapsed}
						<span
							class="rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground tabular-nums"
						>
							{rootAgents.length}
						</span>
					{/if}
				</button>
				{#if mainAgentsCollapsed && (rootAgentsApprovalTotal > 0 || rootAgentsUnreadTotal > 0)}
					<span class="flex shrink-0 items-center gap-1">
						{#if rootAgentsApprovalTotal > 0}
							<span
								title={t('myaaw.chat.need_approval')}
								class="inline-flex h-4 min-w-4 items-center justify-center gap-0.5 rounded-full bg-amber-500 px-1 text-[10px] leading-none font-semibold text-white tabular-nums"
							>
								<ShieldAlert class="h-2.5 w-2.5 shrink-0" />
								{rootAgentsApprovalTotal > 9 ? '9+' : rootAgentsApprovalTotal}
							</span>
						{/if}
						{#if rootAgentsUnreadTotal > 0}
							<span
								aria-label={t('myaaw.chat.unread')}
								class="grid h-4 min-w-4 place-items-center rounded-full bg-primary px-1 text-[10px] leading-none font-semibold text-primary-foreground tabular-nums"
							>
								{rootAgentsUnreadTotal > 99 ? '99+' : rootAgentsUnreadTotal}
							</span>
						{/if}
					</span>
				{/if}
			</div>

			{#if !mainAgentsCollapsed}
				<div class="max-h-40 space-y-0.5 overflow-y-auto">
					{#each rootAgents as agent (agent.name)}
						{@const active = isCockpitChat && agentSelection.selected === agent.name}
						{@const pendingApprovals = approvalQueue.list(agent.name).length}
						{@const unread = unreadChats.count(agent.name)}
						{@const motion = agentMotion(agent.name, agent.running)}
						<button
							type="button"
							onclick={() => openRootAgentChat(agent.name)}
							title={agent.label ? `${agent.name} · ${agent.label}` : agent.name}
							aria-label={agent.name}
							aria-current={active ? 'page' : undefined}
							class={[
								'flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-sm transition-colors',
								active
									? 'bg-accent font-medium text-accent-foreground'
									: unread > 0 || pendingApprovals > 0
										? 'font-medium text-foreground hover:bg-muted'
										: 'text-muted-foreground hover:bg-muted hover:text-foreground'
							]}
						>
							<span class="relative grid size-7 shrink-0 place-items-center">
								<Myaaw mood={motion.mood} cycle={motion.cycle} size={28} color={agent.color} />
								<RuntimeBadge
									runtimeType={agent.runtimeType}
									runtimePreset={agent.runtimePreset}
									class="-top-1.5 -left-1.5"
								/>
								<span
									aria-hidden="true"
									class={[
										'absolute -right-0.5 bottom-0 z-10 size-2 rounded-full ring-[1.5px] ring-card',
										agent.running ? 'bg-emerald-500' : 'bg-muted-foreground/40'
									]}
								></span>
							</span>
							<span class="min-w-0 flex-1 truncate">{agent.name}</span>
							{#if pendingApprovals > 0 || unread > 0}
								<span class="flex shrink-0 items-center gap-1">
									{#if pendingApprovals > 0}
										<span
											title={t('myaaw.chat.need_approval')}
											class="inline-flex h-4 min-w-4 items-center justify-center gap-0.5 rounded-full bg-amber-500 px-1 text-[10px] leading-none font-semibold text-white tabular-nums"
										>
											<ShieldAlert class="h-2.5 w-2.5 shrink-0" />
											{pendingApprovals > 9 ? '9+' : pendingApprovals}
										</span>
									{/if}
									{#if unread > 0}
										<span
											aria-label={t('myaaw.chat.unread')}
											class="grid h-4 min-w-4 place-items-center rounded-full bg-primary px-1 text-[10px] leading-none font-semibold text-primary-foreground tabular-nums"
										>
											{unread > 99 ? '99+' : unread}
										</span>
									{/if}
								</span>
							{:else if agent.label}
								<span
									class="max-w-20 shrink-0 truncate rounded bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
								>
									{agent.label}
								</span>
							{/if}
						</button>
					{/each}
				</div>
			{/if}
		</div>
	{/if}
{/if}

{#if contentCompact}
	{#if isTeams}
		<ul class="min-h-0 flex-1 space-y-1.5 overflow-y-auto px-2 py-2.5">
			{#each agentSelection.agents as agent (agent.name)}
				{@const added = teamsStore.hasAgent(agent.name)}
				{@const motion = agentMotion(agent.name, agent.running)}
				<li>
					<button
						type="button"
						draggable={!added}
						title={added
							? `${agent.name} · ${t('myaaw.teams.on_canvas')}`
							: `${agent.name} · ${t('myaaw.teams.agent_hint')}`}
						aria-label={agent.name}
						class={[
							'flex h-10 w-full items-center justify-center rounded-xl transition-colors hover:bg-muted',
							added ? 'bg-accent/60' : 'cursor-grab'
						]}
						ondragstart={(event) => {
							if (!event.dataTransfer || added) return;
							event.dataTransfer.effectAllowed = 'copy';
							event.dataTransfer.setData(TEAM_AGENT_DRAG_TYPE, agent.name);
						}}
						onclick={() => {
							if (added) {
								teamsStore.focusNode(`agent:${agent.name}`);
								return;
							}
							const result = teamsStore.addNode(agent.name, colorOf(agent.agent_color));
							if (!result.ok && result.errorKey) toastStore.error(t(result.errorKey));
						}}
					>
						<span class="relative inline-flex items-center justify-center">
							<Myaaw
								mood={motion.mood}
								cycle={motion.cycle}
								size={26}
								tight
								color={colorOf(agent.agent_color)}
							/>
							<RuntimeBadge
								runtimeType={agent.runtime_type}
								runtimePreset={agent.runtime_preset}
								class="-top-1.5 -left-1.5"
							/>
							<span
								aria-hidden="true"
								class={[
									'absolute -right-0.5 -bottom-0.5 z-10 size-2 rounded-full ring-2 ring-card',
									agent.running ? 'bg-emerald-500' : 'bg-muted-foreground/40'
								]}
							></span>
						</span>
					</button>
				</li>
			{/each}
		</ul>
	{:else}
		<ul class="min-h-0 flex-1 space-y-1.5 overflow-y-auto px-2 py-2.5">
			{#each kanbanStore.projects as project (project.id)}
				{@const active = isKanban && kanbanStore.activeProjectId === project.id}
				{@const pendingCount = kanbanStore.pendingApprovalsForProject(project.id).length}
				<li>
					<a
						href={`/app/cockpit/kanban/${encodeURIComponent(project.id)}`}
						title={project.name}
						aria-label={project.name}
						class={[
							'relative flex h-10 w-full items-center justify-center rounded-lg transition-colors',
							active ? 'bg-accent' : 'hover:bg-muted'
						]}
					>
						<span class={['size-2.5 rounded-full', colorDots[project.color] ?? 'bg-primary']}
						></span>
						{#if pendingCount > 0}
							<span
								class="absolute top-0.5 right-0.5 flex h-3.5 min-w-3.5 items-center justify-center rounded-full bg-amber-500 px-0.5 text-[8px] font-bold text-white tabular-nums"
							>
								{pendingCount}
							</span>
						{/if}
					</a>
				</li>
			{/each}
		</ul>
	{/if}
{:else if isTeams}
	<TeamsSidebar {onClose} />
{:else if isKanban}
	<KanbanSidebar {onClose} />
{:else}
	<KanbanProjectsList {onClose} />
{/if}

{#if showExit}
	<div class={['mt-auto shrink-0', contentCompact ? 'p-2' : 'p-3']}>
		<a
			href="/app"
			onclick={onClose}
			title={t('myaaw.cockpit.open_app')}
			aria-label={t('myaaw.cockpit.open_app')}
			class={[
				'flex items-center rounded-lg border border-border/70 bg-background text-sm font-medium text-foreground shadow-xs transition-colors hover:bg-muted',
				contentCompact ? 'h-10 w-full justify-center' : 'gap-2 px-3 py-2'
			]}
		>
			<DoorOpen class="size-4 shrink-0 text-muted-foreground" />
			{#if !contentCompact}
				<span class="truncate">{t('myaaw.cockpit.open_app')}</span>
			{/if}
		</a>
	</div>
{/if}
