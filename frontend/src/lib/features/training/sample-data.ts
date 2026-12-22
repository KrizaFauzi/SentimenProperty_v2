// Data CONTOH halaman Training. Belum ada backend dataset/model: algoritma ditulis tetap di sini;
// dataset, model aktif, dan nomor versi berikutnya diambil dari data contoh Model & Dataset.
// Halaman menyebut "Prototipe".
import { metricsOf } from '#lib/features/models/models.js';
import {
	ACTIVE_VERSION,
	DATASETS as STORED_DATASETS,
	MODELS
} from '#lib/features/models/sample-data.js';
import type { ActiveModel, Algorithm, Dataset, Preprocess } from './training';

/** Dataset tersimpan = daftar di halaman Model & Dataset (satu sumber). */
export const DATASETS: Dataset[] = STORED_DATASETS;

export const ALGORITHMS: Algorithm[] = [
	{ id: 'svm', label: 'TF-IDF + SVM', features: 'TF-IDF', model: 'SVM', base: 0.84, durationMs: 6000 },
	{
		id: 'nb',
		label: 'TF-IDF + Naive Bayes',
		features: 'TF-IDF',
		model: 'Naive Bayes',
		base: 0.8,
		durationMs: 4500
	},
	{
		id: 'logreg',
		label: 'TF-IDF + Regresi Logistik',
		features: 'TF-IDF',
		model: 'Regresi Logistik',
		base: 0.83,
		durationMs: 5000
	},
	{
		id: 'indobert',
		label: 'IndoBERT (fine-tuning)',
		features: 'token IndoBERT',
		model: 'IndoBERT',
		base: 0.89,
		durationMs: 9000
	}
];

/** Bawaan sesuai mockup: stopword tidak dihapus. */
export const DEFAULT_PREPROCESS: Preprocess = {
	caseFolding: true,
	cleanSymbols: true,
	stopwords: false,
	lemmatize: true
};

/** Versi berikutnya setelah riwayat di Model & Dataset (v1–v5 → v6). */
export const NEXT_VERSION = Math.max(0, ...MODELS.map((m) => m.version)) + 1;

export const PREVIEW_TEXT =
	'Aksesnya TIDAK macet, tapi setiap hujan jalan depan kebanjiran! @admin https://contoh.id';

const active = MODELS.find((m) => m.version === ACTIVE_VERSION)!;

/** Model yang sedang aktif (contoh, dari Model & Dataset). Dievaluasi di dataset lain, jadi tidak sebanding
 * dengan hasil baru dari dataset pertama. */
export const ACTIVE_MODEL: ActiveModel = {
	version: active.version,
	model: active.model,
	macroF1: metricsOf(active.confusion).f1,
	lemmatize: active.lemmatize,
	annotationRunId: active.datasetId
};
