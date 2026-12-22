import { afterEach, describe, expect, it, vi } from 'vitest';
import { THEME_KEY, applyTheme, readStoredTheme, resolveTheme } from './theme';

afterEach(() => vi.unstubAllGlobals());

describe('resolveTheme', () => {
	it('memakai pilihan tersimpan lebih dulu', () => {
		expect(resolveTheme('dark', false)).toBe('dark');
		expect(resolveTheme('light', true)).toBe('light');
	});

	it('mengikuti preferensi sistem jika belum ada pilihan', () => {
		expect(resolveTheme(null, true)).toBe('dark');
		expect(resolveTheme(null, false)).toBe('light');
	});

	it('mengabaikan nilai tersimpan yang tidak dikenal', () => {
		expect(resolveTheme('ngawur', false)).toBe('light');
	});
});

describe('readStoredTheme', () => {
	it('mengembalikan null saat localStorage melempar error', () => {
		vi.stubGlobal('localStorage', {
			getItem: () => {
				throw new Error('diblokir');
			}
		});
		expect(readStoredTheme()).toBeNull();
	});

	it('membaca kunci tema', () => {
		vi.stubGlobal('localStorage', { getItem: (k: string) => (k === THEME_KEY ? 'dark' : null) });
		expect(readStoredTheme()).toBe('dark');
	});
});

describe('applyTheme', () => {
	it('tetap menerapkan tema walau localStorage tidak bisa ditulis', () => {
		const root = { dataset: {} as Record<string, string>, style: { colorScheme: '' } };
		vi.stubGlobal('document', { documentElement: root });
		vi.stubGlobal('localStorage', {
			setItem: () => {
				throw new Error('penuh');
			}
		});
		expect(() => applyTheme('dark')).not.toThrow();
		expect(root.dataset.theme).toBe('dark');
		expect(root.style.colorScheme).toBe('dark');
	});
});
