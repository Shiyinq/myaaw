<script lang="ts">
	import { browser } from '$app/environment';
	import { writable } from 'svelte/store';
	import { useRegisterSW } from 'virtual:pwa-register/svelte';
	import { isDesktopApp } from '$lib/constants/api';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { Button } from '$lib/components/ui/button';

	// Only register the PWA service worker in regular web browsers. Inside the
	// Wails desktop WebView, assets are already served from memory and a service
	// worker cache can interfere with app updates.
	const shouldRegisterSW = browser && !isDesktopApp() && 'serviceWorker' in navigator;

	const { needRefresh, updateServiceWorker } = shouldRegisterSW
		? useRegisterSW({
				onRegistered(r: ServiceWorkerRegistration | undefined) {
					console.log('SW Registered:', r);
				},
				onRegisterError(error: Error | unknown) {
					console.error('SW error', error);
				}
			})
		: {
				needRefresh: writable(false),
				updateServiceWorker: (_reloadPage?: boolean) => Promise.resolve()
			};

	const { t } = useTranslation();
</script>

{#if $needRefresh}
	<div
		class="fixed bottom-6 right-6 bg-card frost-card text-card-foreground p-4 rounded-xl shadow-lg z-50 border border-border"
	>
		<p class="font-medium">{t('pwa.newVersion')}</p>
		<div class="flex gap-2 mt-4 justify-end">
			<Button variant="ghost" size="sm" onclick={() => ($needRefresh = false)}>
				{t('pwa.later')}
			</Button>
			<Button size="sm" onclick={() => updateServiceWorker(true)}>
				{t('pwa.reload')}
			</Button>
		</div>
	</div>
{/if}
