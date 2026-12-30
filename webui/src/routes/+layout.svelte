<script lang="ts">
	import '../app.css';
	// KaTeX ships its own layout for the math markup that Markdown renders.
	import 'katex/dist/katex.min.css';
	import { onMount, tick, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		isAuthenticated,
		authStatus,
		authStore,
		isInitialDataLoaded,
		settingsStore
	} from '$lib/stores';
	import { applyPreferences, preferences } from '$lib/stores/preferences.svelte';
	import { locale, type Locale } from '$lib/i18n';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { RefreshCw, Wifi, WifiOff } from 'lucide-svelte';
	import { ModeWatcher, setMode, theme, userPrefersMode } from 'mode-watcher';
	import { Toaster } from '$lib/components/ui/sonner';
	import { Button } from '$lib/components/ui/button';
	import LoadingBar from '$lib/components/LoadingBar.svelte';
	import SplashScreen from '$lib/components/SplashScreen.svelte';
	import Myaaw from '$lib/components/common/Myaaw.svelte';
	import Logo from '$lib/components/common/Logo.svelte';
	import SEO from '$lib/components/common/SEO.svelte';
	import { logger } from '$lib/utils/logger';

	import ReloadPrompt from '$lib/components/ReloadPrompt.svelte';
	import OverlayScrollbar from '$lib/components/common/OverlayScrollbar.svelte';
	import AboutDialog from '$lib/components/app/AboutDialog.svelte';
	import { desktopUpdateStore } from '$lib/stores/desktopUpdate.svelte';
	import { modeForTheme } from '$lib/theme';
	import { isDesktopApp } from '$lib/constants/api';
	import { documentDescription, documentTitle } from '$lib/utils/pageTitle';
	import { interceptExternalLinks } from '$lib/utils/openExternal';

	interface Props {
		data: { locale: string; desktop?: boolean };
		children: import('svelte').Snippet;
	}

	let { data, children }: Props = $props();
	const { t } = useTranslation();

	$effect(() => {
		if (data?.locale) {
			locale.value = data.locale as Locale;
		}
	});

	// A named theme is designed for one mode, and storage can disagree with it (a
	// theme picked before it changed, or a hand-edited value). Reconcile so a light
	// theme never runs with the `dark` class, or the other way round.
	$effect(() => {
		const required = modeForTheme(theme.current);
		if (required && required !== 'system' && userPrefersMode.current !== required) {
			setMode(required);
		}
	});

	// Density, type scale, motion and focus outlines are plain `<html>` switches.
	$effect(() => {
		applyPreferences(preferences.value);
	});

	let mounted = $state(false);
	let isMobileViewport = $state(false);
	let bootRetrying = $state(false);
	let connectionStatus = $state<'offline' | 'restored' | null>(null);
	let desktopAboutOpen = $state(false);
	let desktopAboutAutoCheck = $state(false);

	// Keep iOS Safari / Android PWA status-bar theme-color synchronized with the
	// active theme's computed background color (all 30+ themes & light/dark modes).
	$effect(() => {
		if (!mounted) return;
		void theme.current;
		void userPrefersMode.current;
		const frame = window.requestAnimationFrame(() => {
			const meta = document.querySelector('meta[name="theme-color"]');
			if (!meta) return;
			const bg =
				getComputedStyle(document.body).backgroundColor ||
				getComputedStyle(document.documentElement).backgroundColor;
			if (bg && bg !== 'rgba(0, 0, 0, 0)' && bg !== 'transparent') {
				meta.setAttribute('content', bg);
			}
		});
		return () => window.cancelAnimationFrame(frame);
	});

	// Track mobile viewport for iOS-native toast placement (top-center on phones
	// so notifications never collide with the bottom tab bar or chat composer).
	$effect(() => {
		if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return;
		const mq = window.matchMedia('(max-width: 767px)');
		const sync = () => {
			isMobileViewport = mq.matches;
		};
		sync();
		mq.addEventListener('change', sync);
		return () => mq.removeEventListener('change', sync);
	});

	let badgeTimer: number | undefined;
	let bootRetryTimer: number | undefined;
	let bootRetryAttempt = 0;
	let previousBadgePreference = untrack(() => preferences.value.showConnectionBadge);
	let previousBadgePreview = 0;

	function clearBootRetryTimer() {
		window.clearTimeout(bootRetryTimer);
		bootRetryTimer = undefined;
	}

	async function runBootstrap(manual = false) {
		clearBootRetryTimer();
		if (manual) bootRetrying = true;
		try {
			const outcome = await authStore.bootstrapSession();
			if (outcome === 'error' && !isPublicPage) {
				bootRetryAttempt += 1;
				const delay = Math.min(Math.round(2000 * 1.5 ** (bootRetryAttempt - 1)), 8000);
				bootRetryTimer = window.setTimeout(() => {
					void runBootstrap(false);
				}, delay);
			} else if (outcome !== 'error') {
				bootRetryAttempt = 0;
			}
		} finally {
			if (manual) bootRetrying = false;
		}
	}

	function showConnectionBadge(status: 'offline' | 'restored', temporary = false) {
		window.clearTimeout(badgeTimer);
		connectionStatus = status;
		if (temporary) badgeTimer = window.setTimeout(() => (connectionStatus = null), 3000);
	}

	$effect(() => {
		if (!mounted) return;
		const enabled = preferences.value.showConnectionBadge;
		const preview = preferences.connectionBadgePreview;
		if (!enabled) {
			window.clearTimeout(badgeTimer);
			connectionStatus = null;
		} else if (preview !== previousBadgePreview) {
			showConnectionBadge(navigator.onLine ? 'restored' : 'offline', true);
		} else if (!previousBadgePreference && !navigator.onLine) {
			showConnectionBadge('offline');
		}
		previousBadgePreview = preview;
		previousBadgePreference = enabled;
	});

	onMount(() => {
		mounted = true;

		document.documentElement.removeAttribute('data-booting');
		const bootSplash = document.getElementById('boot-splash');
		if (bootSplash) {
			bootSplash.classList.add('boot-splash-hide');
			window.setTimeout(() => {
				bootSplash.remove();
				document.documentElement.style.removeProperty('--boot-bg');
				document.documentElement.style.removeProperty('--boot-fg');
			}, 180);
		}

		void runBootstrap(false);

		const markOffline = () => {
			if (preferences.value.showConnectionBadge) showConnectionBadge('offline');
		};
		const markOnline = () => {
			if (preferences.value.showConnectionBadge) showConnectionBadge('restored', true);
			if (!authStatus.ready && authStatus.bootError) {
				void runBootstrap(false);
			}
		};
		if (!navigator.onLine) markOffline();
		window.addEventListener('offline', markOffline);
		window.addEventListener('online', markOnline);

		// The desktop WebView ignores target="_blank"; hand those links to the OS.
		const stopExternalLinks = isDesktopApp() ? interceptExternalLinks() : undefined;
		return () => {
			stopExternalLinks?.();
			clearBootRetryTimer();
			window.clearTimeout(badgeTimer);
			window.removeEventListener('offline', markOffline);
			window.removeEventListener('online', markOnline);
		};
	});

	let desktopApp = $derived(Boolean(data?.desktop) || isDesktopApp());

	$effect(() => {
		if (!desktopAboutOpen && desktopAboutAutoCheck) {
			desktopAboutAutoCheck = false;
		}
	});

	$effect(() => {
		if (!desktopApp) return;
		const stopUpdateSync = desktopUpdateStore.init();
		const onOpenAbout = () => {
			desktopAboutAutoCheck = false;
			desktopAboutOpen = true;
		};
		const onOpenUpdates = () => {
			if (desktopAboutOpen && desktopAboutAutoCheck) {
				desktopAboutAutoCheck = false;
				void tick().then(() => {
					desktopAboutAutoCheck = true;
				});
			} else {
				desktopAboutAutoCheck = true;
				desktopAboutOpen = true;
			}
		};
		window.addEventListener('myaaw:open-about', onOpenAbout);
		window.addEventListener('myaaw:open-updates', onOpenUpdates);
		return () => {
			stopUpdateSync();
			window.removeEventListener('myaaw:open-about', onOpenAbout);
			window.removeEventListener('myaaw:open-updates', onOpenUpdates);
		};
	});

	let isPublicPage = $derived(
		(!desktopApp && page.url.pathname === '/') ||
			page.url.pathname === '/login' ||
			page.url.pathname.startsWith('/offline') ||
			page.url.pathname.startsWith('/setup')
	);

	let skipBootGate = $derived(
		page.url.pathname.startsWith('/offline') || page.url.pathname.startsWith('/setup')
	);

	let isGuestRoute = $derived(page.url.pathname === '/' || page.url.pathname === '/login');

	// The tab follows the route, so it names the page instead of keeping the
	// title of whichever page was rendered last (e.g. "Myaaw | Login").
	let documentMeta = $derived({
		title: documentTitle(page.url.pathname),
		description: documentDescription(page.url.pathname)
	});

	async function fetchInitialData() {
		if (isInitialDataLoaded.value) return;
		try {
			await Promise.all([authStore.loadProfile(), settingsStore.loadOnce()]);
		} catch (err) {
			logger.error('Failed to load profile', err, { context: 'layout' });
		} finally {
			isInitialDataLoaded.value = true;
		}
	}

	$effect(() => {
		if (authStatus.ready) {
			clearBootRetryTimer();
			bootRetryAttempt = 0;
		}
	});

	$effect(() => {
		if (!mounted || !authStatus.ready) return;
		if (isAuthenticated.value) {
			void fetchInitialData();
			if (isGuestRoute) {
				void goto(authStore.mustChangePassword ? '/app/profile?force=1' : '/app', {
					replaceState: true
				});
			}
		} else if (!isPublicPage) {
			void goto('/login', { replaceState: true });
		}
	});

	// A fresh install still uses the seeded password. Keep the reader on the
	// profile page until it is changed; the login redirect is only a hint, this
	// is the actual guard for direct navigation and reloads.
	$effect(() => {
		if (!mounted || !authStatus.ready || !isAuthenticated.value) return;
		if (!authStore.mustChangePassword) return;
		if (page.url.pathname !== '/app/profile') {
			void goto('/app/profile?force=1');
		}
	});
