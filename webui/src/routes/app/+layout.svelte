<script lang="ts">
	import { onMount, tick, untrack } from 'svelte';
	import { browser } from '$app/environment';
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		ArrowLeft,
		ArrowRight,
		Boxes,
		ChevronLeft,
		Keyboard,
		Languages,
		Layers,
		LayoutDashboard,
		Play,
		MessagesSquare,
		FolderOpen,
		Brain,
		Sparkles,
		Cpu,
		Radio,
		Server,
		Globe,
		Settings2,
		LogOut,
		Wrench,
		SlidersHorizontal,
		Clock,
		ScrollText,
		ShieldCheck,
		Square,
		Activity,
		Archive,
		Bot,
		SquareTerminal,
		Network,
		RotateCw,
		PanelLeft,
		PanelsTopLeft,
		Puzzle,
		UserRound,
		Users
	} from 'lucide-svelte';
	import {
		agentSelection,
		apiBase,
		authStore,
		commandPalette,
		conversationHistory,
		groupsStore,
		rightRailSlot,
		shortcutHelp,
		sidebar,
		titlebarSlot,
		toastStore,
		topBarLeadSlot,
		topBarSlot,
		topBarTitle
	} from '$lib/stores';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { isOverlayOpen, isTypingTarget, matchesShortcut } from '$lib/utils/keys';
	import type { Command } from '$lib/commands';
	import { askConfirm } from '$lib/stores/confirm.svelte';
	import { serverStore } from '$lib/stores/server.svelte';
	import { getErrorMessage } from '$lib/utils/api';
	import { isActiveHref } from '$lib/utils/nav';
	import type { NavGroup } from '$lib/utils/nav';
	import ClassicSidebar from '$lib/components/classic/ClassicSidebar.svelte';
	import StudioSidebar from '$lib/components/studio/StudioSidebar.svelte';
	import BotsSidebar from '$lib/components/bots/BotsSidebar.svelte';
	import CockpitSidebar from '$lib/components/cockpit/CockpitSidebar.svelte';
	import { isAgentMoreRoute } from '$lib/utils/agentNav';
	import FocusRail from '$lib/components/focus/FocusRail.svelte';
	import MobileTabBar from '$lib/components/app/MobileTabBar.svelte';
	import MobileMoreSheet from '$lib/components/app/MobileMoreSheet.svelte';
	import SidebarAccount from '$lib/components/app/SidebarAccount.svelte';
	import DesktopUpdateSidebarCard from '$lib/components/app/DesktopUpdateSidebarCard.svelte';
	import SidebarToggleIcon from '$lib/components/app/SidebarToggleIcon.svelte';
	import MiniRail from '$lib/components/app/MiniRail.svelte';
	import Myaaw from '$lib/components/common/Myaaw.svelte';
	import ConfirmDialog from '$lib/components/common/ConfirmDialog.svelte';
	import ShortcutHelp from '$lib/components/app/ShortcutHelp.svelte';
	import KeyboardHints from '$lib/components/app/KeyboardHints.svelte';
	import CommandPalette from '$lib/components/app/CommandPalette.svelte';
	import CreateGroupDialog from '$lib/components/groups/CreateGroupDialog.svelte';
	import CreateAgentDialog from '$lib/components/onboard/CreateAgentDialog.svelte';
	import { theme, userPrefersMode } from 'mode-watcher';
	import { APPEARANCE, applyAppearance, isAppearanceActive } from '$lib/theme';
	import { isMacDesktopApp } from '$lib/constants/api';
	import { macWindowControlsStyle, preferences } from '$lib/stores/preferences.svelte';
	import { botPreviews } from '$lib/stores/botPreviews.svelte';
	import { unreadChats } from '$lib/stores/unreadChats.svelte';
	import { chatUpdates } from '$lib/stores/conversationEvents.svelte';
	import { chatRuns } from '$lib/stores/chatRuns.svelte';
	import { runCompletion } from '$lib/stores/runCompletion.svelte';
	import { approvalQueue } from '$lib/stores/approvalQueue.svelte';
	import { isAuthenticated } from '$lib/stores/authStatus.svelte';

	interface Props {
		children: import('svelte').Snippet;
	}

	let { children }: Props = $props();
	const { t, locale, changeLocale, availableLocales } = useTranslation();

	// On a phone the same sidebar is a drawer: closed until the header opens it,
	// and always showing the labels, because an icon rail that slides in over the
	// page explains nothing. `compact` is the desktop-only "icons and no labels"
	// state, so a phone ignores a collapse that was chosen on a wide screen.
	const WIDE_MEDIA_QUERY = '(min-width: 768px)';
	let drawerOpen = $state(false);
	let mobileMoreOpen = $state(false);
	let mobileKeyboardOpen = $state(false);
	let drawerDragX = $state(0);
	let drawerDragging = $state(false);
	let drawerTouchStartX = 0;
	let drawerTouchStartY = 0;
	let drawerTouchAxis: 'x' | 'y' | null = null;
	let wide = $state(
		typeof window !== 'undefined' && typeof window.matchMedia === 'function'
			? window.matchMedia(WIDE_MEDIA_QUERY).matches
			: false
	);
	let drawerTransitionSuppressed = $state(false);
	// Classic mode is the chat-first shell of the first LLM apps: no Fleet
	// shortcut and no page groups, just the agent picker and the chat list.
	// Collapsing it keeps the same minimal rail on desktop.
	// Focus mode is the third shell: one agent, its own fixed rail, and no menus.
	// Bots mode is the fourth shell: a direct bot roster in the left sidebar and
	// a Focus-style inspector panel on the right of the chat screen.
	let shellMode = $derived(preferences.value.shellMode);
	let classicMode = $derived(shellMode === 'classic');
	let isTeams = $derived(page.url.pathname === '/app/cockpit/teams');
	let isKanban = $derived(
		page.url.pathname === '/app/cockpit/kanban' ||
			page.url.pathname.startsWith('/app/cockpit/kanban/')
	);
	let isCockpitFullBleed = $derived(isTeams || isKanban);
	let isCockpit = $derived(
		page.url.pathname === '/app/cockpit' || page.url.pathname.startsWith('/app/cockpit/')
	);
	let focusMode = $derived(shellMode === 'focus' && !isCockpit);
	let botsMode = $derived(shellMode === 'bots');
	let showAppNavRail = $derived(shellMode !== 'focus' && preferences.value.showAppNavRail);
	let settingsRailOnly = $derived(
		showAppNavRail && (isActive('/app/settings') || isActive('/app/profile'))
	);
	let compactSidebar = $derived(sidebar.collapsed && wide);
	let activeConversation = $derived(page.params.conversation ?? '');
	let classicSearchInput = $state<HTMLInputElement | null>(null);

	// The header badge says which host this dashboard is driving, so nobody
	// mistakes a remote control plane for the machine in front of them. It can be
	// turned off in Settings; the default is on.
	let showHostBadge = $derived(preferences.value.showHostBadge);
	let connectionHost = $derived.by(() => {
		if (!apiBase.isCustom) return 'localhost';
		try {
			return new URL(apiBase.value).host;
		} catch {
			return apiBase.value;
		}
	});

	// The chat list belongs to the shell, so the chat page's history panel and the
	// classic-mode sidebar share one fetch (see stores/conversationHistory). Only
	// Classic mode fetches eagerly on every route; Bots/Focus/Studio lazy-load
	// when ConversationList actually mounts.
	conversationHistory.init(() => classicMode);

	let summaryLoadedForKey = '';

	// Background turns (cron, heartbeat, sub-agent) and global group updates
	// share a single multiplexed SSE stream (`GET /events`). Initial sidebar
	// previews, unread counts, and in-flight DM runs are hydrated in one batched
	// `GET /bots/summary` request instead of N×3 per-bot calls.
	$effect(() => {
		if (!isAuthenticated.value) {
			chatUpdates.stop();
			summaryLoadedForKey = '';
			return;
		}
		const allAgents = agentSelection.agents;
		const runningNames = allAgents.filter((agent) => agent.running).map((agent) => agent.name);
		chatUpdates.sync(runningNames);

		if (allAgents.length === 0) return;
		const key = allAgents
			.map((agent) => `${agent.name}:${agent.running ? 1 : 0}`)
			.sort()
			.join(',');
		if (key === summaryLoadedForKey) return;
		summaryLoadedForKey = key;

		untrack(() => {
			const rev = unreadChats.revision();
			void agentSelection
				.fetchSummary()
				.then((res) => {
					for (const item of res.bots ?? []) {
						if (item.recent_conversations && item.recent_conversations.length > 0) {
							unreadChats.observe(item.agent, item.recent_conversations, rev);
						}
						botPreviews.seed(
							item.agent,
							{
								conversationId: item.latest_conversation_id ?? '',
								text: item.latest_preview ?? '',
								title: item.latest_title ?? '',
								updatedAt: item.latest_updated_at ?? ''
							},
							false
						);
						chatRuns.restoreFromSummary(item.agent, item.active_runs ?? []);
					}
				})
				.catch(() => {
					// Fallback for older control planes without /bots/summary.
					for (const name of runningNames) void chatRuns.restore(name);
				});
		});
	});

	// A run that ends while another conversation (or menu) is open must not leave a
	// stale title or message count in either sidebar. This lives in the shell because
	// the run outlives its chat page; the title itself comes from a background call
	// after the answer, so a second refresh follows.
	let runningCount = -1;
	let runningAgent = '';
	$effect(() => {
		if (!isAuthenticated.value) return;
		const agent = agentSelection.selected;
		if (!agent) return;
		const running = chatRuns.all().filter((run) => run.agent === agent && run.streaming).length;
		const previous = runningCount;
		const sameAgent = runningAgent === agent;
		runningAgent = agent;
		runningCount = running;
		if (!sameAgent || previous < 0 || running >= previous) return;
		conversationHistory.refresh();
		setTimeout(() => conversationHistory.refresh(), 4000);
	});

	// Reading the run store here is what makes the watcher re-run on a finish; it
	// turns a normal chat that ends into the same unread dot, tone, and browser
	// notification a triggered turn gets.
	$effect(() => {
		runCompletion.watch();
	});

	// An approval can arrive while its chat is on screen — no alert then, the card
	// is right there — and the reader can move on while it is still waiting. Read
	// the open chat here so switching chats re-runs this and rings once, and listen
	// for a hidden tab, where the answer is out of reach even on the right page.
	$effect(() => {
		if (!isAuthenticated.value) return;
		const agent = agentSelection.selected;
		if (!agent) return;
		approvalQueue.syncAlerts(agent);
		const onVisibility = () => {
			if (document.visibilityState === 'hidden') approvalQueue.syncAlerts(agent);
		};
		document.addEventListener('visibilitychange', onVisibility);
		return () => document.removeEventListener('visibilitychange', onVisibility);
	});

	// Focus mode is single-agent: whichever page is open, the chosen agent is the
	// one that answers, so the chat, the panel, and the APIs stay in step.
	$effect(() => {
		if (!focusMode) return;
		const agents = agentSelection.agents;
		const preferred = preferences.value.focusAgent;
		const known = agents.some((agent) => agent.name === preferred);
		const fallback = agents.find((agent) => agent.default)?.name ?? agents[0]?.name ?? '';
		const wanted = known ? preferred : fallback;
		if (wanted && agentSelection.selected !== wanted) agentSelection.select(wanted);
	});

	$effect(() => {
		if (typeof window === 'undefined') return;
		const query = window.matchMedia(WIDE_MEDIA_QUERY);
		let suppressFrame = 0;
		const sync = () => {
			if (wide !== query.matches) {
				drawerTransitionSuppressed = true;
				cancelAnimationFrame(suppressFrame);
				suppressFrame = requestAnimationFrame(() => {
					suppressFrame = requestAnimationFrame(() => {
						drawerTransitionSuppressed = false;
					});
				});
			}
			wide = query.matches;
			if (wide) {
				drawerOpen = false;
				mobileMoreOpen = false;
			}
		};
		sync();
		query.addEventListener('change', sync);
		return () => {
			cancelAnimationFrame(suppressFrame);
			query.removeEventListener('change', sync);
		};
	});

	// Track in-app history depth so Titlebar back/forward buttons stay scoped
	// to this session and accurately reflect whether back or forward is possible.
	function readHistoryIndex(): number | null {
		if (typeof window === 'undefined') return null;
		const state = window.history.state as Record<string, unknown> | null;
		const raw = state?.['sveltekit:history'];
		return typeof raw === 'number' && Number.isFinite(raw) ? raw : null;
	}

	const initialHistoryIndex = readHistoryIndex() ?? 0;
	let navHistoryMin = $state(initialHistoryIndex);
	let navHistoryIndex = $state(initialHistoryIndex);
	let navHistoryMax = $state(initialHistoryIndex);

	const canGoBack = $derived(navHistoryIndex > navHistoryMin);
	const canGoForward = $derived(navHistoryIndex < navHistoryMax);
	const canToggleSidebar = $derived(!focusMode && !(wide && settingsRailOnly));
	const isMacDesktop = $derived(
		isMacDesktopApp() || (browser && document.documentElement.dataset.desktopMacos === '1')
	);
	// On macOS desktop with Titlebar mode active, the Titlebar replaces the
	// floating desktop <header> pill title and hosts TopBarActions on the right.
	const useUnifiedTitlebar = $derived(
		isMacDesktop && wide && macWindowControlsStyle.value === 'titlebar'
	);
	const titlebarSidebarOpen = $derived(
		canToggleSidebar && (wide ? !sidebar.collapsed : drawerOpen)
	);
	// Exact expanded sidebar-frame width (in rem) so Titlebar tabs start flush
	// with the sidebar's right edge while expanded, and slide back next to the
	// titlebar controls when collapsed.
	const titlebarSidebarAligned = $derived(
		wide && !compactSidebar && !focusMode && !settingsRailOnly
	);
	const titlebarSidebarWidth = $derived.by(() => {
		if (!titlebarSidebarAligned) return '0px';
		const railRem = showAppNavRail ? 3 : 0;
		const asideRem = (isCockpit && shellMode !== 'studio') || botsMode || classicMode ? 18 : 15;
		return `${railRem + asideRem}rem`;
	});

	function goBack() {
		if (!canGoBack || typeof window === 'undefined') return;
		window.history.back();
	}

	function goForward() {
		if (!canGoForward || typeof window === 'undefined') return;
		window.history.forward();
	}

	function toggleTitlebarSidebar() {
		if (!canToggleSidebar) return;
		if (wide) sidebar.toggle();
		else drawerOpen = !drawerOpen;
	}

	// A drawer or mobile sheet that stays open hides the page it just navigated to.
	afterNavigate((navigation) => {
		drawerOpen = false;
		mobileMoreOpen = false;
		drawerDragX = 0;
		drawerDragging = false;
		const idx = readHistoryIndex();
		if (navigation.type === 'enter') {
			const enterIdx = idx ?? navHistoryIndex;
			navHistoryMin = enterIdx;
			navHistoryIndex = enterIdx;
			navHistoryMax = enterIdx;
			return;
		}
		if (idx !== null) {
			if (navigation.type === 'popstate') {
				navHistoryIndex = idx;
				if (idx < navHistoryMin) navHistoryMin = idx;
				if (idx > navHistoryMax) navHistoryMax = idx;
			} else if (idx > navHistoryIndex) {
				navHistoryIndex = idx;
				navHistoryMax = idx;
			} else if (idx < navHistoryIndex) {
				navHistoryIndex = idx;
				if (idx < navHistoryMin) navHistoryMin = idx;
			}
			return;
		}
		if (navigation.type === 'popstate' && typeof navigation.delta === 'number') {
			navHistoryIndex = Math.max(
				navHistoryMin,
				Math.min(navHistoryMax, navHistoryIndex + navigation.delta)
			);
		} else if (navigation.from?.url.href !== navigation.to?.url.href) {
			navHistoryIndex += 1;
			navHistoryMax = navHistoryIndex;
		}
	});

	$effect(() => {
		if (typeof window === 'undefined') return;
		const onKey = (event: KeyboardEvent) => {
			if (event.defaultPrevented) return;
			// The main sidebar belongs to the shell, so this works on every page.
			if (matchesShortcut(event, 'mod+backslash')) {
				event.preventDefault();
				if (focusMode || (wide && settingsRailOnly)) return;
				if (wide) sidebar.toggle();
				else drawerOpen = !drawerOpen;
				return;
			}
			if (event.key === 'Escape' && drawerOpen && !isOverlayOpen()) {
				event.preventDefault();
				drawerOpen = false;
				return;
			}
			// The palette is reachable from every page, including while it is open.
			if (matchesShortcut(event, 'mod+k')) {
				event.preventDefault();
				commandPalette.toggle();
				return;
			}
			// In classic mode the chat list lives in the sidebar, so the shortcut has
			// to reach its search box; the chat page handles its own panel otherwise.
			if (matchesShortcut(event, 'mod+shift+s') && classicMode && !settingsRailOnly) {
				event.preventDefault();
				void focusClassicSearch();
				return;
			}
			if (matchesShortcut(event, '?') && !isTypingTarget(event.target) && !isOverlayOpen()) {
				event.preventDefault();
				shortcutHelp.show();
			}
		};
		window.addEventListener('keydown', onKey);
		return () => window.removeEventListener('keydown', onKey);
	});

	const fleet = {
		href: '/app',
		label: 'myaaw.nav.fleet',
		description: 'myaaw.fleet.subtitle',
		icon: Boxes
	};

	const nav: NavGroup[] = [
		{
			label: 'myaaw.nav.group_workspace',
			items: [
				{
					href: '/app/dashboard',
					label: 'myaaw.nav.dashboard',
					description: 'myaaw.home.subtitle',
					icon: LayoutDashboard
				},
				{
					href: '/app/chat',
					label: 'myaaw.nav.chat',
					description: 'myaaw.chat.subtitle',
					icon: MessagesSquare
				},
				{
					href: '/app/context',
					label: 'myaaw.nav.context',
					description: 'myaaw.context.subtitle',
					icon: Brain
				},
				{
					href: '/app/skills',
					label: 'myaaw.nav.skills',
					description: 'myaaw.skills.subtitle',
					icon: Sparkles
				},
				{
					href: '/app/tools',
					label: 'myaaw.nav.tools',
					description: 'myaaw.tools.subtitle',
					icon: Wrench
				},
				{
					href: '/app/schedule',
					label: 'myaaw.nav.schedule',
					description: 'myaaw.schedule.subtitle',
					icon: Clock
				},
				{
					href: '/app/contacts',
					label: 'myaaw.nav.contacts',
					description: 'myaaw.contacts.subtitle',
					icon: Bot
				},
				{
					href: '/app/cockpit',
					label: 'myaaw.cockpit.title',
					description: 'myaaw.cockpit.subtitle',
					icon: Network
				},
				{
					href: '/app/artifacts',
					label: 'myaaw.nav.artifacts',
					description: 'myaaw.artifacts.subtitle',
					icon: Layers
				},
				{
					href: '/app/files',
					label: 'myaaw.nav.files',
					description: 'myaaw.files.subtitle',
					icon: FolderOpen
				},
				{
					href: '/app/terminal',
					label: 'myaaw.nav.terminal',
					description: 'myaaw.terminal.subtitle',
					icon: SquareTerminal
				}
			]
		},
		{
			label: 'myaaw.nav.group_configure',
			collapsible: true,
			defaultOpen: false,
			items: [
				{
					href: '/app/providers',
					label: 'myaaw.nav.providers',
					description: 'myaaw.providers.subtitle',
					icon: Cpu
				},
				{
					href: '/app/channels',
					label: 'myaaw.nav.channels',
					description: 'myaaw.channels.subtitle',
					icon: Radio
				},
				{
					href: '/app/config',
					label: 'myaaw.nav.config',
					description: 'myaaw.config.subtitle',
					icon: SlidersHorizontal
				}
			]
		},
		{
			label: 'myaaw.nav.group_operations',
			collapsible: true,
			defaultOpen: false,
			items: [
				{
					href: '/app/server',
					label: 'myaaw.nav.server',
					description: 'myaaw.server.subtitle',
					icon: Server
				},
				{
					href: '/app/logs',
					label: 'myaaw.nav.logs',
					description: 'myaaw.logs.subtitle',
					icon: ScrollText
				},
				{
					href: '/app/backups',
					label: 'myaaw.nav.backups',
					description: 'myaaw.backups.subtitle',
					icon: Archive
				},
				{
					href: '/app/approvals',
					label: 'myaaw.nav.approvals',
					description: 'myaaw.approvals.subtitle',
					icon: ShieldCheck
				},
				{
					href: '/app/observability',
					label: 'myaaw.nav.observability',
					description: 'myaaw.observability.subtitle',
					icon: Activity
				}
			]
		}
	];

	const flatNav = nav.flatMap((group) => group.items);

	// Routes that have a title in the top bar but no sidebar entry. Profile and
	// settings are reachable from the account menu instead of the agent-scoped
	// navigation.
	const hiddenNav: Array<{
		href: string;
		label: string;
		description: string;
		icon: Command['icon'];
		aliases?: string[];
	}> = [
		{
			href: '/app/cockpit/agents',
			label: 'myaaw.cockpit.main_agents',
			description: 'myaaw.cockpit.main_agents_subtitle',
			icon: Bot,
			aliases: ['cockpit', 'main agents', 'agen utama', 'agents', 'leads', 'pimpinan']
		},
		{
			href: '/app/cockpit/teams',
			label: 'myaaw.nav.teams',
			description: 'myaaw.teams.subtitle',
			icon: Network,
			aliases: ['cockpit', 'teams', 'team', 'tim', 'delegation']
		},
		{
			href: '/app/cockpit/kanban',
			label: 'myaaw.cockpit.kanban',
			description: 'myaaw.cockpit.kanban_subtitle',
			icon: PanelsTopLeft,
			aliases: ['cockpit', 'kanban', 'board', 'papan', 'project', 'proyek', 'tasks', 'tugas']
		},
		{
			href: '/app/plugins',
			label: 'myaaw.plugins.title',
			description: 'myaaw.plugins.subtitle',
			icon: Puzzle
		},
		{
			href: '/app/new',
			label: 'myaaw.onboard.title',
			description: 'myaaw.onboard.subtitle',
			icon: Sparkles
		},
		{
			href: '/app/profile',
			label: 'myaaw.nav.profile',
			description: 'myaaw.profile.subtitle',
			icon: UserRound
		},
		{
			href: '/app/profile?logins=1',
			label: 'myaaw.security.title',
			description: 'myaaw.security.subtitle',
			icon: ShieldCheck,
			aliases: [
				'security',
				'keamanan',
				'login',
				'logins',
				'sessions',
				'sesi',
				'devices',
				'perangkat'
			]
		},
		{
			href: '/app/settings',
			label: 'myaaw.nav.settings',
			description: 'myaaw.settings.subtitle',
			icon: Settings2
		}
	];

	onMount(() => {
		document.documentElement.dataset.appShell = '1';
		void agentSelection.load();
		if (isAuthenticated.value) void groupsStore.load();
		return () => {
			delete document.documentElement.dataset.appShell;
		};
	});

	// The palette lists each agent's start/stop/restart and existing groups, so
	// refresh states as it opens instead of trusting a possibly stale list.
	$effect(() => {
		if (commandPalette.open) {
			untrack(() => {
				void agentSelection.load(true);
				if (isAuthenticated.value) void groupsStore.load(true);
			});
		}
	});

	// Everything the palette can reach: every destination of the shell, every
	// agent, and the actions that have no page of their own.
	let commands = $derived.by<Command[]>(() => {
		const list: Command[] = [];
		const navigate = (
			href: string,
			labelKey: string,
			descriptionKey: string,
			icon: Command['icon'],
			aliases?: string[]
		) => {
			list.push({
				id: `nav:${href}`,
				labelKey,
				descriptionKey,
				aliases,
				icon,
				group: 'navigate',
				href
			});
		};

		navigate(fleet.href, fleet.label, fleet.description, fleet.icon);
		for (const group of nav) {
			for (const item of group.items) {
				navigate(item.href, item.label, item.description, item.icon);
			}
		}
		for (const item of hiddenNav) {
			navigate(item.href, item.label, item.description, item.icon, item.aliases);
		}

		list.push({
			id: 'action:create-group',
			labelKey: 'myaaw.command.create_group',
			aliases: ['group', 'grup', 'create group', 'buat grup', 'multi-agent', 'chat'],
			group: 'action',
			icon: Users,
			run: () => groupsStore.openCreateDialog()
		});

		for (const grp of groupsStore.groups) {
			list.push({
				id: `group:${grp.id}`,
				labelKey: 'myaaw.command.open_group',
				params: { name: grp.name },
				aliases: ['group', 'grup', grp.name, ...grp.members.map((m) => m.name)],
				group: 'navigate',
				icon: Users,
				href: `/app/groups/${encodeURIComponent(grp.id)}`,
				current:
					page.url.pathname === `/app/groups/${grp.id}` ||
					page.url.pathname === `/app/groups/${encodeURIComponent(grp.id)}`
			});
		}

		for (const agent of agentSelection.agents) {
			list.push({
				id: `agent:${agent.name}`,
				labelKey: 'myaaw.command.switch_to',
				params: { name: agent.name },
				aliases: ['agent', 'agen', agent.name],
				group: 'agent',
				icon: Bot,
				current: agent.name === agentSelection.selected,
				run: () => selectAgent(agent.name)
			});
			// Only the actions that make sense for the current daemon state.
			if (agent.running) {
				list.push({
					id: `agent-restart:${agent.name}`,
					labelKey: 'myaaw.command.restart_agent',
					params: { name: agent.name },
					aliases: ['restart', agent.name],
					group: 'agent',
					icon: RotateCw,
					run: () => runAgentAction('restart', agent.name)
				});
				list.push({
					id: `agent-stop:${agent.name}`,
					labelKey: 'myaaw.command.stop_agent',
					params: { name: agent.name },
					aliases: ['stop', 'hentikan', agent.name],
					group: 'agent',
					icon: Square,
					run: () => runAgentAction('stop', agent.name)
				});
			} else {
				list.push({
					id: `agent-start:${agent.name}`,
					labelKey: 'myaaw.command.start_agent',
					params: { name: agent.name },
					aliases: ['start', 'jalankan', agent.name],
					group: 'agent',
					icon: Play,
					run: () => runAgentAction('start', agent.name)
				});
			}
		}

		// Each shell mode gets its own command so the palette can jump straight to
		// any layout without cycling through the others.
		const shellEntries = [
			{
				id: 'bots' as const,
				labelKey: 'myaaw.settings.mode_bots',
				aliases: ['mode', 'layout', 'shell', 'tampilan', 'bots', 'bot', 'lounge']
			},
			{
				id: 'studio' as const,
				labelKey: 'myaaw.settings.mode_studio',
				aliases: ['mode', 'layout', 'shell', 'tampilan', 'sidebar', 'studio', 'fleet']
			},
			{
				id: 'focus' as const,
				labelKey: 'myaaw.settings.mode_focus',
				aliases: ['mode', 'layout', 'shell', 'tampilan', 'focus', 'fokus', 'minimal']
			},
			{
				id: 'classic' as const,
				labelKey: 'myaaw.settings.mode_classic',
				aliases: ['mode', 'layout', 'shell', 'tampilan', 'sidebar', 'classic', 'klasik']
			}
		];
		for (const shell of shellEntries) {
			list.push({
				id: `action:shell-mode:${shell.id}`,
				labelKey: 'myaaw.command.shell_mode',
				params: { mode: t(shell.labelKey) },
				aliases: shell.aliases,
				group: 'appearance',
				icon: PanelLeft,
				current: preferences.value.shellMode === shell.id,
				run: () => {
					const focusAgent =
						preferences.value.focusAgent ||
						agentSelection.current?.name ||
						agentSelection.selected ||
						'';
					preferences.update({ shellMode: shell.id, focusAgent });
				}
			});
		}
		for (const option of APPEARANCE) {
			list.push({
				id: `action:theme:${option.id}`,
				labelKey: option.labelKey,
				aliases: ['theme', 'tema', ...option.aliases],
				group: 'appearance',
				icon: option.icon,
				current: isAppearanceActive(option, userPrefersMode.current, theme.current),
				run: () => applyAppearance(option)
			});
		}
		for (const item of availableLocales) {
			list.push({
				id: `action:locale:${item.code}`,
				name: item.nativeName,
				aliases:
					item.code === 'id'
						? ['language', 'bahasa', 'indonesia', 'indonesian', 'id']
						: ['language', 'bahasa', 'english', 'inggris', 'en'],
				group: 'language',
				icon: Languages,
				current: locale.value === item.code,
				run: () => changeLocale(item.code)
			});
		}

		list.push({
			id: 'action:shortcuts',
			labelKey: 'myaaw.shortcuts.title',
			aliases: ['keyboard', 'papan tombol', 'shortcut'],
			group: 'action',
			icon: Keyboard,
			run: () => shortcutHelp.show()
		});
		list.push({
			id: 'action:logout',
			labelKey: 'common.logout',
			aliases: ['sign out', 'keluar'],
			group: 'action',
			icon: LogOut,
			destructive: true,
			run: async () => {
				const confirmed = await askConfirm({
					message: t('myaaw.command.logout_confirm'),
					variant: 'destructive'
				});
				if (confirmed) await logout();
			}
		});

		return list;
	});

	function isActive(href: string) {
		return isActiveHref(page.url.pathname, href);
	}

	let rootEntry = $derived.by(() => {
		if (classicMode) {
			return {
				href: '/app',
				label: 'myaaw.home.classic_title',
				description: 'myaaw.home.classic_subtitle',
				icon: Boxes
			};
		}
		if (focusMode) {
			return {
				href: '/app',
				label: 'myaaw.home.focus_title',
				description: 'myaaw.home.focus_subtitle',
				icon: Boxes
			};
		}
		if (botsMode) {
			return {
				href: '/app',
				label: 'myaaw.home.bots_title',
				description: 'myaaw.home.bots_subtitle',
				icon: Boxes
			};
		}
		return fleet;
	});

	let current = $derived(
		isActive(fleet.href)
			? rootEntry
			: (hiddenNav.find((item) => isActive(item.href)) ??
					flatNav.find((item) => isActive(item.href)) ??
					flatNav[0])
	);
	let isChat = $derived(
		page.url.pathname === '/app/chat' ||
			page.url.pathname.startsWith('/app/chat/') ||
			page.url.pathname === '/app/cockpit/chat' ||
			page.url.pathname.startsWith('/app/cockpit/chat/')
	);
	let isGroupChat = $derived(page.url.pathname.startsWith('/app/groups/'));
	let floatingChatHeader = $derived(
		!focusMode && (isChat || isGroupChat) && !topBarTitle.desktopHidden
	);
	let activeGroup = $derived(
		isGroupChat ? groupsStore.groups.find((group) => group.id === page.params.id) : undefined
	);
	// The bot menu opens these pages for a specific agent. Their sidebar switches
	// the current agent in place, while the chat roster opens conversations.
	let isBotsUtility = $derived(
		botsMode &&
			(isAgentMoreRoute(page.url.pathname) ||
				isActive('/app/artifacts') ||
				isActive('/app/context') ||
				isActive('/app/schedule') ||
				isActive('/app/plugins') ||
				(isActive('/app/new') && Boolean(page.url.searchParams.get('agent')?.trim())))
	);

	const BOTS_UTILITY_RETURN_KEY = 'myaaw.botsUtilityReturn';
	let botsUtilityReturn = $state<{ href: string; from: 'cockpit' | 'bots' }>({
		href: '/app',
		from: 'bots'
	});

	$effect(() => {
		const pathname = page.url.pathname;
		const search = page.url.search;
		let next: { href: string; from: 'cockpit' | 'bots' } | null = null;
		if (pathname === '/app/cockpit' || pathname.startsWith('/app/cockpit/')) {
			next = { href: `${pathname}${search}`, from: 'cockpit' };
		} else if (
			pathname === '/app' ||
			pathname === '/app/chat' ||
			pathname.startsWith('/app/chat/') ||
			pathname.startsWith('/app/groups/')
		) {
			next = { href: `${pathname}${search}`, from: 'bots' };
		}
		if (!next) return;
		untrack(() => {
			if (botsUtilityReturn.href !== next.href || botsUtilityReturn.from !== next.from) {
				botsUtilityReturn = next;
			}
			try {
				sessionStorage.setItem(BOTS_UTILITY_RETURN_KEY, JSON.stringify(next));
			} catch {
				// Ignore storage quota or private-mode restrictions.
			}
		});
	});

	onMount(() => {
		try {
			const raw = sessionStorage.getItem(BOTS_UTILITY_RETURN_KEY);
			if (!raw) return;
			const parsed = JSON.parse(raw) as { href?: unknown; from?: unknown };
			if (
				typeof parsed.href === 'string' &&
				parsed.href.startsWith('/app') &&
				(parsed.from === 'cockpit' || parsed.from === 'bots')
			) {
				// Only restore if the current route did not already record a fresher origin.
				if (isBotsUtility) {
					botsUtilityReturn = { href: parsed.href, from: parsed.from };
				}
			}
		} catch {
			// Ignore malformed storage entries.
		}
	});

	$effect(() => {
		if (!isBotsUtility) return;
		const requested = page.url.searchParams.get('agent');
		if (requested && agentSelection.agents.some((bot) => bot.name === requested)) {
			untrack(() => {
				if (agentSelection.selected !== requested) agentSelection.select(requested);
			});
		}
	});
	// Split list + detail pages run their second sidebar's vertical divider all
	// the way through the top bar on desktop, so the header floats transparently
	// across both columns instead of capping the sidebar below a horizontal bar.
	let hasSplitSidebar = $derived(
		page.url.pathname.startsWith('/app/context') ||
			page.url.pathname.startsWith('/app/skills') ||
			page.url.pathname.startsWith('/app/files') ||
			page.url.pathname.startsWith('/app/logs') ||
			page.url.pathname.startsWith('/app/settings')
	);
	// Pages with a split list + editor layout manage their own scrolling, so the
	// shell gives them the full height of the viewport instead of scrolling.
	let isFullHeight = $derived(
		isChat ||
			isGroupChat ||
			hasSplitSidebar ||
			page.url.pathname.startsWith('/app/cockpit/teams') ||
			page.url.pathname.startsWith('/app/cockpit/kanban') ||
			page.url.pathname.startsWith('/app/dashboard') ||
			page.url.pathname.startsWith('/app/terminal') ||
			page.url.pathname.startsWith('/app/observability')
	);
	let floatingPageHeader = $derived(!isCockpitFullBleed && !isFullHeight);
	let pillHeader = $derived(
		!isCockpitFullBleed &&
			!(focusMode && isChat) &&
			(!(isChat || isGroupChat) || floatingChatHeader)
	);

	// Mobile back button appears on pushed/detail routes (active chat rooms,
	// group chats, Settings, Kanban project detail, and Bots utility sub-pages).
	let isSettings = $derived(isActive('/app/settings'));
	let isKanbanProjectDetail = $derived(
		page.url.pathname.startsWith('/app/cockpit/kanban/') &&
			page.url.pathname !== '/app/cockpit/kanban/'
	);
	let isBotsTopTab = $derived(
		botsMode && (isActive('/app/artifacts') || isActive('/app/schedule'))
	);
	let showMobileBack = $derived(
		Boolean(topBarTitle.mobileBack) ||
			isSettings ||
			(!focusMode &&
				(isChat || isGroupChat || (isBotsUtility && !isBotsTopTab) || isKanbanProjectDetail))
	);
	let mobileBackHref = $derived.by(() => {
		if (isKanbanProjectDetail) return '/app/cockpit/kanban';
		if (isBotsUtility) return botsUtilityReturn.href || '/app';
		if (page.url.pathname.startsWith('/app/cockpit/chat')) return '/app/cockpit/agents';
		return '/app';
	});

	// Hide the mobile bottom tab bar inside dedicated pushed views (Settings,
	// active chat rooms outside Focus mode) and while drawers/sheets are open.
	let mobileTabBarHidden = $derived(
		drawerOpen || mobileMoreOpen || isSettings || (!focusMode && (isChat || isGroupChat))
	);
	let mobileTabBarReservesSpace = $derived(!mobileTabBarHidden && !mobileKeyboardOpen);

	function handleMobileBack() {
		if (topBarTitle.mobileBack) {
			topBarTitle.mobileBack();
			return;
		}
		if (isBotsUtility || isKanbanProjectDetail) {
			void goto(mobileBackHref);
			return;
		}
		if (canGoBack) {
			goBack();
			return;
		}
		void goto(mobileBackHref);
	}

	function onDrawerTouchStart(event: TouchEvent) {
		if (wide || !drawerOpen || event.touches.length !== 1) return;
		const touch = event.touches[0];
		drawerTouchStartX = touch.clientX;
		drawerTouchStartY = touch.clientY;
		drawerTouchAxis = null;
		drawerDragX = 0;
	}

	function onDrawerTouchMove(event: TouchEvent) {
		if (wide || !drawerOpen || event.touches.length !== 1) return;
		const touch = event.touches[0];
		const dx = touch.clientX - drawerTouchStartX;
		const dy = touch.clientY - drawerTouchStartY;
		if (!drawerTouchAxis) {
			if (Math.abs(dx) < 10 && Math.abs(dy) < 10) return;
			drawerTouchAxis = Math.abs(dx) > Math.abs(dy) ? 'x' : 'y';
		}
		if (drawerTouchAxis !== 'x') return;
		if (dx < 0) {
			drawerDragging = true;
			drawerDragX = dx;
		}
	}

	function onDrawerTouchEnd() {
		if (!drawerDragging) {
			drawerTouchAxis = null;
			return;
		}
		const shouldClose = drawerDragX < -72;
		drawerDragging = false;
		drawerTouchAxis = null;
		drawerDragX = 0;
		if (shouldClose) drawerOpen = false;
	}

	function drawerSwipe(node: HTMLElement) {
		node.addEventListener('touchstart', onDrawerTouchStart, { passive: true });
		node.addEventListener('touchmove', onDrawerTouchMove, { passive: true });
		node.addEventListener('touchend', onDrawerTouchEnd, { passive: true });
		node.addEventListener('touchcancel', onDrawerTouchEnd, { passive: true });
		return {
			destroy() {
				node.removeEventListener('touchstart', onDrawerTouchStart);
				node.removeEventListener('touchmove', onDrawerTouchMove);
				node.removeEventListener('touchend', onDrawerTouchEnd);
				node.removeEventListener('touchcancel', onDrawerTouchEnd);
			}
		};
	}

	/** Opens the chat list (from the rail if needed) and focuses its search box. */
	async function focusClassicSearch() {
		if (!classicMode) return;
		if (sidebar.collapsed) sidebar.toggle();
		await tick();
		classicSearchInput?.focus();
		classicSearchInput?.select();
	}

	/** Starts, stops or restarts one agent from any page, badge flipped first. */
	async function runAgentAction(kind: 'start' | 'stop' | 'restart', name: string) {
		const running = kind !== 'stop';
		agentSelection.setRunning(name, running);
		try {
			if (kind === 'start') await serverStore.start(name);
			else if (kind === 'stop') await serverStore.stop(name);
			else await serverStore.restart(name);
			toastStore.success(
				t(
					kind === 'start'
						? 'myaaw.server.start_done'
						: kind === 'stop'
							? 'myaaw.server.stop_done'
							: 'myaaw.server.restart_done'
				)
			);
		} catch (err) {
			toastStore.error(getErrorMessage(err));
		} finally {
			await agentSelection.load(true);
		}
	}

	async function logout() {
		groupsStore.reset();
		await authStore.logout();
		await goto('/login');
	}

	function selectAgent(name: string) {
		if (isBotsUtility) {
			const url = new URL(page.url);
			url.searchParams.set('agent', name);
			void goto(url, { replaceState: true, noScroll: true, keepFocus: true });
			return;
		}
		agentSelection.select(name);
		// The fleet overview is not agent-scoped, so picking an agent there
		// moves to that agent's dashboard.
		if (page.url.pathname === '/app') {
			void goto('/app/dashboard');
		}
	}

	let desktopTitlebarLead = $derived.by(() => {
		if (isGroupChat) {
			return activeGroup?.name || 'Myaaw';
		}
		if (isChat) {
			return agentSelection.current?.name || agentSelection.selected || 'Myaaw';
		}
		return 'Myaaw';
	});

	let desktopTitlebarContext = $derived.by(() => {
		if (isGroupChat) {
			return activeGroup
				? t('myaaw.groups.members_count', { count: activeGroup.members.length })
				: '';
		}
		if (isChat) {
			const dmTitle = activeConversation
				? topBarTitle.chatTitle(`dm:${activeConversation}`)
				: topBarTitle.value;
			if (dmTitle && dmTitle !== desktopTitlebarLead) return dmTitle;
			return '';
		}
		return topBarTitle.value || t(current.label);
	});
