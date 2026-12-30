<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		Bot,
		Clock,
		Info,
		Keyboard,
		Layers,
		ListChevronsUpDown,
		ListChevronsDownUp,
		SlidersHorizontal,
		Network,
		Puzzle,
		Settings2
	} from 'lucide-svelte';
	import AboutDialog from '$lib/components/app/AboutDialog.svelte';
	import AntigravityUsageRail from '$lib/components/app/AntigravityUsageRail.svelte';
	import CodexUsageRail from '$lib/components/app/CodexUsageRail.svelte';
	import DesktopUpdateRail from '$lib/components/app/DesktopUpdateRail.svelte';
	import {
		agentWorkspaceLinks,
		agentConfigureMenu,
		agentOperationsMenu,
		agentPageHref
	} from '$lib/utils/agentNav';
	import { isActiveHref } from '$lib/utils/nav';
	import type { LucideIcon } from '$lib/types/icons';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import { isDesktopApp } from '$lib/constants/api';
	import { agentSelection, authStore, shortcutHelp } from '$lib/stores';
	import type { ShellMode } from '$lib/stores/preferences.svelte';
	import { kanbanStore } from '$lib/stores/kanban.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';

	let { shellMode }: { shellMode: ShellMode } = $props();
	const { t } = useTranslation();

	let aboutOpen = $state(false);
	let moreOpen = $state(false);
	const desktopApp = $derived(Boolean(page.data.desktop) || isDesktopApp());
	const agent = $derived(agentSelection.selected);
	const sectionId = $props.id();
	const moreLabel = $derived(
		t(moreOpen ? 'myaaw.rail.hide_agent_links' : 'myaaw.rail.show_agent_links')
	);

	const pathname = $derived(page.url.pathname);
	const links = [
		{ id: 'cockpit', href: '/app/cockpit', icon: Network, label: 'myaaw.cockpit.title' },
		{
			id: 'bots',
			href: '/app',
			icon: Bot,
			label: 'myaaw.nav.bots',
			// Bot conversations and group chats also live under /app, so the roster
			// icon keeps its active state while one of them is open.
			activePaths: ['/app/chat', '/app/groups']
		},
		{
			id: 'schedule',
			href: '/app/schedule',
			icon: Clock,
			label: 'myaaw.nav.schedule',
			botsOnly: true,
			agentScoped: true
		},
		{
			id: 'plugins',
			href: '/app/plugins',
			icon: Puzzle,
			label: 'myaaw.plugins.title',
			agentScoped: true,
			hideInStudio: true
		},
		{
			id: 'artifacts',
			href: '/app/artifacts',
			icon: Layers,
			label: 'myaaw.nav.artifacts',
			agentScoped: true,
			hideInStudio: true
		},
		{ id: 'settings', href: '/app/settings', icon: Settings2, label: 'myaaw.nav.settings' }
	];
	const visibleLinks = $derived(
		links.filter(
			(link) =>
				(!link.botsOnly || shellMode === 'bots') && !(link.hideInStudio && shellMode === 'studio')
		)
	);
	// Show each destination once, including when the agent links are expanded.
	const extraLinks = [
		...agentWorkspaceLinks.filter(
			(link) =>
				(link.extra !== 'workspace' || ('botMenu' in link && link.botMenu)) &&
				!links.some((primary) => primary.href === link.href)
		),
		...agentConfigureMenu.items
	];
	const profileActive = $derived(pathname === '/app/profile');
	const initials = $derived((authStore.profile?.username ?? 'MY').slice(0, 2).toUpperCase());
	const cockpitApprovals = $derived(kanbanStore.pendingApprovalCount);

	const itemClass = (active: boolean) => [
		'mini-rail-btn relative grid size-9 shrink-0 place-items-center rounded-lg transition-colors focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:outline-none',
		active
			? 'bg-accent text-accent-foreground shadow-2xs'
			: 'text-muted-foreground hover:bg-muted hover:text-foreground'
	];
</script>

