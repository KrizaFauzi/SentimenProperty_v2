// Logika murni halaman Anotasi: pemetaan label model Hugging Face ke sentimen, hasil anotasi
// SIMULASI (deterministik per teks × model), riwayat hasil per dataset, dan filter daftar.
// Belum ada model sungguhan: label dan skor hanya contoh.
import type { Counts, Sentiment } from '#lib/sentiment.js';
import type { SampleText } from '#lib/features/dashboard/sample-data.js';

export type Kind = Exclude<Sentiment, 'nodata'>;

export type Annotator = {
	id: string;
	/** Repo Hugging Face lengkap, mis. "w11wo/indonesian-roberta-base-sentiment-classifier". */
	repo: string;
	/** Label asli model → sentimen. Urutan = urutan tampil. */
	labels: Record<string, Kind>;
	/** Peluang simulasi setuju dengan sentimen contoh, 0–1. */
	agreement: number;
	/** Lama simulasi di layar, milidetik. */
	durationMs: number;
};

export type AnnotatedText = {
	id: number;
	regionId: string;
	source: SampleText['source'];
	/** ISO yyyy-mm-dd */
	date: string;
	text: string;
	/** Label asli keluaran model. */
	rawLabel: string;
	/** Keyakinan model, 0–1. */
	score: number;
	kind: Kind;
};

export type AnnotationRun = {
	id: string;
	datasetId: string;
	annotatorId: string;
	/** Nomor hasil dalam satu dataset (#1, #2, …). */
	number: number;
	/** ISO yyyy-mm-dd */
	created: string;
	counts: Counts;
	/** Teks yang labelnya tidak bisa dipetakan. */
	skipped: number;
	rows: AnnotatedText[];
};

export type AnnotationFilter = { kind?: Kind; query?: string };

/** Ringkasan satu hasil untuk kartu "Hasil anotasi" (mode contoh dan sungguhan). */
export type RunSummary = {
	id: string;
	number: number;
	/** ISO yyyy-mm-dd */
	created: string;
	repo: string;
	counts: Counts;
	/** Teks berlabel "Abaikan" / tidak terpetakan. */
	skipped: number;
	status: 'running' | 'done' | 'failed';
	error: string;
};

/** Satu baris "Daftar anotasi". `kind` null = diabaikan. */
export type ListItem = { key: string; meta: string; text: string; kind: Kind | null; score: number };

export type ListCounts = { all: number; pos: number; neu: number; neg: number; ignored: number };

export function summaryOfSample(run: AnnotationRun, repo: string): RunSummary {
	return {
		id: run.id,
		number: run.number,
		created: run.created,
		repo,
		counts: { ...run.counts },
		skipped: run.skipped,
		status: 'done',
		error: ''
	};
}

/** Bagian halaman Anotasi yang bisa diisi data contoh (dev `?contoh&kosongkan=dataset,model`). */
export const SAMPLE_PARTS = ['dataset', 'model'] as const;
export type SamplePart = (typeof SAMPLE_PARTS)[number];

export function mapLabel(a: Annotator, raw: string): Kind | undefined {
	return Object.hasOwn(a.labels, raw) ? a.labels[raw] : undefined;
}

/**
 * FNV-1a 32-bit + pengaduk akhir murmur3 → bilangan 0–1. Tanpa pengaduk, kunci yang hanya beda
 * di karakter terakhir (`a:1`, `a:2`) menghasilkan bit atas yang hampir sama.
 */
function unit(key: string): number {
	let h = 0x811c9dc5;
	for (let i = 0; i < key.length; i++) {
		h ^= key.charCodeAt(i);
		h = Math.imul(h, 0x01000193);
	}
	h ^= h >>> 16;
	h = Math.imul(h, 0x85ebca6b);
	h ^= h >>> 13;
	h = Math.imul(h, 0xc2b2ae35);
	h ^= h >>> 16;
	return (h >>> 0) / 0x1_0000_0000;
}

/** Hasil anotasi simulasi: setuju dengan sentimen contoh sebesar `agreement`, sisanya label lain. */
export function simulateAnnotation(
	texts: readonly SampleText[],
	a: Annotator,
	datasetId: string,
	number: number,
	created: string
): AnnotationRun {
	const entries = Object.entries(a.labels);
	const counts: Counts = { pos: 0, neu: 0, neg: 0 };
	const rows: AnnotatedText[] = [];
	let skipped = 0;
	for (const t of texts) {
		const u = unit(`${a.id}:${t.id}`);
		const same = entries.find(([, k]) => k === t.kind);
		const others = entries.filter(([, k]) => k !== t.kind);
		const pick =
			same && (u < a.agreement || others.length === 0)
				? same
				: others.length > 0
					? others[Math.floor(unit(`${a.id}:${t.id}:alt`) * others.length)]
					: undefined;
		const kind = pick && mapLabel(a, pick[0]);
		if (!pick || !kind) {
			skipped++;
			continue;
		}
		counts[kind]++;
		rows.push({
			id: t.id,
			regionId: t.regionId,
			source: t.source,
			date: t.date,
			text: t.text,
			rawLabel: pick[0],
			score: Math.round((0.5 + 0.49 * unit(`${a.id}:${t.id}:score`)) * 100) / 100,
			kind
		});
	}
	return {
		id: `${datasetId}-${number}`,
		datasetId,
		annotatorId: a.id,
		number,
		created,
		counts,
		skipped,
		rows
	};
}

/** Hasil anotasi satu dataset, terbaru dulu. */
export function runsFor(runs: readonly AnnotationRun[], datasetId: string): AnnotationRun[] {
	return runs.filter((r) => r.datasetId === datasetId).sort((a, b) => b.number - a.number);
}

function matchesQuery(r: AnnotatedText, query?: string): boolean {
	const q = query?.trim().toLowerCase();
	return !q || r.text.toLowerCase().includes(q);
}

export function filterAnnotations(rows: readonly AnnotatedText[], f: AnnotationFilter): AnnotatedText[] {
	return rows.filter((r) => matchesQuery(r, f.query) && (!f.kind || r.kind === f.kind));
}

/** Jumlah per tab sentimen, mengikuti kotak cari tapi bukan tab itu sendiri. */
export function annotationCounts(rows: readonly AnnotatedText[], query?: string) {
	const base = rows.filter((r) => matchesQuery(r, query));
	return {
		all: base.length,
		pos: base.filter((r) => r.kind === 'pos').length,
		neu: base.filter((r) => r.kind === 'neu').length,
		neg: base.filter((r) => r.kind === 'neg').length
	};
}
