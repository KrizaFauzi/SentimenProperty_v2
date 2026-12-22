import { describe, expect, it } from 'vitest';
import type { Pipeline } from '#lib/api.js';
import { links } from '#lib/links.js';
import { inProgress, nextStep, pendingText, sameData, sourceText } from './pipeline';

const ACTIVE = {
	version: 2,
	confusion: [
		[5, 0, 0],
		[0, 5, 0],
		[0, 0, 10]
	]
};

const at = (over: Partial<Pipeline> = {}): Pipeline => ({
	datasets: 1,
	annotations: 1,
	models: 1,
	active: ACTIVE,
	pending: 0,
	failed: 0,
	activating_version: null,
	...over
});

describe('nextStep', () => {
	it('mengikuti urutan unggah → anotasi → training → aktifkan', () => {
		const none = { active: null };
		expect(nextStep(at({ ...none, datasets: 0, annotations: 0, models: 0 })).href).toBe(links.uploadDataset);
		expect(nextStep(at({ ...none, annotations: 0, models: 0 })).href).toBe(links.annotation);
		expect(nextStep(at({ ...none, models: 0 })).href).toBe(links.training);
		expect(nextStep(at(none))).toMatchObject({ href: links.models, title: 'Belum ada model aktif' });
	});

	it('posisi tidak diketahui → unggah', () => {
		expect(nextStep(null).href).toBe(links.uploadDataset);
	});

	it('sedang menebak, gagal, dan aktif tanpa teks', () => {
		expect(nextStep(at({ active: null, activating_version: 3 })).title).toBe('Model v3 sedang menebak sentimen');
		expect(nextStep(at({ pending: 1 })).title).toBe('Model v2 sedang menebak sentimen');
		expect(nextStep(at({ failed: 1 })).title).toBe('Dataset gagal ditebak');
		expect(nextStep(at()).title).toBe('Tidak ada teks untuk ditampilkan');
	});
});

describe('sourceText & pendingText', () => {
	it('menyebut versi dan F1 makro', () => {
		expect(sourceText(at())).toBe('Ditebak model v2 · F1 makro 1,00');
		expect(sourceText(at({ active: null }))).toBe('');
		expect(sourceText(null)).toBe('');
	});

	it('menyebut dataset yang belum terhitung dan model pengganti', () => {
		expect(pendingText(at())).toBe('');
		expect(pendingText(null)).toBe('');
		expect(pendingText(at({ pending: 1, failed: 2, activating_version: 3 }))).toBe(
			'1 dataset sedang ditebak dan belum ikut terhitung. 2 dataset gagal ditebak dan tidak ikut terhitung. Model v3 sedang disiapkan; angka di sini masih dari v2.'
		);
	});
});

describe('inProgress & sameData', () => {
	it('berjalan selama ada tebakan atau aktivasi', () => {
		expect(inProgress(null)).toBe(false);
		expect(inProgress(at())).toBe(false);
		expect(inProgress(at({ pending: 1 }))).toBe(true);
		expect(inProgress(at({ active: null, activating_version: 1 }))).toBe(true);
	});

	it('data berubah saat model berganti atau dataset selesai ditebak', () => {
		expect(sameData(at({ activating_version: 3 }), at())).toBe(true);
		expect(sameData(at(), at({ active: { ...ACTIVE, version: 3 } }))).toBe(false);
		expect(sameData(at({ datasets: 2, pending: 1 }), at({ datasets: 2 }))).toBe(false);
		expect(sameData(at({ active: null }), at())).toBe(false);
	});
});
