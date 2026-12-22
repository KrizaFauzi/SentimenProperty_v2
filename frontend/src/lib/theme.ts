// Tema terang/gelap. Skrip inline di app.html memakai logika yang sama agar
// halaman tidak berkedip terang sebelum Svelte berjalan: ubah keduanya bersamaan.

export type Theme = 'light' | 'dark';

export const THEME_KEY = 'sp-theme';

export function resolveTheme(stored: string | null, prefersDark: boolean): Theme {
	if (stored === 'light' || stored === 'dark') return stored;
	return prefersDark ? 'dark' : 'light';
}

export function readStoredTheme(): string | null {
	try {
		return localStorage.getItem(THEME_KEY);
	} catch {
		return null;
	}
}

export function currentTheme(): Theme {
	return document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light';
}

export function applyTheme(theme: Theme): void {
	const root = document.documentElement;
	root.dataset.theme = theme;
	root.style.colorScheme = theme;
	try {
		localStorage.setItem(THEME_KEY, theme);
	} catch {
		// Mode privat / storage diblokir: tema tetap berlaku untuk sesi ini.
	}
}
