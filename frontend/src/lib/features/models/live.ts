// Penerjemah data API ke tampilan halaman Model & Dataset (mode sungguhan).
import { ApiError, type Dataset, type TrainingJSON, type TrainingOptions } from '#lib/api.js';
import type { DatasetItem, ModelVersion } from './models';

/** Training yang selesai → versi model, terbesar (terbaru) dulu. */
export function toVersions(trainings: TrainingJSON[], algorithms: TrainingOptions['algorithms']): ModelVersion[] {
	const out: ModelVersion[] = [];
	for (const t of trainings) {
		if (t.status !== 'done' || t.version === null || !t.confusion) continue;
		const algorithm = algorithms.find((a) => a.id === t.algorithm);
		out.push({
			version: t.version,
			algorithm: algorithm?.label ?? t.algorithm,
			model: algorithm?.model ?? t.algorithm,
			lemmatize: t.preprocess.lemmatize,
			datasetId: t.dataset_id,
			annotationRunId: t.annotation_run_id,
			source: `${t.file_name} · #${t.annotation_number}`,
			trained: (t.finished_at ?? t.created_at).slice(0, 10),
			confusion: t.confusion
		});
	}
	return out.sort((a, b) => b.version - a.version);
}

export const activeVersionOf = (trainings: TrainingJSON[]): number | undefined =>
	trainings.find((t) => t.is_active)?.version ?? undefined;

/** Versi yang sedang menebak semua dataset sebelum menjadi aktif. */
export type Activation = { version: number; progress: number };

export function activationOf(trainings: TrainingJSON[]): Activation | undefined {
	const t = trainings.find((x) => x.activation === 'running');
	return t && t.version !== null ? { version: t.version, progress: t.activation_progress } : undefined;
}

/** Aktivasi terakhir yang gagal → pesan untuk kartu riwayat; '' bila tidak ada. */
export function activationFailure(trainings: TrainingJSON[]): string {
	const t = trainings.find((x) => x.activation === 'failed');
	return t ? `v${t.version} gagal diaktifkan. ${t.activation_error}` : '';
}

/** Ada tebakan yang belum selesai (aktivasi, atau dataset yang belum ditebak model aktif): daftar dimuat ulang. */
export function predicting(datasets: Dataset[], trainings: TrainingJSON[]): boolean {
	if (activationOf(trainings)) return true;
	return (
		activeVersionOf(trainings) !== undefined &&
		datasets.some((d) => !d.prediction || d.prediction.status === 'running')
	);
}

/** Dataset + komposisi label dari tebakan model aktif. Ada model aktif tetapi belum ada tebakan = menunggu giliran. */
export function toDatasets(datasets: Dataset[], hasActive: boolean): DatasetItem[] {
	return datasets.map((d) => {
		const p = hasActive ? d.prediction : null;
		return {
			id: d.id,
			file: d.file_name,
			rows: d.rows,
			sizeBytes: d.size_bytes,
			labels: p?.status ?? (hasActive ? 'running' : 'none'),
			labelsError: p?.status === 'failed' ? p.error : undefined,
			counts: p?.status === 'done' ? p.counts : undefined,
			hasRegion: d.has_region,
			uploaded: d.created_at.slice(0, 10)
		};
	});
}

const ACTIVATE_ERRORS: Record<string, string> = {
	not_found: 'Versi ini sudah tidak ada. Muat ulang halaman.',
	unauthenticated: 'Sesi berakhir. Masuk lagi.'
};

export function activateErrorMessage(e: unknown): string {
	if (!(e instanceof ApiError)) return 'Server tidak bisa dihubungi.';
	return Object.hasOwn(ACTIVATE_ERRORS, e.code) ? ACTIVATE_ERRORS[e.code] : 'Model gagal diaktifkan. Coba lagi.';
}