</script>

<div data-desktop-shell class="flex h-dvh flex-col overflow-hidden bg-background page-clear">
	<div
		data-desktop-traffic-dock
		aria-hidden="true"
		class="pointer-events-none fixed top-0 left-0 z-[45] hidden h-7 w-[68px] rounded-br-xl border-r border-b border-border/70 bg-card/95 shadow-[0_1px_2px_rgba(0,0,0,0.12)] backdrop-blur-md terminal:rounded-none"
	></div>
	{#snippet titlebarControls(pinned: boolean)}
		<div
			data-desktop-titlebar-controls
			data-no-drag
			class={['flex shrink-0 items-center gap-0.5', pinned && 'absolute top-1/2 -translate-y-1/2']}
		>
			<button
				type="button"
				data-titlebar-sidebar-toggle
				data-sidebar-open={titlebarSidebarOpen ? 'true' : 'false'}
				disabled={!canToggleSidebar}
				aria-pressed={canToggleSidebar ? titlebarSidebarOpen : undefined}
				aria-keyshortcuts="Control+\ Meta+\"
				title={wide
					? sidebar.collapsed
						? t('myaaw.sidebar.expand')
						: t('myaaw.sidebar.collapse')
					: drawerOpen
						? t('myaaw.sidebar.close')
						: t('myaaw.sidebar.open')}
				aria-label={wide
					? sidebar.collapsed
						? t('myaaw.sidebar.expand')
						: t('myaaw.sidebar.collapse')
					: drawerOpen
						? t('myaaw.sidebar.close')
						: t('myaaw.sidebar.open')}
				onclick={toggleTitlebarSidebar}
				class={[
					'flex h-6 w-7 items-center justify-center rounded-md transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring/60 disabled:pointer-events-none disabled:opacity-35',
					titlebarSidebarOpen
						? 'text-foreground/85 hover:bg-muted/80 hover:text-foreground'
						: 'text-muted-foreground hover:bg-muted/80 hover:text-foreground'
				]}
			>
				<SidebarToggleIcon open={titlebarSidebarOpen} class="h-4 w-4" />
			</button>
			<button
				type="button"
				data-titlebar-nav-back
				disabled={!canGoBack}
				title={t('myaaw.nav.back')}
				aria-label={t('myaaw.nav.back')}
				onclick={goBack}
				class="flex h-6 w-7 items-center justify-center rounded-md text-muted-foreground transition-colors outline-none hover:bg-muted/80 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/60 disabled:pointer-events-none disabled:opacity-35"
			>
				<ArrowLeft class="h-4 w-4" />
			</button>
			<button
				type="button"
				data-titlebar-nav-forward
				disabled={!canGoForward}
				title={t('myaaw.nav.forward')}
				aria-label={t('myaaw.nav.forward')}
				onclick={goForward}
				class="flex h-6 w-7 items-center justify-center rounded-md text-muted-foreground transition-colors outline-none hover:bg-muted/80 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/60 disabled:pointer-events-none disabled:opacity-35"
			>
				<ArrowRight class="h-4 w-4" />
			</button>
		</div>
	{/snippet}
	<div
		data-desktop-titlebar
		data-has-tabs={titlebarSlot.current ? 'true' : undefined}
		data-sidebar-aligned={titlebarSlot.current && titlebarSidebarAligned ? 'true' : undefined}
		style:--titlebar-sidebar-w={titlebarSlot.current ? titlebarSidebarWidth : undefined}
		class={[
			'relative hidden h-8 shrink-0 items-center select-none',
			titlebarSlot.current ? 'justify-start' : ''
		]}
	>
		{#if titlebarSlot.current}
			<div
				data-desktop-titlebar-lead
				class="flex h-full shrink-0 items-center transition-[width] duration-200"
			>
				{@render titlebarControls(false)}
				{#if !titlebarSidebarAligned}
					<span class="ml-1.5 h-3.5 w-px shrink-0 bg-border/60" aria-hidden="true"></span>
				{/if}
			</div>
			<div data-desktop-titlebar-tabs class="flex h-full min-w-0 flex-1 items-center">
				{@render titlebarSlot.current.content()}
			</div>
		{:else}
			<div data-desktop-titlebar-left class="flex h-full items-center justify-self-start">
				{@render titlebarControls(false)}
			</div>
			<div
				data-desktop-titlebar-center
				class="pointer-events-none flex min-w-0 items-center justify-self-center gap-1.5 px-2 text-[11px] font-medium tracking-tight text-muted-foreground/75"
			>
				<span class="max-w-48 shrink-0 truncate font-semibold text-foreground/75"
					>{desktopTitlebarLead}</span
				>
				{#if desktopTitlebarContext}
					<span class="shrink-0 text-muted-foreground/45" aria-hidden="true">·</span>
					<span class="truncate">{desktopTitlebarContext}</span>
				{/if}
			</div>
			<div
				data-desktop-titlebar-actions
				data-no-drag
				class="flex h-full shrink-0 items-center justify-self-end gap-1"
			>
				{#if useUnifiedTitlebar}
					{#if showHostBadge}
						<a
							href="/app/settings"
							class="inline-flex h-6 max-w-36 items-center gap-1 rounded-md bg-muted/50 px-2 text-[11px] font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
							title={apiBase.isCustom
								? t('myaaw.settings.connection_remote', { url: apiBase.value })
								: t('myaaw.settings.connection_local')}
							aria-label={apiBase.isCustom
								? t('myaaw.settings.connection_remote', { url: apiBase.value })
								: t('myaaw.settings.connection_local')}
						>
							{#if apiBase.isCustom}
								<Globe class="size-3 shrink-0" />
							{:else}
								<Server class="size-3 shrink-0" />
							{/if}
							<span class="truncate">{connectionHost}</span>
						</a>
					{/if}
					{#if topBarSlot.current}
						{@render topBarSlot.current.content()}
					{/if}
				{/if}
			</div>
		{/if}
	</div>
	<div data-desktop-workspace class="relative flex min-h-0 min-w-0 flex-1">
		{#if !focusMode && drawerOpen}
			<button
				type="button"
				class="fixed inset-0 z-40 bg-black/45 backdrop-blur-[2px] md:hidden"
				aria-label={t('myaaw.sidebar.close')}
				onclick={() => (drawerOpen = false)}
			></button>
		{/if}
		<div
			data-desktop-sidebar-frame
			inert={!wide && !drawerOpen}
			use:drawerSwipe
			style:transform={!wide && drawerOpen && drawerDragX < 0
				? `translate3d(${drawerDragX}px, 0, 0)`
				: undefined}
			class={[
				'fixed inset-y-0 left-0 z-50 shrink-0 overflow-hidden rounded-r-3xl border-r border-border/75 bg-card pt-[var(--safe-top)] pb-[var(--safe-bottom)] shadow-2xl frost-drawer terminal:rounded-none md:relative md:z-40 md:flex md:w-auto md:translate-x-0 md:overflow-visible md:rounded-none md:border-r-0 md:pt-0 md:pb-0 md:shadow-none md:transition-none',
				drawerTransitionSuppressed || drawerDragging
					? 'transition-none'
					: 'transition-[translate,transform,visibility] duration-220 ease-out',
				settingsRailOnly ? 'w-auto' : 'w-[86vw] max-w-[22rem] sm:w-88 sm:max-w-[85vw]',
				focusMode ? 'hidden' : 'flex',
				drawerOpen ? 'visible translate-x-0' : 'invisible -translate-x-full md:visible'
			]}
		>
			{#if showAppNavRail}
				<MiniRail {shellMode} />
			{/if}
			{#if focusMode}
				<FocusRail />
			{:else if !settingsRailOnly}
				<aside
					data-desktop-sidebar
					data-compact={compactSidebar ? 'true' : undefined}
					class={[
						'relative flex min-w-0 flex-1 flex-col md:flex-none md:border-r md:transition-[width] md:duration-200',
						compactSidebar
							? 'md:w-14'
							: (isCockpit && shellMode !== 'studio') || botsMode || classicMode
								? 'md:w-72'
								: 'md:w-60'
					]}
				>
					<!-- Each shell owns its sidebar; the drawer frame above stays shared. -->
					{#if isCockpit}
						<CockpitSidebar
							compact={compactSidebar}
							showExit={!showAppNavRail}
							{isTeams}
							{isKanban}
							onClose={() => (drawerOpen = false)}
						/>
					{:else if classicMode}
						<ClassicSidebar
							compact={compactSidebar}
							activeId={activeConversation}
							bind:searchInput={classicSearchInput}
							onClose={() => (drawerOpen = false)}
						/>
					{:else if botsMode}
						<BotsSidebar
							compact={compactSidebar}
							{showAppNavRail}
							onSelectAgent={isBotsUtility ? selectAgent : undefined}
							returnTarget={isBotsUtility ? botsUtilityReturn : undefined}
							onClose={() => (drawerOpen = false)}
						/>
					{:else}
						<StudioSidebar
							compact={compactSidebar}
							{fleet}
							groups={nav}
							onClose={() => (drawerOpen = false)}
						/>
					{/if}
					{#if !showAppNavRail}
						<DesktopUpdateSidebarCard compact={compactSidebar} />
					{/if}
					<!-- Without the app rail (always the case in focus mode), Cockpit and
				     Bots utility pages replace the account footer with their return button. -->
					{#if !showAppNavRail && !isCockpit && !isBotsUtility}
						<SidebarAccount compact={compactSidebar} />
					{/if}
				</aside>
			{/if}
		</div>

		<div
			data-desktop-main
			data-unified-titlebar={useUnifiedTitlebar ? 'true' : undefined}
			class="relative flex min-h-0 min-w-0 flex-1 flex-col"
		>
			{#if isCockpitFullBleed}
				{#if isKanbanProjectDetail}
					<button
						type="button"
						data-mobile-back
						class="mobile-glass-control mobile-press absolute top-[calc(var(--safe-top)+(var(--mobile-header-h)-2.5rem)/2)] left-3 z-40 grid size-10 place-items-center rounded-full text-foreground transition-colors focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none md:hidden"
						onclick={handleMobileBack}
						title={t('myaaw.nav.back')}
						aria-label={t('myaaw.nav.back')}
					>
						<ChevronLeft class="size-5 -translate-x-px shrink-0" strokeWidth={2.25} />
					</button>
				{:else}
					<button
						type="button"
						class="mobile-glass-control mobile-press absolute top-[calc(var(--safe-top)+(var(--mobile-header-h)-2.5rem)/2)] left-3 z-40 grid size-10 place-items-center rounded-full transition-colors focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none md:hidden"
						onclick={() => (drawerOpen = true)}
						title={t('myaaw.sidebar.open')}
						aria-label={t('myaaw.sidebar.open')}
						aria-keyshortcuts="Control+\\ Meta+\\"
					>
						<Myaaw mood="attentif" size={26} eager color={agentSelection.color} />
					</button>
				{/if}
			{/if}
			{#if !useUnifiedTitlebar}
				<header
					data-desktop-header
					class:hidden={isCockpitFullBleed}
					class={focusMode && isChat
						? 'pointer-events-none absolute inset-x-0 top-0 z-40 h-[calc(3.5rem+var(--safe-top))] pt-[var(--safe-top)] md:h-14 md:pt-0 lg:z-60'
						: floatingChatHeader || floatingPageHeader
							? 'mobile-top-chrome pointer-events-none absolute inset-x-0 top-0 z-30 h-[calc(var(--mobile-header-h)+var(--safe-top))] pt-[var(--safe-top)] md:h-16 md:pt-0'
							: isChat || isGroupChat
								? 'mobile-top-chrome pointer-events-none absolute inset-x-0 top-0 z-30 h-[calc(var(--mobile-header-h)+var(--safe-top))] pt-[var(--safe-top)] md:h-14 md:pt-0'
								: hasSplitSidebar
									? 'mobile-top-chrome pointer-events-none absolute inset-x-0 top-0 z-30 h-[calc(var(--mobile-header-h)+var(--safe-top))] pt-[var(--safe-top)] md:pointer-events-auto md:relative md:h-16 md:shrink-0 md:pt-0 lg:pointer-events-none lg:absolute lg:inset-x-0 lg:top-0'
									: 'mobile-top-chrome pointer-events-none absolute inset-x-0 top-0 z-30 h-[calc(var(--mobile-header-h)+var(--safe-top))] pt-[var(--safe-top)] md:pointer-events-auto md:relative md:h-16 md:shrink-0 md:pt-0'}
				>
					<div
						class={[
							'relative flex h-full items-center gap-2 px-3 sm:gap-2.5 sm:px-4',
							isChat || isGroupChat
								? 'md:pr-16 md:pl-4'
								: hasSplitSidebar
									? 'lg:pr-6 lg:pl-4'
									: 'lg:px-6'
						]}
					>
						<!-- Mobile floating left circle: uniform Back chevron on pushed/detail
				     views (Chat, Settings, Kanban detail), or Mascot drawer button on
				     top-level views. Hidden from md up where the desktop sidebar stays on screen. -->
						{#if showMobileBack}
							<button
								type="button"
								data-mobile-back
								class="mobile-glass-control mobile-press pointer-events-auto grid size-10 shrink-0 place-items-center rounded-full text-foreground transition-colors focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none md:hidden"
								onclick={handleMobileBack}
								title={t('myaaw.nav.back')}
								aria-label={t('myaaw.nav.back')}
							>
								<ChevronLeft class="size-5 -translate-x-px" strokeWidth={2.25} />
							</button>
						{:else if focusMode}
							{#if !isChat}
								<div
									class="mobile-glass-control pointer-events-auto grid size-10 shrink-0 place-items-center rounded-full md:hidden"
								>
									<Myaaw mood="attentif" size={26} eager color={agentSelection.color} />
								</div>
							{/if}
						{:else}
							<button
								type="button"
								class="mobile-glass-control mobile-press pointer-events-auto grid size-10 shrink-0 place-items-center rounded-full transition-colors focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none md:hidden"
								onclick={() => (drawerOpen = true)}
								title={t('myaaw.sidebar.open')}
								aria-label={t('myaaw.sidebar.open')}
								aria-keyshortcuts="Control+\\ Meta+\\"
							>
								<Myaaw mood="attentif" size={26} eager color={agentSelection.color} />
							</button>
						{/if}
						<div
							class={[
								hasSplitSidebar ? 'min-w-0 flex-1 lg:max-w-64 xl:max-w-72' : 'min-w-0 flex-1',
								!isChat &&
									!isGroupChat &&
									!topBarLeadSlot.current &&
									'flex justify-center md:block',
								topBarTitle.desktopHidden
									? isChat || isGroupChat
										? 'md:pointer-events-none md:invisible'
										: 'lg:pointer-events-none lg:invisible'
									: ''
							]}
						>
							{#if focusMode && isChat}
								<!-- The chat screen has no title; the agent mark floats over it. -->
							{:else if topBarLeadSlot.current}
								{@render topBarLeadSlot.current.content()}
							{:else if isChat || isGroupChat}
								{@const dmTitle = activeConversation
									? topBarTitle.chatTitle(`dm:${activeConversation}`)
									: topBarTitle.value}
								{@const title = isGroupChat
									? activeGroup?.name ||
										(topBarTitle.chatTitle(`group:${page.params.id}`) !== undefined
											? t(current.label)
											: undefined)
									: dmTitle === undefined
										? undefined
										: dmTitle ||
											((botsMode || isCockpit) &&
												(agentSelection.current?.name || agentSelection.selected)) ||
											t(current.label)}
								<h1
									class="mobile-glass-control pointer-events-auto inline-flex h-10 w-fit max-w-full items-center rounded-full px-3.5 text-[15px] font-semibold tracking-[-0.015em] text-foreground md:h-auto md:rounded-none md:border-0 md:bg-transparent md:px-0 md:text-base md:font-medium md:tracking-tight md:shadow-none md:backdrop-blur-none"
									title={isGroupChat
										? activeGroup?.description || title
										: dmTitle || (botsMode || isCockpit ? title : t(current.description))}
								>
									<span class="truncate">{title}</span>
								</h1>
							{:else}
								{@const desktopLabel = topBarTitle.value || t(current.label)}
								{@const mobileLabel = topBarTitle.mobileValue || desktopLabel}
								<!-- Centered floating title on mobile (with optional mobile-only
								     detail override), signature rounded pill on desktop. -->
								<h1
									class="pointer-events-auto inline-flex max-w-[min(100%,14rem)] items-center text-[length:var(--mobile-nav-title)] font-semibold tracking-[-0.015em] text-foreground md:h-11 md:max-w-full md:rounded-full md:border md:border-border/75 md:bg-card/85 md:px-4 md:text-sm md:tracking-tight md:shadow-sm md:backdrop-blur-md terminal:rounded-none md:frost-card"
									title={topBarTitle.value
										? topBarTitle.description || topBarTitle.value
										: t(current.description)}
								>
									{#if topBarTitle.mobileValue}
										<span class="truncate md:hidden">{mobileLabel}</span>
										<span class="hidden truncate md:inline">{desktopLabel}</span>
									{:else}
										<span class="truncate">{desktopLabel}</span>
									{/if}
								</h1>
							{/if}
						</div>

						<div
							class={[
								'pointer-events-auto ml-auto flex min-w-0 shrink-0 items-center gap-1 sm:gap-1.5',
								!isChat &&
								!isGroupChat &&
								!topBarLeadSlot.current &&
								!topBarSlot.current &&
								!apiBase.isCustom
									? 'w-10 justify-end md:w-auto'
									: ''
							]}
						>
							{#if showHostBadge}
								<!-- Keep mobile headers uncluttered so titles breathe on 320–430px
								     phones; show a subtle remote indicator only when connected to a
								     custom remote host, and show the full host pill from md up. -->
								<a
									href="/app/settings"
									class={[
										'items-center gap-1.5 rounded-full font-medium text-muted-foreground transition-colors hover:text-foreground',
										apiBase.isCustom ? 'inline-flex' : 'hidden md:inline-flex',
										pillHeader
											? 'h-8 border border-border/75 bg-card/85 px-2.5 text-[11px] shadow-2xs backdrop-blur-md hover:bg-card/95 terminal:rounded-none md:h-11 md:max-w-40 md:px-3.5 md:text-xs md:shadow-sm frost-card'
											: 'bg-muted/50 px-2.5 py-1 text-[11px] hover:bg-muted md:max-w-40'
									]}
									title={apiBase.isCustom
										? t('myaaw.settings.connection_remote', { url: apiBase.value })
										: t('myaaw.settings.connection_local')}
									aria-label={apiBase.isCustom
										? t('myaaw.settings.connection_remote', { url: apiBase.value })
										: t('myaaw.settings.connection_local')}
								>
									{#if apiBase.isCustom}
										<Globe class="size-3 shrink-0" />
									{:else}
										<Server class="size-3 shrink-0" />
									{/if}
									<span class="truncate md:hidden">
										{apiBase.isCustom
											? t('myaaw.settings.host_badge_remote')
											: t('myaaw.settings.host_badge_local')}
									</span>
									<span class="hidden truncate md:inline">{connectionHost}</span>
								</a>
							{/if}
							{#if topBarSlot.current}
								{@render topBarSlot.current.content()}
							{/if}
						</div>
					</div>
				</header>
			{/if}

			<!-- Mobile phones get an iOS floating capsule tab bar on top-level views,
		     so page content reserves matching clearance (including safe-area-bottom)
		     whenever the tab bar is visible and the keyboard is closed. -->
			<main
				class={[
					isFullHeight
						? 'min-h-0 flex-1 overflow-hidden'
						: 'min-h-0 flex-1 overflow-y-auto overscroll-y-contain',
					isFullHeight && !isChat && !isGroupChat && !isCockpitFullBleed && !isSettings
						? 'pt-[calc(var(--mobile-header-h)+var(--safe-top))] md:pt-0'
						: '',
					isFullHeight && mobileTabBarReservesSpace
						? 'pb-[var(--mobile-tabbar-clearance)] md:pb-0'
						: ''
				]}
			>
				{#if isFullHeight}
					<div class="h-full">{@render children()}</div>
				{:else}
					<div
						data-desktop-page-body
						class={[
							'flex min-h-full w-full flex-col px-3.5 sm:px-4 lg:px-6',
							mobileTabBarReservesSpace
								? 'pb-[var(--mobile-tabbar-clearance)] md:pb-4 lg:pb-6'
								: 'pb-[max(1rem,var(--safe-bottom))] md:pb-4 lg:pb-6',
							useUnifiedTitlebar
								? 'pt-4 lg:pt-6'
								: 'pt-[calc(var(--mobile-header-h)+var(--safe-top)+0.25rem)] md:pt-18 lg:pt-18'
						]}
					>
						{@render children()}
					</div>
				{/if}
			</main>
		</div>
		{#if rightRailSlot.current}
			{@render rightRailSlot.current.content()}
		{/if}
	</div>

	<MobileTabBar
		{shellMode}
		{isCockpit}
		hidden={mobileTabBarHidden}
		moreOpen={mobileMoreOpen}
		bind:keyboardOpen={mobileKeyboardOpen}
		onOpenDrawer={() => (drawerOpen = true)}
		onOpenMore={() => (mobileMoreOpen = true)}
	/>

	<MobileMoreSheet
		bind:open={mobileMoreOpen}
		{shellMode}
		canOpenDrawer={!focusMode}
		onOpenDrawer={() => (drawerOpen = true)}
	/>

	<!-- One confirmation dialog for every page; askConfirm() drives it. -->
	<ConfirmDialog />

	<!-- The shortcut list opens from `?` or from any button that calls shortcutHelp.show(). -->
	<ShortcutHelp />
	<KeyboardHints />

	<!-- Mod+K walks every page, and every agent, without touching the sidebar. -->
	<CommandPalette {commands} />

	<!-- Create group dialog, reachable from BotsSidebar and CommandPalette. -->
	<CreateGroupDialog />

	<!-- Create agent dialog, reachable from Bots mode and Settings -> External Runtimes. -->
	<CreateAgentDialog />
</div>
