import { describe, expect, it } from 'vitest';
import { formatMetric, split, testCounts } from '#lib/features/training/training.js';
import { ACTIVE_MODEL, NEXT_VERSION } from '#lib/features/training/sample-data.js';
import {
	activateWarning,
	checkCsv,
	compare,
	compareNote,
	datasetSummary,
	deleteWarning,
	itemOf,
	shownSamples,
	formatDate,
	formatDelta,
	metricsOf,
	parseCsv,
	rowsOf
} from './models';
import { ACTIVE_VERSION, DATASETS, MODELS } from './sample-data';

describe('activateWarning', () => {
	it('menyebut label dengan recall < 50%, tepat 50% tidak', () => {
		// v2 (Naive Bayes) dari data sungguhan: negatif 18/66, netral 2/66.
		const nb = [
			[18, 0, 48],
			[1, 2, 63],
			[0, 0, 329]
		];
		expect(activateWarning(2, nb)).toBe(
			'v2 hanya mengenali 18 dari 66 teks negatif dan 2 dari 66 teks netral pada data uji, jadi angka di dashboard bisa condong ke label lain.'
		);
		const ok = [
			[5, 5, 0],
			[0, 8, 2],
			[0, 0, 10]
		];
		expect(activateWarning(1, ok)).toBe('');
	});
});

const model = (v: number) => MODELS.find((m) => m.version === v)!;

describe('data contoh', () => {
	it('metrik tiap versi sesuai mockup (semua metrik dibulatkan sama)', () => {
		const expected: Record<number, string> = { 5: '0,86', 4: '0,86', 3: '0,80', 2: '0,75', 1: '0,65' };
		for (const m of MODELS) {
			const x = metricsOf(m.confusion);
			for (const k of ['accuracy', 'precision', 'recall', 'f1'] as const)
				expect(formatMetric(x[k]), `v${m.version} ${k}`).toBe(expected[m.version]);
		}
	});

	it('baris uji tiap versi = 20% dataset per label', () => {
		for (const m of MODELS) {
			const d = DATASETS.find((x) => x.id === m.datasetId)!;
			const t = testCounts(d.counts);
			expect(m.confusion.map((r) => r.reduce((a, b) => a + b, 0))).toEqual([t.neg, t.neu, t.pos]);
			expect(metricsOf(m.confusion).test).toBe(split(rowsOf(d)).test);
		}
		expect(metricsOf(model(2).confusion).test).toBe(370);
		expect(metricsOf(model(5).confusion).test).toBe(600);
	});

	it('ringkasan dataset: 3 dataset, 2 bisa dipetakan, 5.490 baris', () => {
		expect(datasetSummary(DATASETS.map(itemOf))).toEqual({ count: 3, mappable: 2, rows: 5490 });
		expect(datasetSummary([])).toEqual({ count: 0, mappable: 0, rows: 0 });
	});

	it('Training memakai model aktif dan versi berikutnya dari sini', () => {
		expect(ACTIVE_MODEL.version).toBe(ACTIVE_VERSION);
		expect(formatMetric(ACTIVE_MODEL.macroF1)).toBe('0,75');
		expect(NEXT_VERSION).toBe(6);
	});
});

describe('perbandingan dengan model aktif', () => {
	it('beda dataset = tidak sebanding; sama = selisih; diri sendiri; tanpa aktif', () => {
		expect(compare(model(5), model(2))).toEqual({ kind: 'different' });
		const same = compare(model(5), model(3));
		expect(same.kind).toBe('same');
		expect(compare(model(2), model(2))).toEqual({ kind: 'self' });
		expect(compare(model(5), undefined)).toEqual({ kind: 'none' });
		expect(compareNote(model(5), { kind: 'different' })).toBe(
			'Tidak sebanding: data uji berbeda. Angka di bawah hanya milik v5.'
		);
		expect(compareNote(model(5), same, 3)).toBe('Data uji sama dengan v3 (aktif), jadi bisa dibandingkan langsung.');
	});

	it('format selisih bertanda', () => {
		expect(formatDelta(0.0612)).toBe('+0,06');
		expect(formatDelta(-0.02)).toBe('−0,02');
		expect(formatDelta(0.001)).toBe('0,00');
	});
});

describe('peringatan hapus dataset', () => {
	it('menyebut versi model yang ikut terhapus', () => {
		expect(deleteWarning('tanpa-model', MODELS, 2)).toBe('Hasil anotasinya ikut terhapus.');
		expect(deleteWarning('ulasan', MODELS, 2)).toBe('Hasil anotasi dan 3 versi model (v5, v4, v3) ikut terhapus.');
		expect(deleteWarning('media-sosial', MODELS, 2)).toBe(
			'Hasil anotasi dan 1 versi model (v2) ikut terhapus, termasuk model aktif.'
		);
	});
});

describe('format & dev', () => {
	it('tanggal Indonesia', () => {
		expect(formatDate('2026-12-10')).toBe('10 Des 2026');
		expect(formatDate('2026-10-15', false)).toBe('15 Okt');
	});

	it('bawaan kosong; ?contoh (dev) mengisi; tanpa dataset tidak ada model', () => {
		const u = (q: string) => new URL(`http://x/dashboard/models?${q}`);
		expect(shownSamples(u(''), true)).toEqual({ models: false, datasets: false });
		expect(shownSamples(u('contoh'), false)).toEqual({ models: false, datasets: false });
		expect(shownSamples(u('contoh'), true)).toEqual({ models: true, datasets: true });
		expect(shownSamples(u('contoh&kosongkan=model'), true)).toEqual({ models: false, datasets: true });
		expect(shownSamples(u('contoh&kosongkan=dataset'), true)).toEqual({ models: false, datasets: false });
	});
});

describe('CSV unggahan', () => {
	it('memecah kutip, koma & baris baru di dalam kutip, CRLF, BOM', () => {
		expect(parseCsv('﻿teks,label\r\n"a, ""b""",positif\n"baris\nbaru",netral\n\n')).toEqual([
			['teks', 'label'],
			['a, "b"', 'positif'],
			['baris\nbaru', 'netral']
		]);
	});

	it('CSV tanpa label: hitung baris, kolom opsional, lewati teks kosong / tanggal tak valid', () => {
		expect(
			checkCsv('Teks,Daerah,Tanggal\nmacet,Sleman,2026-12-01\nnyaman,Bantul,kemarin\n,x,2026-12-01')
		).toEqual({ ok: true, rows: 1, hasRegion: true, hasSource: false, hasDate: true, skipped: 2 });
		expect(checkCsv('teks\na')).toEqual({
			ok: true,
			rows: 1,
			hasRegion: false,
			hasSource: false,
			hasDate: false,
			skipped: 0
		});
		expect(checkCsv('teks,sumber,label\na,Forum,positif')).toMatchObject({ ok: true, hasSource: true });
	});

	it('galat: kosong, kolom teks hilang, tanpa baris data, tanpa teks', () => {
		expect(checkCsv('')).toEqual({ ok: false, errors: ['File kosong.'] });
		expect(checkCsv('kalimat,label\na,b')).toEqual({ ok: false, errors: ['Kolom teks tidak ada di baris pertama.'] });
		expect(checkCsv('teks\n')).toEqual({ ok: false, errors: ['Belum ada baris data di bawah nama kolom.'] });
		expect(checkCsv('teks,daerah\n ,Sleman')).toEqual({ ok: false, errors: ['Tidak ada baris dengan teks.'] });
	});
});
