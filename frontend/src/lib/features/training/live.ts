// Penerjemah data API training ke tampilan halaman Training (mode sungguhan).
import { ApiError, type TrainingJSON, type TrainingSource, type TrainingSourceRun } from '#lib/api.js';
import type { Counts } from '#lib/sentiment.js';
import {
	resultFromConfusion,
	trainingSteps,
	type Algorithm,
	type StepState,
	type TrainingResult
} from './training';

/** Hasil anotasi yang dipilih pertama kali: yang terbaru (`runs[0]`), atau kosong. */
export const initialRunId = (source: TrainingSource | undefined): string => source?.runs[0]?.id ?? '';

export type RestoreTarget = {
	/** Training yang kartunya ditampilkan setelah muat ulang ('' = hanya yang berjalan, bila ada). */
	startedId: string;
	/** Pilihan dataset + hasil anotasi yang dipulihkan; kosong = pilihan tidak berubah. */
	selection?: { datasetId: string; runId: string; training: TrainingJSON };
};

/**
 * Setelah halaman dimuat: yang berjalan menang; bila tidak ada, training terbaru (`trainings` terbaru dulu) supaya
 * hasil/galatnya tetap terlihat. Pilihan hanya dipulihkan bila hasil anotasinya masih ada di `sources`.
 */
export function restoreTarget(trainings: TrainingJSON[], sources: TrainingSource[]): RestoreTarget {
	const running = trainings.find((t) => t.status === 'running');
	const target = running ?? trainings[0];
	if (!target) return { startedId: '' };
	const startedId = running ? '' : target.id;
	const src = sources.find((s) => s.runs.some((r) => r.id === target.annotation_run_id));
	if (!src) return { startedId };
	return { startedId, selection: { datasetId: src.dataset_id, runId: target.annotation_run_id, training: target } };
}

export const countsOf = (run: TrainingSourceRun): Counts => ({ pos: run.pos, neu: run.neu, neg: run.neg });

/** Kunci langkah progres worker, berurutan. */
export const TRAIN_STEP_KEYS = ['preprocess', 'features', 'fit', 'evaluate', 'save'] as const;

/** Pesan Go saat mengimpor hasil dari worker (progres 100); bukan kunci langkah worker. */
export const IMPORT_STEP = 'mengimpor hasil';

/**
 * Indeks langkah kartu (0–3). `save` = Evaluasi; kunci kosong = langkah pertama; kunci lain yang tak dikenal
 * (mis. "mengimpor hasil" saat Go mengulang impor) = langkah terakhir.
 */
export function stepIndex(step: string): number {
	switch (step) {
		case '':
		case 'preprocess':
			return 0;
		case 'features':
			return 1;
		case 'fit':
			return 2;
		case 'evaluate':
		case 'save':
			return 3;
		default:
			return 3;
	}
}

export function liveStepState(i: number, t: TrainingJSON): StepState {
	if (t.status === 'done') return 'done';
	const current = stepIndex(t.step);
	if (i < current) return 'done';
	if (i === current) return t.status === 'running' ? 'active' : 'pending';
	return 'pending';
}

/** Teks status kartu Training. `model` = nama tampilan model untuk "Melatih <model>". */
export function liveStatusText(t: TrainingJSON | undefined, model?: string): string {
	if (!t) return 'Siap dimulai.';
	if (t.status === 'failed') return t.error;
	if (t.status === 'done')
		return `Selesai. Model${t.version === null ? '' : ` v${t.version}`} disimpan${t.is_active ? ' dan aktif' : ', belum aktif'}.`;
	if (!t.step) return 'Menunggu antrean.';
	if (t.step === IMPORT_STEP) return `Berjalan · ${t.progress}% · Mengimpor hasil`;
	const algo: Algorithm = { id: '', label: '', features: 'TF-IDF', model: model ?? 'model', base: 0, durationMs: 0 };
	return `Berjalan · ${t.progress}% · ${trainingSteps(algo)[stepIndex(t.step)]}`;
}

export function resultFromApi(t: TrainingJSON): TrainingResult {
	const result = resultFromConfusion(
		t.confusion ?? [
			[0, 0, 0],
			[0, 0, 0],
			[0, 0, 0]
		],
		{ version: t.version ?? 0, annotationRunId: t.annotation_run_id, algorithmId: t.algorithm }
	);
	return { ...result, active: t.is_active };
}

const FALLBACK = 'Training tidak bisa dimulai.';

const MESSAGES: Record<string, string> = {
	busy: 'Sedang ada training lain. Tunggu sampai selesai.',
	too_few_texts: 'Tiap label butuh minimal 10 teks.',
	not_running: 'Training sudah tidak berjalan.'
};

/** Pesan galat training dari server sudah berbahasa Indonesia dan aman ditampilkan; teks tetap hanya cadangan. */
export function trainingErrorMessage(e: unknown): string {
	if (!(e instanceof ApiError)) return FALLBACK;
	return e.message || MESSAGES[e.code] || FALLBACK;
}

const runDate = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', year: 'numeric' });

/** Label pilihan hasil anotasi: "#2 · model_repo · 1 Mei 2026". */
export function runLabel(run: TrainingSourceRun): string {
	const date = run.finished_at ? ` · ${runDate.format(new Date(run.finished_at))}` : '';
	return `#${run.number} · ${run.model_repo}${date}`;
}
