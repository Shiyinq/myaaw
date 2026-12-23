<script lang="ts">
	import { page } from '$app/state';
	import {
		Bot,
		Boxes,
		Clock,
		DoorOpen,
		History,
		Layers,
		LayoutDashboard,
		Menu,
		MessagesSquare,
		MoreHorizontal,
		Network,
		PanelsTopLeft,
		Puzzle,
		Settings2
	} from 'lucide-svelte';
	import { agentSelection, groupsStore } from '$lib/stores';
	import { approvalQueue } from '$lib/stores/approvalQueue.svelte';
	import { botPreviews } from '$lib/stores/botPreviews.svelte';
	import { kanbanStore } from '$lib/stores/kanban.svelte';
	import type { ShellMode } from '$lib/stores/preferences.svelte';
	import { teamsStore } from '$lib/stores/teams.svelte';
	import { unreadChats } from '$lib/stores/unreadChats.svelte';
	import { agentPageHref, isAgentMoreRoute } from '$lib/utils/agentNav';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import type { LucideIcon } from '$lib/types/icons';

	interface TabEntry {
		id: string;
		label: string;
		ariaLabel?: string;
		icon: LucideIcon;
		href?: string;
		active: boolean;
		badge?: number;
		badgeTone?: 'primary' | 'amber';
		onclick?: () => void;
	}

	interface Props {
		shellMode: ShellMode;
		isCockpit: boolean;
		hidden?: boolean;
		moreOpen?: boolean;
		keyboardOpen?: boolean;
		onOpenDrawer: () => void;
		onOpenMore: () => void;
	}

	let {
		shellMode,
		isCockpit,
		hidden = false,
		moreOpen = false,
		keyboardOpen = $bindable(false),
		onOpenDrawer,
		onOpenMore
	}: Props = $props();

	const { t } = useTranslation();
	const pathname = $derived(page.url.pathname);

	// Hide automatically while an on-screen software keyboard is active so the
	// floating iOS tab bar never collides with text input or the keyboard toolbar.

	$effect(() => {
		if (typeof window === 'undefined') return;
		const vv = window.visualViewport;
		const updateFromViewport = () => {
			if (!vv) {
				keyboardOpen = false;
				return;
			}
			const heightDelta = window.innerHeight - vv.height;
			const activeEl = document.activeElement;
			const editing =
				activeEl instanceof HTMLInputElement ||
				activeEl instanceof HTMLTextAreaElement ||
				activeEl instanceof HTMLSelectElement ||
				(activeEl instanceof HTMLElement && activeEl.isContentEditable);
			keyboardOpen = heightDelta > 140 && editing;
		};

		const onFocusOut = () => {
			// Delay slightly so moving focus between two inputs does not flash.
			window.setTimeout(updateFromViewport, 120);
		};

		vv?.addEventListener('resize', updateFromViewport);
		window.addEventListener('focusin', updateFromViewport);
		window.addEventListener('focusout', onFocusOut);
		return () => {
			vv?.removeEventListener('resize', updateFromViewport);
			window.removeEventListener('focusin', updateFromViewport);
			window.removeEventListener('focusout', onFocusOut);
		};
	});

	const totalUnread = $derived.by(() => {
		let sum = 0;
		for (const bot of agentSelection.agents) {
			sum += unreadChats.count(bot.name);
		}
		for (const grp of groupsStore.groups) {
			sum += groupsStore.unreadCount(grp.id);
		}
		return sum;
	});

	const totalApprovals = $derived.by(() => {
		let sum = 0;
		for (const bot of agentSelection.agents) {
			sum += approvalQueue.list(bot.name).length;
		}
		for (const grp of groupsStore.groups) {
			sum += Math.max(approvalQueue.groupCount(grp.id), grp.pending_approval_count ?? 0);
		}
		return sum;
	});

	const cockpitApprovals = $derived(kanbanStore.pendingApprovalCount);

	const cockpitMainAgentBadge = $derived.by(() => {
		const seen = new Set<string>();
		let approvals = 0;
		let unreads = 0;
		for (const edge of teamsStore.edges) {
			if (edge.parent !== 'user') continue;
			const name = edge.child.startsWith('agent:') ? edge.child.slice('agent:'.length) : edge.child;
			if (!name || seen.has(name)) continue;
			seen.add(name);
			approvals += approvalQueue.list(name).length;
			unreads += unreadChats.count(name);
		}
		return {
			count: approvals > 0 ? approvals : unreads,
			tone: (approvals > 0 ? 'amber' : 'primary') as 'primary' | 'amber'
		};
	});

	const selectedAgent = $derived(agentSelection.selected || agentSelection.current?.name || '');

	const chatHref = $derived.by(() => {
		if (!selectedAgent) return '/app/chat';
		const previewConv = botPreviews.get(selectedAgent)?.conversationId;
		return previewConv ? `/app/chat/${encodeURIComponent(previewConv)}` : '/app/chat';
	});

	const isChatRoute = $derived(
		pathname === '/app/chat' ||
			pathname.startsWith('/app/chat/') ||
			pathname.startsWith('/app/groups/')
	);

	const tabs = $derived.by<TabEntry[]>(() => {
		if (shellMode === 'focus' && !isCockpit) {
			const moreActive =
				moreOpen ||
				isAgentMoreRoute(pathname) ||
				pathname.startsWith('/app/settings') ||
				pathname.startsWith('/app/profile');
			return [
				{
					id: 'focus-chat',
					href: '/app/chat',
					label: t('myaaw.focus.rail_chat'),
					icon: MessagesSquare,
					active: pathname.startsWith('/app/chat')
				},
				{
					id: 'focus-artifacts',
					href: '/app/artifacts',
					label: t('myaaw.focus.rail_artifacts'),
					icon: Layers,
					active: pathname.startsWith('/app/artifacts')
				},
				{
					id: 'focus-schedule',
					href: '/app/schedule',
					label: t('myaaw.focus.rail_schedule'),
					icon: Clock,
					active: pathname.startsWith('/app/schedule')
				},
				{
					id: 'focus-plugins',
					href: '/app/plugins',
					label: t('myaaw.focus.rail_plugins'),
					icon: Puzzle,
					active: pathname.startsWith('/app/plugins')
				},
				{
					id: 'focus-more',
					label: t('common.more'),
					icon: MoreHorizontal,
					active: moreActive,
					onclick: onOpenMore
				}
			];
		}

		if (isCockpit) {
			return [
				{
					id: 'cockpit-overview',
					href: '/app/cockpit',
					label: t('myaaw.cockpit.overview'),
					icon: LayoutDashboard,
					active: pathname === '/app/cockpit'
				},
				{
					id: 'cockpit-agents',
					href: '/app/cockpit/agents',
					label: t('myaaw.nav.bots'),
					icon: Bot,
					active:
						pathname === '/app/cockpit/agents' ||
						pathname.startsWith('/app/cockpit/agents/') ||
						pathname === '/app/cockpit/chat' ||
						pathname.startsWith('/app/cockpit/chat/'),
					badge: cockpitMainAgentBadge.count,
					badgeTone: cockpitMainAgentBadge.tone
				},
				{
					id: 'cockpit-teams',
					href: '/app/cockpit/teams',
					label: t('myaaw.nav.teams'),
					icon: Network,
					active: pathname === '/app/cockpit/teams'
				},
				{
					id: 'cockpit-kanban',
					href: '/app/cockpit/kanban',
					label: t('myaaw.cockpit.kanban'),
					icon: PanelsTopLeft,
					active: pathname === '/app/cockpit/kanban' || pathname.startsWith('/app/cockpit/kanban/'),
					badge: cockpitApprovals,
					badgeTone: 'amber'
				},
				{
					id: 'cockpit-exit',
					href: '/app',
					label: t('myaaw.cockpit.exit_short'),
					ariaLabel: t('myaaw.cockpit.open_app'),
					icon: DoorOpen,
					active: false
				}
			];
		}

		if (shellMode === 'studio') {
			return [
				{
					id: 'studio-fleet',
					href: '/app',
					label: t('myaaw.nav.fleet'),
					icon: Boxes,
					active: pathname === '/app',
					badge: totalApprovals > 0 ? totalApprovals : totalUnread,
					badgeTone: totalApprovals > 0 ? 'amber' : 'primary'
				},
				{
					id: 'studio-dashboard',
					href: '/app/dashboard',
					label: t('myaaw.nav.dashboard'),
					icon: LayoutDashboard,
					active: pathname.startsWith('/app/dashboard')
				},
				{
					id: 'studio-chat',
					href: chatHref,
					label: t('myaaw.nav.chat'),
					icon: MessagesSquare,
					active: isChatRoute
				},
				{
					id: 'studio-cockpit',
					href: '/app/cockpit',
					label: t('myaaw.cockpit.title'),
					icon: Network,
					active: pathname.startsWith('/app/cockpit'),
					badge: cockpitApprovals,
					badgeTone: 'amber'
				},
				{
					id: 'studio-menu',
					label: t('myaaw.nav.menu'),
					icon: Menu,
					active: false,
					onclick: onOpenDrawer
				}
			];
		}

		if (shellMode === 'classic') {
			return [
				{
					id: 'classic-home',
					href: '/app',
					label: t('myaaw.nav.home'),
					icon: Bot,
					active: pathname === '/app',
					badge: totalApprovals > 0 ? totalApprovals : totalUnread,
					badgeTone: totalApprovals > 0 ? 'amber' : 'primary'
				},
				{
					id: 'classic-chat',
					href: chatHref,
					label: t('myaaw.nav.chat'),
					icon: MessagesSquare,
					active: isChatRoute
				},
				{
					id: 'classic-history',
					label: t('myaaw.focus.tab_history'),
					icon: History,
					active: false,
					onclick: onOpenDrawer
				},
				{
					id: 'classic-settings',
					href: '/app/settings',
					label: t('myaaw.nav.settings'),
					icon: Settings2,
					active: pathname.startsWith('/app/settings')
				},
				{
					id: 'classic-more',
					label: t('common.more'),
					icon: MoreHorizontal,
					active: moreOpen || pathname.startsWith('/app/profile'),
					onclick: onOpenMore
				}
			];
		}

		// Default: Bots shell mode — Agents, Cockpit, Artifacts, Schedule, More.
		const botsMoreActive =
			moreOpen ||
			pathname.startsWith('/app/settings') ||
			pathname.startsWith('/app/profile') ||
			pathname.startsWith('/app/plugins') ||
			isAgentMoreRoute(pathname);

		return [
			{
				id: 'bots-home',
				href: '/app',
				label: t('myaaw.nav.bots'),
				icon: Bot,
				active: pathname === '/app',
				badge: totalApprovals > 0 ? totalApprovals : totalUnread,
				badgeTone: totalApprovals > 0 ? 'amber' : 'primary'
			},
			{
				id: 'bots-cockpit',
				href: '/app/cockpit',
				label: t('myaaw.cockpit.title'),
				icon: Network,
				active: pathname.startsWith('/app/cockpit'),
				badge: cockpitApprovals,
				badgeTone: 'amber'
			},
			{
				id: 'bots-artifacts',
				href: agentPageHref('/app/artifacts', selectedAgent),
				label: t('myaaw.nav.artifacts'),
				icon: Layers,
				active: pathname === '/app/artifacts' || pathname.startsWith('/app/artifacts/')
			},
			{
				id: 'bots-schedule',
				href: agentPageHref('/app/schedule', selectedAgent),
				label: t('myaaw.nav.schedule'),
				icon: Clock,
				active: pathname === '/app/schedule' || pathname.startsWith('/app/schedule/')
			},
			{
				id: 'bots-more',
				label: t('common.more'),
				icon: MoreHorizontal,
				active: botsMoreActive,
				onclick: onOpenMore
			}
		];
	});

	const isHidden = $derived(hidden || keyboardOpen);
