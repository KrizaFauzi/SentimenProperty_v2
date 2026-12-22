// Sumber data halaman Anotasi. Backend belum punya data: bawaan KOSONG; data CONTOH hanya lewat `?contoh`
// saat dev (lib/sample.ts). Nanti panggilan API (dataset tersimpan, daftar model Hugging Face, hasil anotasi).
import type { SampleText } from '#lib/features/dashboard/sample-data.js';
import { regions, texts } from '#lib/features/dashboard/sample-data.js';
import type { StoredDataset } from '#lib/features/models/models.js';
import { DATASETS } from '#lib/features/models/sample-data.js';
import type { AnnotationRun, Annotator, SamplePart } from './annotation';
import { ANNOTATORS, SAMPLE_RUNS } from './sample-data';

export type AnnotationData = {
	datasets: StoredDataset[];
	annotators: Annotator[];
	runs: AnnotationRun[];
	/** Teks dataset yang dianotasi (contoh: sama untuk semua dataset). */
	texts: SampleText[];
	/** id daerah → nama, untuk baris daftar. */
	regionNames: Record<string, string>;
};

/** `shown` = bagian yang diisi data contoh; tanpa dataset tidak ada hasil anotasi. */
export function loadAnnotation(shown: Set<SamplePart>): AnnotationData {
	const hasData = shown.has('dataset');
	return {
		datasets: hasData ? DATASETS : [],
		annotators: shown.has('model') ? ANNOTATORS : [],
		runs: hasData ? SAMPLE_RUNS : [],
		texts,
		regionNames: Object.fromEntries(regions.map((r) => [r.id, r.name]))
	};
}
