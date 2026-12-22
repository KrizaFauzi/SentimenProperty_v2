import { describe, expect, it } from 'vitest';
import { LABEL_CHOICES, initialLabelMap, labelMapProblem } from './label-map';

describe('initialLabelMap', () => {
	it('memakai pemetaan tersimpan, lalu tebakan, lalu kosong', () => {
		expect(initialLabelMap(['POSITIVE', 'LABEL_1'], {})).toEqual({ POSITIVE: 'pos', LABEL_1: undefined });
		expect(initialLabelMap(['POSITIVE'], { POSITIVE: 'ignore' })).toEqual({ POSITIVE: 'ignore' });
	});

	it('mengabaikan isian tersimpan untuk label yang sudah tidak ada', () => {
		expect(initialLabelMap(['negative'], { POSITIVE: 'pos' })).toEqual({ negative: 'neg' });
	});
});

describe('labelMapProblem', () => {
	it('meminta semua label diisi', () => {
		expect(labelMapProblem(['A', 'B'], { A: 'pos' })).toBe('Pilih sentimen untuk setiap label model.');
	});

	it('menolak bila semua diabaikan', () => {
		expect(labelMapProblem(['A'], { A: 'ignore' })).toBe('Minimal satu label harus dipetakan ke sentimen.');
	});

	it('lolos bila lengkap', () => {
		expect(labelMapProblem(['A', 'B'], { A: 'pos', B: 'ignore' })).toBeUndefined();
	});

	it('model tanpa label dianggap belum lengkap', () => {
		expect(labelMapProblem([], {})).toBe('Minimal satu label harus dipetakan ke sentimen.');
	});
});

it('pilihan berurutan Positif, Netral, Negatif, Abaikan', () => {
	expect(LABEL_CHOICES.map((c) => c.label)).toEqual(['Positif', 'Netral', 'Negatif', 'Abaikan']);
});
