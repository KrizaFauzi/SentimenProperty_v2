import { defineConfig } from 'vitest/config';
import tailwindcss from '@tailwindcss/vite';
import { enhancedImages } from '@sveltejs/enhanced-img';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { loadEnv } from 'vite';
import { pinRealIp } from './src/lib/dev-proxy.js';

// .env di root repo (dipakai juga oleh backend & compose); variabel lingkungan yang sudah ada didahulukan.
const rootEnv = (mode: string) => loadEnv(mode, decodeURIComponent(new URL('..', import.meta.url).pathname), '');

export default defineConfig(({ mode }) => ({
	plugins: [
		tailwindcss(),
		// Harus sebelum sveltekit(): mengubah <enhanced:img> jadi <picture> AVIF/WebP + srcset.
		enhancedImages(),
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			adapter: adapter({ fallback: 'index.html' })
		})
	],
	server: {
		// Port sama dengan `make up` (FRONTEND_HOST_PORT, bawaan 3000): satu redirect URI Google untuk keduanya.
		// strictPort: gagal jelas bila port dipakai (mis. stack `make up` masih jalan), bukan pindah diam-diam.
		port: Number(rootEnv(mode).FRONTEND_HOST_PORT) || 3000,
		strictPort: true,
		proxy: {
			'/api': {
				target: 'http://localhost:8080',
				bypass: (req) => pinRealIp(req)
			}
		},
		allowedHosts: ['property-sentimen.kriza-project.my.id']
	},
	test: {
		expect: { requireAssertions: true },
		projects: [
			{
				extends: './vite.config.ts',
				test: {
					name: 'server',
					environment: 'node',
					include: ['src/**/*.{test,spec}.{js,ts}'],
					exclude: ['src/**/*.svelte.{test,spec}.{js,ts}']
				}
			}
		]
	}
}));
