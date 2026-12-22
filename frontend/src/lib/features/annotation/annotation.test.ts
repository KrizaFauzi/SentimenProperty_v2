import { describe, expect, it } from 'vitest';
import { texts } from '#lib/features/dashboard/sample-data.js';
import {
	annotationCounts,
	filterAnnotations,
	mapLabel,
	runsFor,
	simulateAnnotation,
	type AnnotatedText,
	type AnnotationRun,
	type Annotator
} from './annotation';

const A3: Annotator = {
	id: 'a3',
	repo: 'x/a3',
	labels: { positive: 'pos', neutral: 'neu', negative: 'neg' },
	agreement: 1,
	durationMs: 1
};
const A2: Annotator = {
	id: 'a2',
	repo: 'x/a2',
	labels: { LABEL_0: 'neg', LABEL_1: 'pos' },
	agreement: 0.8,
	durationMs: 1
};

const run = (datasetId: string, number: number): AnnotationRun => ({
	id: `${datasetId}-${number}`,
	datasetId,
	annotatorId: 'a3',
	number,
	created: '2026-12-15',
	counts: { pos: 0, neu: 0, neg: 0 },
	skipped: 0,
	rows: []
});

const row = (id: number, text: string, kind: AnnotatedText['kind']): AnnotatedText => ({
	id,
	regionId: 'gresik',
	source: 'Forum',
	date: '2026-12-01',
	text,
	rawLabel: 'x',
	score: 0.9,
	kind
});

describe('mapLabel', () => {
	it('label dikenal dipetakan, tak dikenal undefined', () => {
		expect(mapLabel(A3, 'negative')).toBe('neg');
		expect(mapLabel(A2, 'LABEL_9')).toBeUndefined();
	});
});

describe('simulateAnnotation', () => {
	it('deterministik, agreement 1 = sentimen contoh, jumlah konsisten', () => {
		const r1 = simulateAnnotation(texts, A3, 'ulasan', 1, '2026-12-15');
		expect(simulateAnnotation(texts, A3, 'ulasan', 1, '2026-12-15')).toEqual(r1);
		expect(r1.rows.every((r, i) => r.kind === texts[i].kind)).toBe(true);
		expect(r1.counts.pos + r1.counts.neu + r1.counts.neg + r1.skipped).toBe(texts.length);
		expect(r1.rows.every((r) => r.score >= 0.5 && r.score <= 0.99)).toBe(true);
		expect(r1.rows.every((r) => mapLabel(A3, r.rawLabel) === r.kind)).toBe(true);
		expect(r1).toMatchObject({ id: 'ulasan-1', annotatorId: 'a3', number: 1 });
	});

	it('model 2 kelas tidak pernah netral dan tidak melewati baris', () => {
		const r2 = simulateAnnotation(texts, A2, 'ulasan', 2, '2026-12-15');
		expect(r2.counts.neu).toBe(0);
		expect(r2.skipped).toBe(0);
		expect(r2.rows).toHaveLength(texts.length);
	});

	it('agreement < 1 menghasilkan sebagian label berbeda dari contoh', () => {
		const r = simulateAnnotation(texts, { ...A3, agreement: 0.5 }, 'ulasan', 1, '2026-12-15');
		expect(r.rows.some((x, i) => x.kind !== texts[i].kind)).toBe(true);
	});
});

describe('runsFor', () => {
	const runs = [run('ulasan', 1), run('media-sosial', 1), run('ulasan', 2)];

	it('terbaru dulu, dataset tanpa run = []', () => {
		expect(runsFor(runs, 'ulasan').map((r) => r.id)).toEqual(['ulasan-2', 'ulasan-1']);
		expect(runsFor(runs, 'forum-lama')).toEqual([]);
	});
});

describe('filterAnnotations & annotationCounts', () => {
	const rows = [
		row(1, 'Jalan kebanjiran tiap hujan', 'neg'),
		row(2, 'Banjir sudah jarang', 'pos'),
		row(3, 'Harga tanah naik', 'neu')
	];

	it('query di-trim dan tanpa beda besar-kecil; kind menyaring', () => {
		expect(filterAnnotations(rows, { query: '  BANJIR ' }).map((r) => r.id)).toEqual([1, 2]);
		expect(filterAnnotations(rows, { query: 'banjir', kind: 'pos' }).map((r) => r.id)).toEqual([2]);
		expect(filterAnnotations(rows, {})).toHaveLength(3);
	});

	it('jumlah mengikuti query, bukan tab sentimen', () => {
		expect(annotationCounts(rows, 'banjir')).toEqual({ all: 2, pos: 1, neu: 0, neg: 1 });
		expect(annotationCounts(rows)).toEqual({ all: 3, pos: 1, neu: 1, neg: 1 });
	});
});

describe('data contoh', () => {
	it('forum-lama tanpa hasil, annotator dikenal', async () => {
		const { ANNOTATORS, SAMPLE_RUNS } = await import('./sample-data');
		expect(runsFor(SAMPLE_RUNS, 'forum-lama')).toEqual([]);
		expect(runsFor(SAMPLE_RUNS, 'ulasan').map((r) => r.number)).toEqual([2, 1]);
		const ids = new Set(ANNOTATORS.map((a) => a.id));
		expect(SAMPLE_RUNS.every((r) => ids.has(r.annotatorId))).toBe(true);
		expect(ANNOTATORS.map((a) => a.id)).toEqual(['roberta', 'indobert', 'smsa']);
	});

	it('loadAnnotation: bawaan kosong, data contoh hanya untuk bagian yang diisi', async () => {
		const { loadAnnotation } = await import('./data');
		const none = loadAnnotation(new Set());
		expect(none.datasets).toEqual([]);
		expect(none.annotators).toEqual([]);
		expect(none.runs).toEqual([]);
		const full = loadAnnotation(new Set(['dataset', 'model']));
		expect(full.datasets.length).toBeGreaterThan(0);
		expect(full.runs.length).toBe(3);
		const noModel = loadAnnotation(new Set(['dataset']));
		expect(noModel.annotators).toEqual([]);
		expect(noModel.runs.length).toBe(3);
	});
});
