import { describe, expect, it } from 'vitest';
import {
	ApiError,
	type Dataset,
	type DatasetPrediction,
	type TrainingJSON,
	type TrainingOptions
} from '#lib/api.js';
import {
	activateErrorMessage,
	activationFailure,
	activationOf,
	activeVersionOf,
	predicting,
	toDatasets,
	toVersions
} from './live';
import { compare } from './models';

const CONFUSION = [
	[5, 0, 0],
	[0, 5, 0],
	[0, 0, 10]
];

const ALGORITHMS: TrainingOptions['algorithms'] = [
	{ id: 'svm', label: 'TF-IDF + SVM', features: 'TF-IDF', model: 'SVM' }
];

function training(over: Partial<TrainingJSON> = {}): TrainingJSON {
	return {
		id: 't1',
		dataset_id: 'd1',
		file_name: 'a.csv',
		annotation_run_id: 'r1',
		annotation_number: 2,
		algorithm: 'svm',
		library: 'sastrawi',
		preprocess: { caseFolding: true, cleanSymbols: true, stopwords: false, lemmatize: true },
		status: 'done',
		progress: 0,
		step: '',
		message: '',
		version: 1,
		is_active: false,
		activation: '',
		activation_progress: 0,
		activation_error: '',
		train: 80,
		test: 20,
		confusion: CONFUSION,
		error: '',
		created_at: '2026-12-01T00:00:00Z',
		finished_at: '2026-12-02T00:00:00Z',
		...over
	};
}

function dataset(over: Partial<Dataset> = {}): Dataset {
	return {
		id: 'd1',
		file_name: 'a.csv',
		size_bytes: 2048,
		rows: 100,
		skipped: 0,
		has_region: true,
		has_source: false,
		has_date: true,
		uploaded_by: null,
		created_at: '2026-12-01T10:00:00Z',
		prediction: null,
		...over
	};
}

const prediction = (over: Partial<DatasetPrediction> = {}): DatasetPrediction => ({
	status: 'done',
	error: '',
	total: 90,
	counts: { pos: 40, neu: 20, neg: 30 },
	skipped: 0,
	...over
});

describe('toVersions', () => {
	it('hanya yang selesai, versi terbesar dulu', () => {
		const got = toVersions(
			[
				training({ id: 'a', version: 1 }),
				training({ id: 'b', status: 'running', version: null, confusion: null }),
				training({ id: 'c', status: 'failed', version: null, confusion: null }),
				training({ id: 'd', version: 3 })
			],
			ALGORITHMS
		);
		expect(got.map((v) => v.version)).toEqual([3, 1]);
		expect(got[1]).toEqual({
			version: 1,
			algorithm: 'TF-IDF + SVM',
			model: 'SVM',
			lemmatize: true,
			datasetId: 'd1',
			annotationRunId: 'r1',
			source: 'a.csv · #2',
			trained: '2026-12-02',
			confusion: CONFUSION
		});
	});

	it('algoritma yang tidak dikenal memakai id-nya', () => {
		expect(toVersions([training({ algorithm: 'xgb' })], ALGORITHMS)[0]).toMatchObject({ algorithm: 'xgb', model: 'xgb' });
	});

	it('dataset sama tetapi hasil anotasi beda = tidak sebanding', () => {
		const [v3, v2, v1] = toVersions(
			[training({ version: 1 }), training({ version: 2 }), training({ version: 3, annotation_run_id: 'r9' })],
			ALGORITHMS
		);
		expect(compare(v2, v1).kind).toBe('same');
		expect(compare(v3, v1).kind).toBe('different');
	});
});

describe('activeVersionOf', () => {
	it('versi yang is_active, atau undefined', () => {
		expect(activeVersionOf([training(), training({ version: 2, is_active: true })])).toBe(2);
		expect(activeVersionOf([training()])).toBeUndefined();
	});
});

describe('toDatasets', () => {
	it('komposisi dari tebakan model aktif', () => {
		expect(toDatasets([dataset({ prediction: prediction() })], true)).toEqual([
			{
				id: 'd1',
				file: 'a.csv',
				rows: 100,
				sizeBytes: 2048,
				labels: 'done',
				labelsError: undefined,
				counts: { pos: 40, neu: 20, neg: 30 },
				hasRegion: true,
				uploaded: '2026-12-01'
			}
		]);
	});

	it('tanpa model aktif, menunggu giliran, berjalan, dan gagal: counts kosong', () => {
		const labels = (p: DatasetPrediction | null, hasActive: boolean) => {
			const { labels, labelsError, counts } = toDatasets([dataset({ prediction: p })], hasActive)[0];
			return { labels, labelsError, counts };
		};
		expect(labels(null, false)).toEqual({ labels: 'none' });
		expect(labels(null, true)).toEqual({ labels: 'running' });
		expect(labels(prediction({ status: 'running' }), true)).toEqual({ labels: 'running' });
		expect(labels(prediction({ status: 'failed', error: 'x' }), true)).toEqual({ labels: 'failed', labelsError: 'x' });
	});
});

describe('aktivasi', () => {
	const active = training({ is_active: true });

	it('activationOf & activationFailure', () => {
		const running = training({ version: 2, activation: 'running', activation_progress: 35 });
		expect(activationOf([active, running])).toEqual({ version: 2, progress: 35 });
		expect(activationOf([active])).toBeUndefined();
		expect(activationFailure([active, training({ version: 2, activation: 'failed', activation_error: 'a.csv: x' })])).toBe(
			'v2 gagal diaktifkan. a.csv: x'
		);
		expect(activationFailure([active])).toBe('');
	});

	it('predicting: aktivasi berjalan atau dataset belum ditebak model aktif', () => {
		const done = dataset({ prediction: prediction() });
		expect(predicting([done], [active])).toBe(false);
		expect(predicting([done, dataset()], [active])).toBe(true);
		expect(predicting([dataset()], [training()])).toBe(false);
		expect(predicting([dataset()], [training({ activation: 'running' })])).toBe(true);
		expect(predicting([dataset({ prediction: prediction({ status: 'failed' }) })], [active])).toBe(false);
	});
});

describe('activateErrorMessage', () => {
	it('kode dikenal, tak dikenal, dan server mati', () => {
		expect(activateErrorMessage(new ApiError(404, 'not_found', 'x'))).toBe(
			'Versi ini sudah tidak ada. Muat ulang halaman.'
		);
		expect(activateErrorMessage(new ApiError(401, 'unauthenticated', 'x'))).toBe('Sesi berakhir. Masuk lagi.');
		expect(activateErrorMessage(new ApiError(500, 'db_unavailable', 'x'))).toBe('Model gagal diaktifkan. Coba lagi.');
		expect(activateErrorMessage(new TypeError('fetch'))).toBe('Server tidak bisa dihubungi.');
	});
});
