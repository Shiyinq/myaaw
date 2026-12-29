<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { fade, fly } from 'svelte/transition';
	import {
		ChevronRight,
		Info,
		LogOut,
		Network,
		PanelLeft,
		Search,
		Settings2,
		X
	} from 'lucide-svelte';
	import AboutDialog from '$lib/components/app/AboutDialog.svelte';
	import {
		agentConfigureMenu,
		agentOperationsMenu,
		agentPageHref,
		agentWorkspaceLinks
	} from '$lib/utils/agentNav';
	import { isActiveHref } from '$lib/utils/nav';
	import { isDesktopApp } from '$lib/constants/api';
	import { agentSelection, authStore, commandPalette, groupsStore } from '$lib/stores';
	import { askConfirm } from '$lib/stores/confirm.svelte';
	import type { ShellMode } from '$lib/stores/preferences.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';

	interface Props {
		open: boolean;
		shellMode: ShellMode;
		canOpenDrawer?: boolean;
		onOpenDrawer?: () => void;
	}

	let { open = $bindable(false), shellMode, canOpenDrawer = false, onOpenDrawer }: Props = $props();

	const { t } = useTranslation();
	const pathname = $derived(page.url.pathname);
	const agent = $derived(agentSelection.selected);
	const initials = $derived((authStore.profile?.username ?? 'MY').slice(0, 2).toUpperCase());
	const desktopApp = $derived(Boolean(page.data.desktop) || isDesktopApp());

	let aboutOpen = $state(false);
	let dragOffsetY = $state(0);
	let dragStartY = 0;
	let dragging = $state(false);

	function close() {
		open = false;
		dragOffsetY = 0;
		dragging = false;
	}

	function navigateTo(href: string) {
		close();
		void goto(href);
	}

	function openCommandPalette() {
		close();
		commandPalette.show();
	}

	function openSidebarDrawer() {
		close();
		onOpenDrawer?.();
	}

	async function handleLogout() {
		close();
		const confirmed = await askConfirm({
			message: t('myaaw.command.logout_confirm'),
			variant: 'destructive'
		});
		if (!confirmed) return;
		groupsStore.reset();
		await authStore.logout();
		await goto('/login');
	}

	function onHandlePointerDown(event: PointerEvent) {
		dragging = true;
		dragStartY = event.clientY;
		dragOffsetY = 0;
		try {
			(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
		} catch {
			// Ignore if pointer capture is unsupported.
		}
	}

	function onHandlePointerMove(event: PointerEvent) {
		if (!dragging) return;
		const delta = event.clientY - dragStartY;
		dragOffsetY = Math.max(0, delta);
	}

	function onHandlePointerUp() {
		if (!dragging) return;
		dragging = false;
		if (dragOffsetY > 72) {
			close();
		} else {
			dragOffsetY = 0;
		}
	}

	$effect(() => {
		if (!open || typeof window === 'undefined') return;
		const onKey = (event: KeyboardEvent) => {
			if (event.key === 'Escape') {
				event.preventDefault();
				close();
			}
		};
		window.addEventListener('keydown', onKey);
		return () => window.removeEventListener('keydown', onKey);
	});

	const workspaceLinks = $derived(
		shellMode === 'focus'
			? agentWorkspaceLinks.filter((item) => item.extra !== 'utility')
			: shellMode === 'bots'
				? agentWorkspaceLinks.filter(
						(item) => item.href !== '/app/artifacts' && item.href !== '/app/schedule'
					)
				: agentWorkspaceLinks
	);
</script>

{#if open}
	<div class="fixed inset-0 z-50 md:hidden" role="presentation">
		<button
			type="button"
			transition:fade={{ duration: 160 }}
			class="fixed inset-0 bg-black/45 backdrop-blur-[2px]"
			aria-label={t('common.close')}
			onclick={close}
		></button>

		<div
			role="dialog"
			aria-modal="true"
			aria-label={t('common.more')}
			transition:fly={{ y: 360, duration: 220, opacity: 1 }}
			style:transform={dragOffsetY > 0 ? `translate3d(0, ${dragOffsetY}px, 0)` : undefined}
			class={[
				'mobile-sheet-surface fixed inset-x-0 bottom-0 z-10 flex max-h-[86dvh] flex-col rounded-t-[1.75rem] border-t border-border/75 shadow-2xl',
				!dragging && 'transition-transform duration-180 ease-out'
			]}
		>
			<!-- iOS Sheet Grabber Handle (swipe down to dismiss) -->
			<div
				role="presentation"
				class="flex shrink-0 cursor-grab touch-none flex-col items-center pt-2.5 pb-1 active:cursor-grabbing"
				onpointerdown={onHandlePointerDown}
				onpointermove={onHandlePointerMove}
				onpointerup={onHandlePointerUp}
				onpointercancel={onHandlePointerUp}
			>
				<span class="h-1 w-9 rounded-full bg-muted-foreground/35" aria-hidden="true"></span>
			</div>

			<div class="flex shrink-0 items-center justify-between gap-2 px-4 pt-1 pb-3">
				<h2 class="text-[17px] font-semibold tracking-[-0.015em] text-foreground">
					{t('common.more')}
				</h2>
				<button
					type="button"
					class="mobile-press grid size-9 place-items-center rounded-full bg-muted/75 text-muted-foreground hover:bg-muted hover:text-foreground"
					aria-label={t('common.close')}
					onclick={close}
				>
					<X class="size-4.5" />
				</button>
			</div>

			<div
				class="min-h-0 flex-1 space-y-4 overflow-y-auto px-4 pb-[max(1.25rem,var(--safe-bottom))]"
			>
				<!-- Account & Quick Actions Card -->
				<div class="mobile-grouped-list divide-y divide-border/65">
					<button
						type="button"
						class="mobile-press flex min-h-14 w-full items-center gap-3 px-3.5 py-2.5 text-left active:bg-muted/60"
						onclick={() => navigateTo('/app/profile')}
					>
						<span
							class="grid size-10 shrink-0 place-items-center rounded-full bg-primary/15 text-xs font-bold text-primary uppercase ring-1 ring-primary/20"
						>
							{initials}
						</span>
						<span class="min-w-0 flex-1">
							<span class="block truncate text-[15px] font-semibold text-foreground">
								{authStore.profile?.username ?? '—'}
							</span>
							<span class="block truncate text-xs text-muted-foreground">
								{t('myaaw.nav.profile')} · user #{authStore.profile?.user_id ?? '—'}
							</span>
						</span>
						<ChevronRight class="size-4 shrink-0 text-muted-foreground/70" />
					</button>

					<button
						type="button"
						class="mobile-press flex min-h-12 w-full items-center gap-3 px-3.5 py-2.5 text-left active:bg-muted/60"
						onclick={openCommandPalette}
					>
						<span
							class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-foreground"
						>
							<Search class="size-4" />
						</span>
						<span class="min-w-0 flex-1 truncate text-[15px] text-foreground">
							{t('myaaw.command.title')}
						</span>
						<ChevronRight class="size-4 shrink-0 text-muted-foreground/70" />
					</button>

					{#if canOpenDrawer && onOpenDrawer}
						<button
							type="button"
							class="mobile-press flex min-h-12 w-full items-center gap-3 px-3.5 py-2.5 text-left active:bg-muted/60"
							onclick={openSidebarDrawer}
						>
							<span
								class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-foreground"
							>
								<PanelLeft class="size-4" />
							</span>
							<span class="min-w-0 flex-1 truncate text-[15px] text-foreground">
								{t('myaaw.sidebar.open')}
							</span>
							<ChevronRight class="size-4 shrink-0 text-muted-foreground/70" />
						</button>
					{/if}
				</div>

				<!-- App & Preferences -->
				<div class="space-y-1.5">
					<p
						class="px-1.5 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase"
					>
						{t('myaaw.nav.quick_actions')}
					</p>
					<div class="mobile-grouped-list divide-y divide-border/65">
						{#if shellMode === 'focus'}
							<button
								type="button"
								class="mobile-press flex min-h-12 w-full items-center gap-3 px-3.5 py-2.5 text-left active:bg-muted/60"
								onclick={() => navigateTo('/app/cockpit')}
							>
								<span
									class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-foreground"
								>
									<Network class="size-4" />
								</span>
								<span class="min-w-0 flex-1 truncate text-[15px] text-foreground">
									{t('myaaw.cockpit.title')}
								</span>
								<ChevronRight class="size-4 shrink-0 text-muted-foreground/70" />
							</button>
						{/if}
						<button
							type="button"
							class="mobile-press flex min-h-12 w-full items-center gap-3 px-3.5 py-2.5 text-left active:bg-muted/60"
							onclick={() => navigateTo('/app/settings')}
						>
							<span
								class={[
									'grid size-8 shrink-0 place-items-center rounded-lg',
									isActiveHref(pathname, '/app/settings')
										? 'bg-primary/15 text-primary'
										: 'bg-muted text-foreground'
								]}
							>
								<Settings2 class="size-4" />
							</span>
							<span class="min-w-0 flex-1 truncate text-[15px] text-foreground">
								{t('myaaw.nav.settings')}
							</span>
							<ChevronRight class="size-4 shrink-0 text-muted-foreground/70" />
						</button>
						{#if !desktopApp}
							<button
								type="button"
								class="mobile-press flex min-h-12 w-full items-center gap-3 px-3.5 py-2.5 text-left active:bg-muted/60"
								onclick={() => {
									close();
									aboutOpen = true;
								}}
							>
								<span
									class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-foreground"
								>
									<Info class="size-4" />
								</span>
								<span class="min-w-0 flex-1 truncate text-[15px] text-foreground">
									{t('myaaw.about.menu')}
								</span>
								<ChevronRight class="size-4 shrink-0 text-muted-foreground/70" />
							</button>
						{/if}
					</div>
				</div>

				<!-- Agent Workspace -->
				<div class="space-y-1.5">
					<p
						class="px-1.5 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase"
					>
						{t('myaaw.nav.group_workspace')}
					</p>
					<div class="mobile-grouped-list divide-y divide-border/65">
						{#each workspaceLinks as link (link.href)}
							{@const active = isActiveHref(pathname, link.href)}
							<button
								type="button"
								class="mobile-press flex min-h-12 w-full items-center gap-3 px-3.5 py-2.5 text-left active:bg-muted/60"
								onclick={() => navigateTo(agentPageHref(link.href, agent))}
							>
								<span
									class={[
										'grid size-8 shrink-0 place-items-center rounded-lg',
										active ? 'bg-primary/15 text-primary' : 'bg-muted text-foreground'
									]}
								>
									<link.icon class="size-4" />
								</span>
								<span
									class={[
										'min-w-0 flex-1 truncate text-[15px]',
										active ? 'font-semibold text-primary' : 'text-foreground'
									]}
								>
									{t(link.label)}
								</span>
								<ChevronRight class="size-4 shrink-0 text-muted-foreground/70" />
							</button>
						{/each}
					</div>
				</div>

				<!-- Configure -->
				<div class="space-y-1.5">
					<p
						class="px-1.5 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase"
					>
						{t(agentConfigureMenu.label)}
					</p>
					<div class="mobile-grouped-list divide-y divide-border/65">
						{#each agentConfigureMenu.items as link (link.href)}
							{@const active = isActiveHref(pathname, link.href)}
							<button
								type="button"
								class="mobile-press flex min-h-12 w-full items-center gap-3 px-3.5 py-2.5 text-left active:bg-muted/60"
								onclick={() => navigateTo(agentPageHref(link.href, agent))}
							>
								<span
									class={[
										'grid size-8 shrink-0 place-items-center rounded-lg',
										active ? 'bg-primary/15 text-primary' : 'bg-muted text-foreground'
									]}
								>
									<link.icon class="size-4" />
								</span>
								<span
									class={[
										'min-w-0 flex-1 truncate text-[15px]',
										active ? 'font-semibold text-primary' : 'text-foreground'
									]}
								>
									{t(link.label)}
								</span>
								<ChevronRight class="size-4 shrink-0 text-muted-foreground/70" />
							</button>
						{/each}
					</div>
				</div>

				<!-- Operations -->
				<div class="space-y-1.5">
					<p
						class="px-1.5 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase"
					>
						{t(agentOperationsMenu.label)}
					</p>
					<div class="mobile-grouped-list divide-y divide-border/65">
						{#each agentOperationsMenu.items as link (link.href)}
							{@const active = isActiveHref(pathname, link.href)}
							<button
								type="button"
								class="mobile-press flex min-h-12 w-full items-center gap-3 px-3.5 py-2.5 text-left active:bg-muted/60"
								onclick={() => navigateTo(agentPageHref(link.href, agent))}
							>
								<span
									class={[
										'grid size-8 shrink-0 place-items-center rounded-lg',
										active ? 'bg-primary/15 text-primary' : 'bg-muted text-foreground'
									]}
								>
									<link.icon class="size-4" />
								</span>
								<span
									class={[
										'min-w-0 flex-1 truncate text-[15px]',
										active ? 'font-semibold text-primary' : 'text-foreground'
									]}
								>
									{t(link.label)}
								</span>
								<ChevronRight class="size-4 shrink-0 text-muted-foreground/70" />
							</button>
						{/each}
					</div>
				</div>

				<!-- Sign Out -->
				<div class="mobile-grouped-list">
					<button
						type="button"
						class="mobile-press flex min-h-12 w-full items-center justify-center gap-2 px-3.5 py-2.5 text-[15px] font-medium text-destructive active:bg-destructive/10"
						onclick={() => void handleLogout()}
					>
						<LogOut class="size-4" />
						<span>{t('common.logout')}</span>
					</button>
				</div>
			</div>
		</div>
	</div>
{/if}

{#if !desktopApp}
	<AboutDialog bind:open={aboutOpen} />
{/if}