</script>

<SEO title={documentMeta.title} description={documentMeta.description} />
<ModeWatcher />
<ReloadPrompt />

<div class="min-h-screen flex flex-col relative overflow-x-clip">
	{#if mounted && !authStatus.ready && authStatus.bootError && !isPublicPage}
		<div
			class="fixed inset-0 z-100 flex flex-col items-center justify-center gap-5 bg-background px-6 text-center"
			role="status"
			aria-live="polite"
		>
			<Myaaw framing="full" mood="attentif" size={96} tight>
				{#snippet fallback()}
					<Logo class="h-20 w-20" />
				{/snippet}
			</Myaaw>
			<div class="max-w-sm space-y-1.5">
				<h1 class="text-lg font-semibold tracking-tight">
					{t('myaaw.boot.reconnecting_title')}
				</h1>
				<p class="text-sm text-muted-foreground">
					{t('myaaw.boot.reconnecting_desc')}
				</p>
			</div>
			<Button
				variant="outline"
				disabled={bootRetrying}
				onclick={() => void runBootstrap(true)}
				class="gap-2"
			>
				<RefreshCw class="size-4 {bootRetrying ? 'animate-spin' : ''}" aria-hidden="true" />
				{bootRetrying ? t('myaaw.boot.retrying') : t('myaaw.boot.retry')}
			</Button>
		</div>
	{:else if !mounted || (!authStatus.ready && !skipBootGate && !(isPublicPage && authStatus.bootError)) || (isAuthenticated.value && isGuestRoute) || (!isAuthenticated.value && !isPublicPage) || (desktopApp && page.url.pathname === '/')}
		<SplashScreen />
	{:else}
		<LoadingBar />
		<main class="flex-1 w-full relative">
			{@render children()}
		</main>
		{#if connectionStatus && page.url.pathname !== '/offline'}
			<div
				role="status"
				class="pointer-events-none fixed top-[calc(env(safe-area-inset-top,0)+0.5rem)] left-1/2 z-50 flex -translate-x-1/2 items-center gap-1.5 rounded-full border bg-background/95 px-2.5 py-1 text-xs shadow-sm backdrop-blur-md"
				class:text-muted-foreground={connectionStatus === 'offline'}
				class:text-emerald-700={connectionStatus === 'restored'}
				class:dark:text-emerald-400={connectionStatus === 'restored'}
			>
				{#if connectionStatus === 'restored'}
					<Wifi class="size-3.5 shrink-0" aria-hidden="true" />
					{t('offline.restored')}
				{:else}
					<WifiOff class="size-3.5 shrink-0" aria-hidden="true" />
					{t('offline.indicator')}
				{/if}
			</div>
		{/if}
		<Toaster
			position={isMobileViewport ? 'top-center' : 'bottom-right'}
			offset={isMobileViewport ? 'calc(env(safe-area-inset-top, 0px) + 12px)' : undefined}
			closeButton
			closeButtonAriaLabel={t('common.close')}
		/>
		<OverlayScrollbar />
	{/if}
</div>

{#if desktopApp}
	<AboutDialog bind:open={desktopAboutOpen} autoCheck={desktopAboutAutoCheck} />
{/if}
