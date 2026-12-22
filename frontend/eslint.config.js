// ESLint: aturan kualitas & kebenaran kode, bukan format (proyek tidak memakai Prettier).
// Jalankan: `bun run lint` (atau `make lint` di container).
import js from '@eslint/js';
import ts from 'typescript-eslint';
import svelte from 'eslint-plugin-svelte';
import globals from 'globals';

export default ts.config(
	{ ignores: ['build/', '.svelte-kit/', 'node_modules/'] },
	js.configs.recommended,
	ts.configs.recommended,
	svelte.configs.recommended,
	{
		languageOptions: {
			globals: { ...globals.browser, ...globals.node },
			parserOptions: {
				// Typed linting: dibutuhkan aturan Promise di bawah.
				projectService: true,
				tsconfigRootDir: import.meta.dirname,
				extraFileExtensions: ['.svelte']
			}
		}
	},
	{
		files: ['**/*.svelte', '**/*.svelte.ts', '**/*.svelte.js'],
		languageOptions: {
			parserOptions: { parser: ts.parser, svelteConfig: { compilerOptions: { runes: true } } }
		}
	},
	{
		rules: {
			// Promise yang lupa di-await / ditangani.
			'@typescript-eslint/no-floating-promises': 'error',
			'@typescript-eslint/no-misused-promises': ['error', { checksVoidReturn: { attributes: false } }],
			// Variabel berawalan _ sengaja tidak dipakai.
			'@typescript-eslint/no-unused-vars': [
				'error',
				{ argsIgnorePattern: '^_', varsIgnorePattern: '^_', caughtErrorsIgnorePattern: '^_' }
			],
			// TypeScript sudah memeriksa nama yang tidak terdefinisi.
			'no-undef': 'off',
			// Semua URL lewat `links.ts` dan aplikasi tanpa base path, jadi resolve() tidak menambah apa-apa.
			'svelte/no-navigation-without-resolve': 'off',
			// `{' '}` dipakai sengaja untuk spasi di antara elemen inline yang tidak boleh hilang.
			'svelte/no-useless-mustaches': 'off'
		}
	},
	{
		// File konfigurasi JS di luar tsconfig: tanpa typed linting.
		files: ['**/*.js'],
		ignores: ['src/**'],
		...ts.configs.disableTypeChecked
	}
);
