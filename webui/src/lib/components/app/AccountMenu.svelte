<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ChevronsUpDown, Info, Keyboard, LogOut, Network, Settings2 } from 'lucide-svelte';
	import AboutDialog from '$lib/components/app/AboutDialog.svelte';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import { isDesktopApp } from '$lib/constants/api';
	import { authStore, shortcutHelp } from '$lib/stores';
	import { useTranslation } from '$lib/i18n/useTranslation';

	interface Props {
		/** Icon-only trigger, for the collapsed sidebar and the focus rail. */
		compact?: boolean;
		/** Which way the menu opens when the trigger is compact. */
		align?: 'start' | 'center' | 'end';
		/** Which side of the trigger the menu opens on; the focus tab bar opens upward. */
		side?: 'top' | 'bottom';
		/** Bottom-bar tab styling: icon over label, like a phone app tab. */
		tab?: boolean;
	}

	let { compact = false, align = 'end', side = 'bottom', tab = false }: Props = $props();

	const { t } = useTranslation();
	const initials = $derived((authStore.profile?.username ?? 'MY').slice(0, 2).toUpperCase());
	const profileActive = $derived(page.url.pathname.startsWith('/app/profile'));
	const desktopApp = $derived(Boolean(page.data.desktop) || isDesktopApp());

	let aboutOpen = $state(false);

	async function logout() {
		await authStore.logout();
		await goto('/login');
	}
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props })}
			{#if tab}
				<button
					{...props}
					class="flex h-full flex-1 flex-col items-center justify-center gap-0.5 px-1 py-2"
					aria-label={t('myaaw.nav.profile')}
				>
					<span
						class={[
							'flex h-7 w-9 items-center justify-center rounded-full text-[10px] font-bold uppercase transition-colors',
							profileActive ? 'bg-primary/10 text-primary' : 'text-muted-foreground'
						]}
					>
						{initials}
					</span>
					<span
						class={[
							'text-[10px] font-medium transition-colors',
							profileActive ? 'text-primary' : 'text-muted-foreground'
						]}
					>
						{t('myaaw.nav.profile')}
					</span>
				</button>
			{:else if compact}
				<button
					{...props}
					type="button"
					class="grid size-10 shrink-0 place-items-center rounded-full border bg-card text-[11px] font-bold text-foreground uppercase shadow-sm transition-colors hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none terminal:rounded-none frost-card"
					aria-label={t('myaaw.nav.profile')}
				>
					{initials}
				</button>
			{:else}
				<button
					{...props}
					type="button"
					class="flex h-12 w-full items-center gap-2.5 rounded-full border bg-card pr-3 pl-2 text-left shadow-sm transition-colors hover:bg-muted/70 focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none terminal:rounded-none frost-card"
				>
					<span
						class="grid size-8 shrink-0 place-items-center rounded-full bg-muted text-[11px] font-bold text-foreground uppercase ring-1 ring-border/60"
					>
						{initials}
					</span>
					<span class="flex min-w-0 flex-1 flex-col items-start text-left leading-tight">
						<span class="w-full truncate text-sm font-medium text-foreground">
							{authStore.profile?.username ?? '—'}
						</span>
						<span class="w-full truncate text-[10px] text-muted-foreground">
							user #{authStore.profile?.user_id ?? '—'}
						</span>
					</span>
					<ChevronsUpDown class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
				</button>
			{/if}
		{/snippet}
	</DropdownMenu.Trigger>
	<DropdownMenu.Content align={compact || tab ? align : 'start'} {side} class="w-56">
		<DropdownMenu.Item class="flex-col items-start gap-0 p-2" onclick={() => goto('/app/profile')}>
			<span class="text-sm font-medium">{authStore.profile?.username ?? '—'}</span>
			<span class="text-xs text-muted-foreground">
				user #{authStore.profile?.user_id ?? '—'}
			</span>
		</DropdownMenu.Item>
		<DropdownMenu.Separator />
		<DropdownMenu.Item onclick={() => goto('/app/cockpit')}>
			<Network class="mr-2 h-4 w-4" />
			{t('myaaw.cockpit.title')}
		</DropdownMenu.Item>
		<DropdownMenu.Item onclick={() => goto('/app/settings')}>
			<Settings2 class="mr-2 h-4 w-4" />
			{t('myaaw.nav.settings')}
		</DropdownMenu.Item>
		<DropdownMenu.Item onclick={() => shortcutHelp.show()}>
			<Keyboard class="mr-2 h-4 w-4" />
			{t('myaaw.shortcuts.title')}
		</DropdownMenu.Item>
		{#if !desktopApp}
			<DropdownMenu.Item onclick={() => (aboutOpen = true)}>
				<Info class="mr-2 h-4 w-4" />
				{t('myaaw.about.menu')}
			</DropdownMenu.Item>
		{/if}
		<DropdownMenu.Separator />
		<DropdownMenu.Item variant="destructive" onclick={logout}>
			<LogOut class="mr-2 h-4 w-4" />
			{t('common.logout')}
		</DropdownMenu.Item>
	</DropdownMenu.Content>
</DropdownMenu.Root>

{#if !desktopApp}
	<AboutDialog bind:open={aboutOpen} />
{/if}
