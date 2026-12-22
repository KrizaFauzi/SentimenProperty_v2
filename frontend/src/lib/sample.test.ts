import { describe, expect, it } from 'vitest';
import { isSampleMode, sampleParts } from './sample';

const PARTS = ['dataset', 'model'] as const;
const url = (q: string) => new URL(`http://x/dashboard/annotation${q}`);

describe('sampleParts', () => {
	it('production: tidak ada data contoh walau ada ?contoh', () => {
		expect(sampleParts(url('?contoh'), false, PARTS).size).toBe(0);
	});

	it('dev tanpa ?contoh: kosong (sama seperti belum ada data)', () => {
		expect(sampleParts(url(''), true, PARTS).size).toBe(0);
		expect(sampleParts(url('?kosongkan=model'), true, PARTS).size).toBe(0);
	});

	it('dev ?contoh: semua bagian terisi', () => {
		expect(sampleParts(url('?contoh'), true, PARTS)).toEqual(new Set(['dataset', 'model']));
	});

	it('dev ?contoh&kosongkan=: bagian terpilih dikosongkan, nama tak dikenal diabaikan', () => {
		expect(sampleParts(url('?contoh&kosongkan=model, lain'), true, PARTS)).toEqual(new Set(['dataset']));
	});
});

describe('isSampleMode', () => {
	it('hanya dev dengan ?contoh, walau semua bagian dikosongkan', () => {
		expect(isSampleMode(url('?contoh&kosongkan=dataset,model'), true)).toBe(true);
		expect(isSampleMode(url('?contoh'), false)).toBe(false);
		expect(isSampleMode(url(''), true)).toBe(false);
	});
});
