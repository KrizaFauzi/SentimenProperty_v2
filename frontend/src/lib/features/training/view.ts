// Bentuk data bersama untuk tampilan halaman Training (desktop dan HP). Sumbernya bisa simulasi
// (TrainingSample) atau API (TrainingLive); komponen tampilan tidak tahu bedanya.
import type { PreviewItem } from '#lib/api.js';
import type { Counts } from '#lib/sentiment.js';
import type { ActiveModel, Preprocess, StepState, TrainingResult } from './training';

export type Option = { value: string; label: string };

export type PreviewState = 'loading' | 'ready' | 'error';

export type ViewProps = {
	datasetOptions: Option[];
	datasetId: string;
	/** Hasil anotasi; tanpa daftar (mode contoh) pemilihnya tidak ditampilkan. */
	runOptions?: Option[];
	runId: string;
	/** Pustaka bahasa; tanpa daftar (mode contoh) pemilihnya tidak ditampilkan. */
	libraryOptions?: Option[];
	libraryId: string;
	algorithmOptions: Option[];
	algorithmId: string;
	settings: Preprocess;
	/** Konfigurasi dikunci (training berjalan). */
	locked: boolean;
	canStart: boolean;
	hasData: boolean;
	rows: number;
	parts: { train: number; test: number };
	counts?: Counts;
	hasRegion: boolean;
	previewItems: PreviewItem[];
	previewState: PreviewState;
	onmore?: () => void;
	/** Kosong selama nomornya belum diberikan server (diberikan saat training selesai). */
	version?: number;
	steps: { label: string; state: StepState }[];
	progress: number;
	running: boolean;
	statusText: string;
	/** "Mulai training" atau "Latih ulang". */
	startLabel: string;
	summary?: string;
	onstart: () => void;
	oncancel: () => void;
	result?: TrainingResult;
	resultDescription: string;
	/** Mode contoh: angka simulasi dan perbandingan dengan model aktif contoh (HP). */
	prototype: boolean;
	compare?: { model: string; lemmatize: boolean; active: ActiveModel };
};
