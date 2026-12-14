import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';
import tailwindcss from '@tailwindcss/vite';
import { SvelteKitPWA } from '@vite-pwa/sveltekit';

const controlPlaneTarget = (process.env.MYAAW_API_BASE_URL || 'http://localhost:16369').replace(
	/\/+$/,
	''
);
const wailsPort = Number(process.env.WAILS_VITE_PORT) || undefined;

function rewriteDevSetCookie(cookie: string): string {
	const withPath = /;\s*path=[^;]*/i.test(cookie)
		? cookie.replace(/;\s*path=[^;]*/i, '; Path=/api/')
		: `${cookie}; Path=/api/`;
	return withPath.replace(/;\s*secure(?=\s*;|$)/gi, '');
}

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
					'client/fonts/fraunces-brand.woff2',
					'client/myaaw-mascot/encre/{idle2,sleep}.gif',
					'prerendered/**/*.html'
				]
			}
		})
	],
	server: {
		...(wailsPort
			? {
					host: '127.0.0.1',
					port: wailsPort,
					strictPort: true
				}
			: {}),
		proxy: {
			'/api': {
				target: controlPlaneTarget,
				changeOrigin: true,
				rewrite: (path) => path.replace(/^\/api/, ''),
				configure: (proxy) => {
					proxy.on('proxyRes', (proxyRes) => {
						const setCookie = proxyRes.headers['set-cookie'];
						if (Array.isArray(setCookie)) {
							proxyRes.headers['set-cookie'] = setCookie.map(rewriteDevSetCookie);
						} else if (typeof setCookie === 'string') {
							proxyRes.headers['set-cookie'] = [rewriteDevSetCookie(setCookie)];
						}
					});
				}
			}
		}
	},
	build: {
		sourcemap: false
	}
});