{#snippet agentLink(href: string, label: string, Icon: LucideIcon)}
	{@const active =
		isActiveHref(pathname, href) &&
		(href !== '/app/new' || page.url.searchParams.get('agent') === agent)}
	<a
		href={agentPageHref(href, agent)}
		class={itemClass(active)}
		aria-current={active ? 'page' : undefined}
		title={t(label)}
		aria-label={t(label)}
	>
		<Icon class="size-4.5" />
	</a>
{/snippet}

<nav
	data-mini-rail
	aria-label={t('myaaw.rail.label')}
	class="flex w-12 shrink-0 flex-col items-center gap-3 overflow-hidden border-r bg-muted/25 py-2.5"
>
	<div
		class="flex min-h-0 w-full flex-col items-center gap-1 overflow-y-auto [scrollbar-width:none] [-ms-overflow-style:none] [&::-webkit-scrollbar]:hidden"
	>
		{#each visibleLinks as link (link.href)}
			{@const active =
				pathname === link.href ||
				('activePaths' in link &&
					link.activePaths?.some((path) => pathname === path || pathname.startsWith(path + '/'))) ||
				(link.href !== '/app' && pathname.startsWith(link.href + '/'))}
			<a
				href={link.agentScoped ? agentPageHref(link.href, agent) : link.href}
				data-mini-rail-item={link.id}
				class={itemClass(active)}
				aria-current={active ? 'page' : undefined}
				title={t(link.label)}
				aria-label={t(link.label)}
			>
				<link.icon class="size-4.5" />
				{#if link.id === 'cockpit' && cockpitApprovals > 0}
					<span
						class="absolute top-1 right-1 flex h-3.5 min-w-3.5 items-center justify-center rounded-full bg-amber-500 px-0.5 text-[9px] font-bold text-white tabular-nums"
					>
						{cockpitApprovals > 9 ? '9+' : cockpitApprovals}
					</span>
				{/if}
			</a>
		{/each}
		{#if shellMode === 'bots'}
			<button
				type="button"
				data-mini-rail-item="more"
				class={itemClass(moreOpen)}
				aria-expanded={moreOpen}
				aria-controls={sectionId}
				aria-label={moreLabel}
				title={moreLabel}
				onclick={() => (moreOpen = !moreOpen)}
			>
				{#if moreOpen}
					<ListChevronsDownUp class="size-4.5" />
				{:else}
					<ListChevronsUpDown class="size-4.5" />
				{/if}
			</button>
			<div id={sectionId} class={moreOpen ? 'flex shrink-0 flex-col items-center gap-1' : 'hidden'}>
				{#each extraLinks as link (link.href)}
					{@render agentLink(link.href, link.label, link.icon)}
				{/each}
				<DropdownMenu.Root>
					<DropdownMenu.Trigger>
						{#snippet child({ props })}
							<button
								{...props}
								type="button"
								title={t(agentOperationsMenu.label)}
								aria-label={t(agentOperationsMenu.label)}
								class={itemClass(
									agentOperationsMenu.items.some((item) => isActiveHref(pathname, item.href))
								)}
							>
								<agentOperationsMenu.icon class="size-4.5" />
							</button>
						{/snippet}
					</DropdownMenu.Trigger>
					<DropdownMenu.Content side="right" align="start" class="w-44">
						{#each agentOperationsMenu.items as item (item.href)}
							<DropdownMenu.Item
								onclick={() => goto(agentPageHref(item.href, agent))}
								class="gap-2"
							>
								<item.icon class="size-3.5" />
								{t(item.label)}
							</DropdownMenu.Item>
						{/each}
					</DropdownMenu.Content>
				</DropdownMenu.Root>
				{#if agent}
					{@render agentLink('/app/new', 'myaaw.bots.reconfigure', SlidersHorizontal)}
				{/if}
			</div>
		{/if}
	</div>

	<div class="mt-auto flex shrink-0 flex-col items-center gap-1.5">
		<DesktopUpdateRail />
		<CodexUsageRail />
		<AntigravityUsageRail />

		<button
			type="button"
			data-mini-rail-item="shortcuts"
			class={itemClass(false)}
			title={t('myaaw.shortcuts.title')}
			aria-label={t('myaaw.shortcuts.title')}
			onclick={() => shortcutHelp.show()}
		>
			<Keyboard class="h-4.5 w-4.5" />
		</button>

		{#if !desktopApp}
			<button
				type="button"
				data-mini-rail-item="about"
				class={itemClass(aboutOpen)}
				title={t('myaaw.about.menu')}
				aria-label={t('myaaw.about.menu')}
				onclick={() => (aboutOpen = true)}
			>
				<Info class="h-4.5 w-4.5" />
			</button>
		{/if}

		<a
			href="/app/profile"
			data-mini-rail-item="profile"
			aria-current={profileActive ? 'page' : undefined}
			title={authStore.profile?.username
				? `${t('myaaw.nav.profile')} · ${authStore.profile.username}`
				: t('myaaw.nav.profile')}
			aria-label={t('myaaw.nav.profile')}
			class={[
				'mt-1 flex h-8 w-8 items-center justify-center rounded-full text-[11px] font-bold uppercase transition-all',
				profileActive
					? 'bg-primary text-primary-foreground ring-2 ring-primary/30'
					: 'bg-muted-foreground/20 text-foreground hover:bg-muted-foreground/30'
			]}
		>
			{initials}
		</a>
	</div>
</nav>

{#if !desktopApp}
	<AboutDialog bind:open={aboutOpen} />
{/if}
