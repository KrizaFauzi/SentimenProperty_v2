// Data CONTOH halaman Model & Dataset (juga sumber daftar dataset & model aktif halaman Training).
// Belum ada backend model/dataset: angka ilustrasi, bukan hasil uji. Matriks konfusi dibuat agar
// akurasi, presisi, recall, dan F1 makro tiap versi sesuai mockup (dijaga unit test).
import type { ModelVersion, StoredDataset } from './models';

export const DATASETS: StoredDataset[] = [
	{
		id: 'ulasan',
		file: 'ulasan_properti_contoh.csv',
		counts: { neg: 920, neu: 1010, pos: 1070 },
		hasRegion: true,
		uploaded: '2026-11-20'
	},
	{
		id: 'media-sosial',
		file: 'media_sosial_okt.csv',
		counts: { neg: 650, neu: 600, pos: 600 },
		hasRegion: true,
		uploaded: '2026-11-02'
	},
	{
		id: 'forum-lama',
		file: 'forum_lama.csv',
		counts: { neg: 240, neu: 220, pos: 180 },
		hasRegion: false,
		uploaded: '2026-10-15'
	}
];

const VERSIONS: Omit<ModelVersion, 'annotationRunId' | 'source'>[] = [
	{
		version: 5,
		algorithm: 'TF-IDF + SVM',
		model: 'SVM',
		lemmatize: true,
		datasetId: 'ulasan',
		trained: '2026-12-10',
		confusion: [
			[159, 17, 8],
			[16, 164, 22],
			[6, 13, 195]
		]
	},
	{
		version: 4,
		algorithm: 'TF-IDF + SVM',
		model: 'SVM',
		lemmatize: true,
		datasetId: 'ulasan',
		trained: '2026-12-05',
		confusion: [
			[158, 19, 7],
			[14, 174, 14],
			[9, 21, 184]
		]
	},
	{
		version: 3,
		algorithm: 'TF-IDF + SVM',
		model: 'SVM',
		lemmatize: false,
		datasetId: 'ulasan',
		trained: '2026-11-22',
		confusion: [
			[147, 26, 11],
			[20, 162, 20],
			[12, 31, 171]
		]
	},
	{
		version: 2,
		algorithm: 'TF-IDF + Regresi Logistik',
		model: 'Regresi Logistik',
		lemmatize: true,
		datasetId: 'media-sosial',
		trained: '2026-11-04',
		confusion: [
			[98, 23, 9],
			[15, 90, 15],
			[9, 21, 90]
		]
	},
	{
		version: 1,
		algorithm: 'TF-IDF + Naive Bayes',
		model: 'Naive Bayes',
		lemmatize: false,
		datasetId: 'forum-lama',
		trained: '2026-10-17',
		confusion: [
			[31, 12, 5],
			[8, 29, 7],
			[3, 10, 23]
		]
	}
];

/**
 * Terbaru dulu. Baris uji = 20% dataset per label (sama dengan pembagian halaman Training). Tiap dataset contoh
 * dianggap punya satu hasil anotasi, jadi id-nya = id dataset.
 */
export const MODELS: ModelVersion[] = VERSIONS.map((m) => ({
	...m,
	annotationRunId: m.datasetId,
	source: DATASETS.find((d) => d.id === m.datasetId)?.file ?? m.datasetId
}));

/** Versi yang aktif saat halaman dibuka. */
export const ACTIVE_VERSION = 2;

/** Tanggal data contoh ("per 10 Des 2026"). */
export const AS_OF = '2026-12-10';
