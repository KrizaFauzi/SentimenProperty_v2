// Data CONTOH halaman Anotasi. Belum ada backend anotasi maupun model Hugging Face sungguhan:
// nama repo nyata, tapi label dan skor disimulasikan (annotation.ts). Teks = teks contoh dashboard
// agar daerah, sumber, dan tanggal konsisten. Nanti diganti panggilan API.
import { texts } from '#lib/features/dashboard/sample-data.js';
import { simulateAnnotation, type AnnotationRun, type Annotator } from './annotation';

export const ANNOTATORS: Annotator[] = [
	{
		id: 'roberta',
		repo: 'w11wo/indonesian-roberta-base-sentiment-classifier',
		labels: { positive: 'pos', neutral: 'neu', negative: 'neg' },
		agreement: 0.9,
		durationMs: 5000
	},
	{
		id: 'indobert',
		repo: 'mdhugol/indonesia-bert-sentiment-classification',
		labels: { LABEL_0: 'pos', LABEL_1: 'neu', LABEL_2: 'neg' },
		agreement: 0.8,
		durationMs: 4000
	},
	{
		id: 'smsa',
		repo: 'ayameRushia/bert-base-indonesian-1.5G-sentiment-analysis-smsa',
		labels: { positive: 'pos', neutral: 'neu', negative: 'neg' },
		agreement: 0.85,
		durationMs: 6000
	}
];

const by = (id: string) => ANNOTATORS.find((a) => a.id === id)!;

/** `forum-lama` sengaja tanpa hasil (keadaan kosong). */
export const SAMPLE_RUNS: AnnotationRun[] = [
	simulateAnnotation(texts, by('indobert'), 'ulasan', 1, '2026-12-01'),
	simulateAnnotation(texts, by('roberta'), 'ulasan', 2, '2026-12-08'),
	simulateAnnotation(texts, by('smsa'), 'media-sosial', 1, '2026-11-05')
];
