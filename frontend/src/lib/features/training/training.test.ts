import { describe, expect, it } from 'vitest';
import { ACTIVE_MODEL, ALGORITHMS, DATASETS, DEFAULT_PREPROCESS, PREVIEW_TEXT } from './sample-data';
import {
	CLASSES,
	compareNote,
	configSummary,
	formatMetric,
	preprocessPreview,
	resultFromConfusion,
	simulateResult,
	split,
	stepState,
	testCounts,
	trainingSteps,
	type Preprocess
} from './training';

import { metricsOf } from '#lib/features/models/models.js';

const NONE: Preprocess = { caseFolding: false, cleanSymbols: false, stopwords: false, lemmatize: false };

describe('split', () => {
	it('membagi 80:20', () => {
		expect(split(3000)).toEqual({ train: 2400, test: 600 });
		expect(split(641)).toEqual({ train: 512, test: 129 });
	});

	it('data uji dibulatkan ke atas seperti sklearn', () => {
		expect(split(61)).toEqual({ train: 48, test: 13 });
		expect(split(15)).toEqual({ train: 12, test: 3 });
		expect(split(0)).toEqual({ train: 0, test: 0 });
	});
});

describe('preprocessPreview', () => {
	it('mengikuti mockup dengan pengaturan bawaan', () => {
		const out = preprocessPreview(PREVIEW_TEXT, DEFAULT_PREPROCESS);
		expect(out.map((t) => t.result)).toEqual([
			'akses', 'tidak', 'macet', 'tapi', 'setiap', 'hujan', 'jalan', 'depan', 'banjir', null, null
		]);
		expect(out.filter((t) => t.changed).map((t) => t.original)).toEqual([
			'Aksesnya', 'TIDAK', 'macet,', 'kebanjiran!', '@admin', 'https://contoh.id'
		]);
	});

	it('tanpa langkah aktif, kata tidak berubah', () => {
		expect(preprocessPreview(PREVIEW_TEXT, NONE).every((t) => !t.changed)).toBe(true);
	});

	it('stopword dibuang tetapi negasi tetap disimpan', () => {
		const out = preprocessPreview('tapi tidak bukan belum yang', { ...NONE, stopwords: true });
		expect(out.map((t) => t.result)).toEqual([null, 'tidak', 'bukan', 'belum', null]);
	});

	it('kata yang hanya tanda baca ikut dibuang', () => {
		expect(preprocessPreview('— !!', { ...NONE, cleanSymbols: true }).map((t) => t.result)).toEqual([
			null,
			null
		]);
	});

	it('teks kosong = tanpa kata', () => {
		expect(preprocessPreview('   ', DEFAULT_PREPROCESS)).toEqual([]);
	});
});

describe('stepState', () => {
	it('berpindah sesuai kemajuan', () => {
		expect([0, 1, 2, 3].map((i) => stepState(i, 4, 0))).toEqual(['pending', 'pending', 'pending', 'pending']);
		expect([0, 1, 2, 3].map((i) => stepState(i, 4, 0.6))).toEqual(['done', 'done', 'active', 'pending']);
		expect([0, 1, 2, 3].map((i) => stepState(i, 4, 1))).toEqual(['done', 'done', 'done', 'done']);
	});

	it('langkah memakai nama algoritma', () => {
		expect(trainingSteps(ALGORITHMS[0])).toEqual([
			'Preprocessing',
			'Ekstraksi fitur TF-IDF',
			'Melatih SVM',
			'Evaluasi pada data uji'
		]);
	});
});

describe('trainingSteps', () => {
	it('tanpa algoritma, langkah memakai nama umum', () => {
		expect(trainingSteps()).toEqual(['Preprocessing', 'Ekstraksi fitur', 'Melatih model', 'Evaluasi pada data uji']);
	});
});

describe('simulateResult', () => {
	it('jumlah teks uji per label sama dengan pembagian 20%', () => {
		for (const d of DATASETS) {
			const t = testCounts(d.counts);
			expect(t.neg + t.neu + t.pos).toBe(split(d.counts.neg + d.counts.neu + d.counts.pos).test);
		}
		expect(testCounts(DATASETS[0].counts)).toEqual({ neg: 184, neu: 202, pos: 214 });
	});

	it('matriks konfusi konsisten dengan metrik', () => {
		for (const d of DATASETS)
			for (const a of ALGORITHMS) {
				const r = simulateResult(d, a, DEFAULT_PREPROCESS, 5);
				const support = testCounts(d.counts);
				CLASSES.forEach((c, i) => {
					expect(r.confusion[i].reduce((x, y) => x + y, 0)).toBe(support[c]);
					expect(r.confusion[i].every((n) => n >= 0)).toBe(true);
				});
				expect(r.test).toBe(support.neg + support.neu + support.pos);
				expect(r.accuracy).toBeGreaterThan(0.5);
				expect(r.accuracy).toBeLessThan(1);
			}
	});

	it('deterministik dan preprocessing menaikkan akurasi', () => {
		const [d, a] = [DATASETS[0], ALGORITHMS[0]];
		expect(simulateResult(d, a, DEFAULT_PREPROCESS, 5)).toEqual(simulateResult(d, a, DEFAULT_PREPROCESS, 5));
		expect(simulateResult(d, a, NONE, 5).accuracy).toBeLessThan(
			simulateResult(d, a, DEFAULT_PREPROCESS, 5).accuracy
		);
	});

	it('format metrik Indonesia', () => {
		expect(formatMetric(0.8634)).toBe('0,86');
	});
});

describe('resultFromConfusion', () => {
	it('metriknya sama dengan metricsOf', () => {
		const confusion = [
			[159, 17, 8],
			[16, 164, 22],
			[6, 13, 195]
		];
		const r = resultFromConfusion(confusion, { version: 2, annotationRunId: 'a', algorithmId: 'svm' });
		const m = metricsOf(confusion);
		expect(r.accuracy).toBeCloseTo(m.accuracy);
		expect(r.macroF1).toBeCloseTo(m.f1);
		expect(r.test).toBe(m.test);
		expect(r).toMatchObject({ version: 2, annotationRunId: 'a', algorithmId: 'svm', confusion });
	});
});

describe('versi HP', () => {
	it('ringkasan konfigurasi', () => {
		expect(configSummary('ulasan_properti_contoh.csv', 'SVM', true)).toBe('ulasan_properti_contoh.csv · SVM · lemma ya');
	});

	it('perbandingan dengan model aktif', () => {
		const r = simulateResult(DATASETS[0], ALGORITHMS[0], DEFAULT_PREPROCESS, 5);
		expect(compareNote(r, ACTIVE_MODEL)).toBe('Tidak sebanding dengan v2 (aktif): data ujinya berbeda.');
		const same = { ...ACTIVE_MODEL, annotationRunId: r.annotationRunId, macroF1: r.macroF1 - 0.1 };
		expect(compareNote(r, same)).toBe('Lebih baik 0,10 F1 makro dari v2 (aktif) pada data uji yang sama.');
		expect(compareNote(r, { ...same, macroF1: r.macroF1 })).toBe('Setara dengan v2 (aktif) pada data uji yang sama.');
	});
});
