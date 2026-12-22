import { describe, expect, it } from 'vitest';
import { ApiError, type TrainingJSON, type TrainingSource, type TrainingSourceRun } from '#lib/api.js';
import {
	countsOf,
	initialRunId,
	liveStatusText,
	liveStepState,
	restoreTarget,
	resultFromApi,
	runLabel,
	stepIndex,
	TRAIN_STEP_KEYS,
	trainingErrorMessage
} from './live';
import { metricsOf } from '#lib/features/models/models.js';

const NO_PRE = { caseFolding: true, cleanSymbols: true, stopwords: true, lemmatize: false };

function sourceRun(over: Partial<TrainingSourceRun> = {}): TrainingSourceRun {
	return {
		id: 'r1',
		number: 1,
		model_repo: 'crypter70/IndoBERT',
		finished_at: '2026-05-01T00:00:00Z',
		pos: 3,
		neu: 2,
		neg: 1,
		...over
	};
}

function source(runs: TrainingSourceRun[]): TrainingSource {
	return { dataset_id: 'd1', file_name: 'a.csv', has_region: true, runs };
}

function training(over: Partial<TrainingJSON> = {}): TrainingJSON {
	return {
		id: 't1',
		dataset_id: 'd1',
		file_name: 'a.csv',
		annotation_run_id: 'r1',
		annotation_number: 1,
		algorithm: 'svm',
		library: 'sastrawi',
		preprocess: NO_PRE,
		status: 'running',
		progress: 0,
		step: '',
		message: '',
		version: null,
		is_active: false,
		activation: '',
		activation_progress: 0,
		activation_error: '',
		train: 80,
		test: 20,
		confusion: null,
		error: '',
		created_at: '2026-05-01T00:00:00Z',
		finished_at: null,
		...over
	};
}

describe('initialRunId', () => {
	it('kosong tanpa sumber atau tanpa hasil', () => {
		expect(initialRunId(undefined)).toBe('');
		expect(initialRunId(source([]))).toBe('');
	});

	it('memilih yang terbaru (runs[0])', () => {
		expect(initialRunId(source([sourceRun({ id: 'baru' }), sourceRun({ id: 'lama' })]))).toBe('baru');
	});
});

describe('countsOf', () => {
	it('mengambil pos/neu/neg', () => {
		expect(countsOf(sourceRun({ pos: 5, neu: 6, neg: 7 }))).toEqual({ pos: 5, neu: 6, neg: 7 });
	});
});

describe('stepIndex', () => {
	it('memetakan kunci ke 4 langkah kartu', () => {
		expect(TRAIN_STEP_KEYS.map(stepIndex)).toEqual([0, 1, 2, 3, 3]);
	});

	it('kunci kosong jadi 0; kunci tak dikenal (impor ulang) jadi langkah terakhir', () => {
		expect(stepIndex('')).toBe(0);
		expect(stepIndex('mengimpor hasil')).toBe(3);
		expect(stepIndex('xyz')).toBe(3);
	});
});

describe('restoreTarget', () => {
	const srcs = [source([sourceRun({ id: 'r1' }), sourceRun({ id: 'r2', number: 2 })])];

	it('tanpa training: tidak ada apa-apa', () => {
		expect(restoreTarget([], srcs)).toEqual({ startedId: '' });
	});

	it('yang berjalan menang atas yang terbaru', () => {
		const list = [
			training({ id: 'baru', status: 'done', annotation_run_id: 'r1' }),
			training({ id: 'jalan', annotation_run_id: 'r2' })
		];
		const got = restoreTarget(list, srcs);
		expect(got.startedId).toBe('');
		expect(got.selection).toEqual({ datasetId: 'd1', runId: 'r2', training: list[1] });
	});

	it('tanpa yang berjalan: training terbaru (galat atau hasil) dipulihkan', () => {
		const list = [
			training({ id: 'gagal', status: 'failed', annotation_run_id: 'r2' }),
			training({ id: 'lama', status: 'done', annotation_run_id: 'r1' })
		];
		const got = restoreTarget(list, srcs);
		expect(got.startedId).toBe('gagal');
		expect(got.selection).toEqual({ datasetId: 'd1', runId: 'r2', training: list[0] });
	});

	it('hasil anotasi terbaru sudah tidak ada: pilihan tidak berubah', () => {
		const list = [training({ id: 'baru', status: 'done', annotation_run_id: 'hilang' })];
		expect(restoreTarget(list, srcs)).toEqual({ startedId: 'baru' });
	});

	it('berjalan tapi hasil anotasinya hilang: tanpa pilihan', () => {
		const list = [training({ annotation_run_id: 'hilang' })];
		expect(restoreTarget(list, srcs)).toEqual({ startedId: '' });
	});
});

