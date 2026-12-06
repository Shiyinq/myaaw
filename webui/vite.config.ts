import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';
import tailwindcss from '@tailwindcss/vite';
import { SvelteKitPWA } from '@vite-pwa/sveltekit';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit(),
		SvelteKitPWA({
			// The worker must resolve from the app root even on a directly loaded nested route.
			base: '/',
			registerType: 'prompt',
			strategies: 'injectManifest',
			srcDir: 'src',
			filename: 'service-worker.ts',
			injectRegister: 'auto',
			devOptions: {
				enabled: false,
				suppressWarnings: true,
				type: 'module'
			},
			// The static manifest is also served when the development worker is disabled.
			manifest: false,
			injectManifest: {
				globPatterns: [
					'client/**/*.{js,css,ico,png,svg,webp,webmanifest}',
					'client/myaaw-mascot/encre/{idle2,sleep}.gif',
					'prerendered/**/*.html'
				],
				globIgnores: ['**/myaaw-bloub/**']
			}
		})
	],
	build: {
		sourcemap: false
	}
});
