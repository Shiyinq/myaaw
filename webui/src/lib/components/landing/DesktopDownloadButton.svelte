<script lang="ts">
	import { onMount } from 'svelte';
	import { ArrowUpRight, ChevronDown, Download } from 'lucide-svelte';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { motionButton } from '$lib/landing/motion';
	import {
		DESKTOP_DOWNLOADS,
		RELEASES_URL,
		detectVisitorOS,
		primaryDesktopDownload,
		resolveLatestDesktopDownloads,
		type DesktopDownload,
		type DesktopPlatformId
	} from '$lib/landing/sections';

	interface Props {
		variant?: 'primary' | 'outline';
		align?: 'left' | 'right';
	}

	let { variant = 'outline', align = 'left' }: Props = $props();

	const { t } = useTranslation();

	let detectedOS = $state<DesktopPlatformId>('macos');
	let downloads = $state<readonly DesktopDownload[]>(DESKTOP_DOWNLOADS);
	let open = $state(false);

	const primaryItem = $derived(primaryDesktopDownload(detectedOS, downloads));

	onMount(() => {
		detectedOS = detectVisitorOS();
		let cancelled = false;
		void resolveLatestDesktopDownloads().then((resolved) => {
			if (!cancelled) downloads = resolved;
		});
		return () => {
			cancelled = true;
		};
	});
</script>