describe('liveStepState', () => {
	it('done: semua langkah selesai', () => {
		const t = training({ status: 'done', step: 'save' });
		expect([0, 1, 2, 3].map((i) => liveStepState(i, t))).toEqual(['done', 'done', 'done', 'done']);
	});

	it('running: sebelum selesai, sama aktif, sesudah menunggu', () => {
		const t = training({ step: 'fit' });
		expect([0, 1, 2, 3].map((i) => liveStepState(i, t))).toEqual(['done', 'done', 'active', 'pending']);
	});

	it('save mengaktifkan langkah Evaluasi', () => {
		const t = training({ step: 'save' });
		expect(liveStepState(3, t)).toBe('active');
		expect(liveStepState(2, t)).toBe('done');
	});

	it('antre (tanpa step): langkah pertama aktif', () => {
		expect([0, 1].map((i) => liveStepState(i, training()))).toEqual(['active', 'pending']);
	});

	it('failed: yang sudah lewat tetap done, sisanya menunggu', () => {
		const t = training({ status: 'failed', step: 'features' });
		expect([0, 1, 2].map((i) => liveStepState(i, t))).toEqual(['done', 'pending', 'pending']);
	});
});

describe('liveStatusText', () => {
	it('belum ada training', () => {
		expect(liveStatusText(undefined)).toBe('Siap dimulai.');
	});

	it('antre: step kosong', () => {
		expect(liveStatusText(training())).toBe('Menunggu antrean.');
	});

	it('berjalan memakai nama langkah dan model', () => {
		const t = training({ progress: 62, step: 'fit' });
		expect(liveStatusText(t, 'SVM')).toBe('Berjalan · 62% · Melatih SVM');
		expect(liveStatusText(t)).toBe('Berjalan · 62% · Melatih model');
		expect(liveStatusText(training({ progress: 10, step: 'preprocess' }))).toBe('Berjalan · 10% · Preprocessing');
		expect(liveStatusText(training({ progress: 100, step: 'mengimpor hasil' }))).toBe(
			'Berjalan · 100% · Mengimpor hasil'
		);
		expect(liveStatusText(training({ progress: 45, step: 'features' }))).toBe(
			'Berjalan · 45% · Ekstraksi fitur TF-IDF'
		);
		expect(liveStatusText(training({ progress: 97, step: 'save' }))).toBe(
			'Berjalan · 97% · Evaluasi pada data uji'
		);
	});

	it('selesai: belum aktif, atau sudah diaktifkan di Model & Dataset', () => {
		expect(liveStatusText(training({ status: 'done', version: 4 }))).toBe('Selesai. Model v4 disimpan, belum aktif.');
		expect(liveStatusText(training({ status: 'done', version: 4, is_active: true }))).toBe(
			'Selesai. Model v4 disimpan dan aktif.'
		);
	});

	it('gagal: pesan server', () => {
		expect(liveStatusText(training({ status: 'failed', error: 'Training gagal: Model tidak bisa disimpan.' }))).toBe(
			'Training gagal: Model tidak bisa disimpan.'
		);
	});
});

describe('resultFromApi', () => {
	const confusion = [
		[159, 17, 8],
		[16, 164, 22],
		[6, 13, 195]
	];

	it('menghitung metrik dari confusion', () => {
		const r = resultFromApi(training({ status: 'done', version: 3, confusion, algorithm: 'nb' }));
		const m = metricsOf(confusion);
		expect(r.version).toBe(3);
		expect(r.active).toBe(false);
		expect(resultFromApi(training({ status: 'done', confusion, is_active: true })).active).toBe(true);
		expect(r.annotationRunId).toBe('r1');
		expect(r.algorithmId).toBe('nb');
		expect(r.accuracy).toBeCloseTo(m.accuracy);
		expect(r.macroF1).toBeCloseTo(m.f1);
		expect(r.test).toBe(m.test);
		expect(r.perClass.neg.support).toBe(184);
	});

	it('tanpa confusion: matriks nol', () => {
		const r = resultFromApi(training());
		expect(r.test).toBe(0);
		expect(r.accuracy).toBe(0);
	});
});

describe('trainingErrorMessage', () => {
	const api = (code: string, message = 'pesan server') => new ApiError(409, code, message);

	it('pesan server didahulukan', () => {
		expect(trainingErrorMessage(api('busy'))).toBe('pesan server');
		expect(trainingErrorMessage(api('too_few_texts', 'Tiap label butuh minimal 10 teks.'))).toBe(
			'Tiap label butuh minimal 10 teks.'
		);
		expect(trainingErrorMessage(api('xx', 'Dataset hilang'))).toBe('Dataset hilang');
	});

	it('pesan kosong memakai teks tetap menurut kode', () => {
		expect(trainingErrorMessage(api('busy', ''))).toBe('Sedang ada training lain. Tunggu sampai selesai.');
		expect(trainingErrorMessage(api('too_few_texts', ''))).toContain('minimal 10');
		expect(trainingErrorMessage(api('not_running', ''))).toBe('Training sudah tidak berjalan.');
	});

	it('bukan ApiError atau kode tak dikenal tanpa pesan', () => {
		expect(trainingErrorMessage(new Error('x'))).toBe('Training tidak bisa dimulai.');
		expect(trainingErrorMessage(api('xx', ''))).toBe('Training tidak bisa dimulai.');
	});
});

describe('runLabel', () => {
	it('nomor, model, dan tanggal', () => {
		const label = runLabel(sourceRun({ number: 2, finished_at: '2026-05-01T12:00:00Z' }));
		expect(label).toMatch(/^#2 · crypter70\/IndoBERT · .*2026$/);
	});

	it('tanpa tanggal', () => {
		expect(runLabel(sourceRun({ finished_at: null }))).toBe('#1 · crypter70/IndoBERT');
	});
});