</script>

<div
	data-mobile-tabbar-shell
	inert={isHidden}
	class={[
		'pointer-events-none fixed inset-x-0 bottom-0 z-40 px-2 pb-[calc(var(--mobile-tabbar-float-gap)+max(var(--safe-bottom),0.25rem))] transition-[transform,opacity] duration-220 ease-out min-[360px]:px-3 md:hidden',
		isHidden ? 'translate-y-[140%] opacity-0' : 'translate-y-0 opacity-100'
	]}
>
	<nav
		data-mobile-tabbar
		aria-label={t('myaaw.nav.mobile_tabbar')}
		class="mobile-tabbar-pill pointer-events-auto mx-auto flex h-[var(--mobile-tabbar-h)] w-full max-w-md items-center justify-around gap-0.5 rounded-full p-1"
	>
		{#each tabs as item (item.id)}
			{@const Icon = item.icon}
			{@const badgeCount = item.badge ?? 0}
			{#if item.href}
				<a
					href={item.href}
					data-mobile-tab={item.id}
					aria-current={item.active ? 'page' : undefined}
					title={item.ariaLabel ?? item.label}
					aria-label={item.ariaLabel ?? item.label}
					class={[
						'mobile-press relative flex h-full min-w-0 flex-1 flex-col items-center justify-center gap-0.5 rounded-full px-1 outline-none focus-visible:ring-2 focus-visible:ring-ring/60',
						item.active ? 'text-primary' : 'text-muted-foreground hover:text-foreground'
					]}
				>
					{#if item.active}
						<span
							aria-hidden="true"
							class="mobile-tabbar-active-pill pointer-events-none absolute inset-0 rounded-full bg-primary/14 ring-1 ring-primary/15"
						></span>
					{/if}
					<span class="relative z-10 flex items-center justify-center">
						<Icon
							class="size-[19px] min-[360px]:size-[20px]"
							strokeWidth={item.active ? 2.25 : 1.85}
						/>
						{#if badgeCount > 0}
							<span
								class={[
									'absolute -top-1.5 -right-2.5 flex h-4 min-w-4 items-center justify-center rounded-full px-1 text-[9.5px] leading-none font-bold tabular-nums ring-2 ring-card',
									item.badgeTone === 'amber'
										? 'bg-amber-500 text-white'
										: 'bg-primary text-primary-foreground'
								]}
							>
								{badgeCount > 99 ? '99+' : badgeCount}
							</span>
						{/if}
					</span>
					<span
						class={[
							'relative z-10 max-w-full truncate text-[length:var(--mobile-tab-label)] leading-none tracking-[-0.01em]',
							item.active ? 'font-semibold' : 'font-medium'
						]}
					>
						{item.label}
					</span>
				</a>
			{:else}
				<button
					type="button"
					data-mobile-tab={item.id}
					aria-pressed={item.active}
					aria-label={item.label}
					onclick={item.onclick}
					class={[
						'mobile-press relative flex h-full min-w-0 flex-1 flex-col items-center justify-center gap-0.5 rounded-full px-1 outline-none focus-visible:ring-2 focus-visible:ring-ring/60',
						item.active ? 'text-primary' : 'text-muted-foreground hover:text-foreground'
					]}
				>
					{#if item.active}
						<span
							aria-hidden="true"
							class="mobile-tabbar-active-pill pointer-events-none absolute inset-0 rounded-full bg-primary/14 ring-1 ring-primary/15"
						></span>
					{/if}
					<span class="relative z-10 flex items-center justify-center">
						<Icon
							class="size-[19px] min-[360px]:size-[20px]"
							strokeWidth={item.active ? 2.25 : 1.85}
						/>
					</span>
					<span
						class={[
							'relative z-10 max-w-full truncate text-[length:var(--mobile-tab-label)] leading-none tracking-[-0.01em]',
							item.active ? 'font-semibold' : 'font-medium'
						]}
					>
						{item.label}
					</span>
				</button>
			{/if}
		{/each}
	</nav>
</div>