{#snippet osIcon(platform: DesktopPlatformId)}
	{#if platform === 'macos'}
		<svg viewBox="0 0 24 24" class="size-4 shrink-0 fill-current" aria-hidden="true">
			<path
				d="M16.365 1.43c0 1.14-.493 2.27-1.177 3.08-.744.9-1.99 1.57-2.987 1.57-.12 0-.23-.02-.3-.03-.01-.06-.04-.22-.04-.39 0-1.15.572-2.27 1.206-2.98.804-.94 2.142-1.64 3.248-1.68.03.13.05.28.05.43Zm4.565 15.71c-.03.07-.463 1.58-1.518 3.12-.945 1.34-1.94 2.71-3.43 2.71-1.517 0-1.9-.88-3.63-.88-1.698 0-2.302.91-3.67.91-1.377 0-2.332-1.26-3.428-2.8-1.287-1.82-2.323-4.63-2.323-7.28 0-4.28 2.797-6.55 5.552-6.55 1.448 0 2.675.95 3.6.95.865 0 2.222-1.01 3.902-1.01.613 0 2.886.06 4.374 2.19-.13.09-2.383 1.37-2.383 4.19 0 3.26 2.854 4.42 2.955 4.45Z"
			/>
		</svg>
	{:else if platform === 'windows'}
		<svg viewBox="0 0 24 24" class="size-3.5 shrink-0 fill-current" aria-hidden="true">
			<path
				d="M2 3.5 10.8 2.3v8.8H2V3.5Zm9.8-1.3L22 .8v10.3H11.8V2.2ZM2 12.1h8.8v8.8L2 19.7v-7.6Zm9.8 0H22v10.3l-10.2-1.4v-8.9Z"
			/>
		</svg>
	{:else}
		<svg viewBox="0 0 24 24" class="size-4 shrink-0 fill-current" aria-hidden="true">
			<path
				d="M12 2c-2.6 0-4.4 2-4.4 5.2 0 1.4.3 2.8.8 3.9-.9 1.2-2.1 2.9-2.1 4.9 0 1.6.7 2.8 1.9 3.6-.5.4-.8.9-.8 1.4 0 .8.9 1.2 2.2 1.2 1 0 1.9-.3 2.4-.7.5.4 1.4.7 2.4.7 1.3 0 2.2-.4 2.2-1.2 0-.5-.3-1-.8-1.4 1.2-.8 1.9-2 1.9-3.6 0-2-1.2-3.7-2.1-4.9.5-1.1.8-2.5.8-3.9C16.4 4 14.6 2 12 2Zm-1.5 5.2a.9.9 0 1 1 0 1.8.9.9 0 0 1 0-1.8Zm3 0a.9.9 0 1 1 0 1.8.9.9 0 0 1 0-1.8ZM12 9.4c.9 0 1.6.4 1.6.9s-.7.9-1.6.9-1.6-.4-1.6-.9.7-.9 1.6-.9Zm0 3.1c1.7 0 3.1 1.6 3.1 3.7 0 1.8-1.3 3-3.1 3s-3.1-1.2-3.1-3c0-2.1 1.4-3.7 3.1-3.7Z"
			/>
		</svg>
	{/if}
{/snippet}

<DropdownMenu.Root bind:open>
	<div
		use:motionButton={{ scale: 0.98, hoverScale: 1.01 }}
		class="inline-flex h-10 items-stretch rounded-md text-sm font-medium shadow-xs transition-colors {variant ===
		'primary'
			? 'bg-primary text-primary-foreground'
			: 'border border-border/70 bg-card text-foreground'}"
	>
		<a
			href={primaryItem.url}
			target="_blank"
			rel="noreferrer"
			class="inline-flex items-center gap-2 rounded-l-md px-3.5 transition-colors focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:outline-none {variant ===
			'primary'
				? 'hover:bg-primary/90'
				: 'hover:bg-muted/50'}"
		>
			{@render osIcon(primaryItem.platform)}
			<span class="whitespace-nowrap">{t(primaryItem.buttonLabelKey)}</span>
		</a>

		<DropdownMenu.Trigger
			aria-label={t('landing.desktop_download.choose_os')}
			title={t('landing.desktop_download.choose_os')}
			class="inline-flex cursor-pointer items-center justify-center rounded-r-md border-l px-2.5 transition-colors focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:outline-none {variant ===
			'primary'
				? 'border-primary-foreground/20 hover:bg-primary/85'
				: 'border-border/70 hover:bg-muted/50'}"
		>
			<ChevronDown class="size-4 transition-transform duration-150 {open ? 'rotate-180' : ''}" />
		</DropdownMenu.Trigger>
	</div>

	<DropdownMenu.Content
		align={align === 'right' ? 'end' : 'start'}
		sideOffset={8}
		class="z-100 w-72 rounded-xl border border-border/70 bg-popover p-1.5 text-popover-foreground shadow-2xl"
	>
		<DropdownMenu.Label class="px-2.5 pt-1.5 pb-1.5">
			<p class="text-[11px] font-medium tracking-wider text-muted-foreground uppercase">
				{t('landing.desktop_download.menu_heading')}
			</p>
			<p class="mt-0.5 text-[11px] leading-snug font-normal text-muted-foreground/85">
				{t('landing.desktop_download.menu_note')}
			</p>
		</DropdownMenu.Label>

		<div class="space-y-0.5">
			{#each downloads as item (item.id)}
				{@const isDetected = item.id === primaryItem.id}
				<DropdownMenu.Item class="p-0 focus:bg-transparent">
					{#snippet child({ props })}
						<a
							{...props}
							href={item.url}
							target="_blank"
							rel="noreferrer"
							class="flex w-full items-center justify-between gap-2.5 rounded-lg px-2.5 py-2 text-left transition-colors hover:bg-muted/70 focus-visible:bg-muted/70 focus-visible:outline-none {isDetected
								? 'bg-muted/40'
								: ''}"
						>
							<div class="flex min-w-0 items-center gap-2.5">
								<span
									class="grid size-7 shrink-0 place-items-center rounded-md border border-border/60 bg-background/70 text-foreground"
								>
									{@render osIcon(item.platform)}
								</span>
								<div class="min-w-0">
									<div class="flex items-center gap-1.5">
										<span class="truncate text-xs font-medium text-foreground">
											{t(item.menuTitleKey)}
										</span>
										{#if isDetected}
											<span
												class="shrink-0 rounded-full bg-primary/15 px-1.5 py-0.5 text-[10px] font-medium text-primary"
											>
												{t('landing.desktop_download.detected')}
											</span>
										{/if}
									</div>
									<p class="truncate text-[11px] text-muted-foreground">
										{t(item.menuSubKey)}
									</p>
								</div>
							</div>
							<Download class="size-3.5 shrink-0 text-muted-foreground" />
						</a>
					{/snippet}
				</DropdownMenu.Item>
			{/each}
		</div>

		<DropdownMenu.Separator class="my-1.5" />

		<DropdownMenu.Item class="p-0 focus:bg-transparent">
			{#snippet child({ props })}
				<a
					{...props}
					href={`${RELEASES_URL}/latest`}
					target="_blank"
					rel="noreferrer"
					class="flex w-full items-center justify-between rounded-lg px-2.5 py-1.5 text-xs text-muted-foreground transition-colors hover:bg-muted/60 hover:text-foreground"
				>
					<span>{t('landing.desktop_download.all_releases')}</span>
					<ArrowUpRight class="size-3.5" />
				</a>
			{/snippet}
		</DropdownMenu.Item>
	</DropdownMenu.Content>
</DropdownMenu.Root>
