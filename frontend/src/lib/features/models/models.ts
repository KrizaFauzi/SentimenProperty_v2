// Logika murni halaman Model & Dataset: metrik dari matriks konfusi, perbandingan dengan model
// aktif, ringkasan dataset, format tanggal, dan pemeriksaan file CSV unggahan (di browser, sebelum dikirim).
import { sampleParts } from '#lib/sample.js';
import type { Counts } from '#lib/sentiment.js';
import { CLASSES } from '#lib/features/training/training.js';

export type StoredDataset = {
	id: string;
	file: string;
	/** Jumlah baris per label sentimen. */
	counts: Counts;
	/** Ada kolom daerah → hasilnya bisa dipetakan. */
	hasRegion: boolean;
	/** Tanggal unggah, ISO `YYYY-MM-DD`. */
	uploaded: string;
};

/** Satu baris kartu Dataset. Jumlah baris terpisah dari label: dataset bisa belum dianotasi. */
export type DatasetItem = {
	id: string;
	file: string;
	/** Jumlah baris yang terbaca dari CSV. */
	rows: number;
	sizeBytes?: number;
	/** Tebakan model aktif atas dataset ini; `none` = tidak ada model aktif. */
	labels: 'none' | 'running' | 'failed' | 'done';
	/** Penyebab `labels: 'failed'`. */
	labelsError?: string;
	/** Komposisi label tebakan model aktif; hanya ada saat `done`. */
	counts?: Counts;
	hasRegion: boolean;
	uploaded: string;
};

export type ModelVersion = {
	version: number;
	/** Nama lengkap, mis. "TF-IDF + SVM". */
	algorithm: string;
	/** Nama model saja, mis. "SVM". */
	model: string;
	lemmatize: boolean;
	datasetId: string;
	/** Hasil anotasi yang dilatih; data ujinya diambil dari sini. */
	annotationRunId: string;
	/** Asal data untuk ditampilkan, mis. "ulasan.csv · #2". */
	source: string;
	/** Tanggal training, ISO `YYYY-MM-DD`. */
	trained: string;
	/** Baris = label asli, kolom = tebakan; urutan CLASSES (neg, neu, pos). */
	confusion: number[][];
};

export type Metrics = {
	accuracy: number;
	/** Rata-rata makro 3 label. */
	precision: number;
	recall: number;
	f1: number;
	/** Jumlah baris uji. */
	test: number;
};

/** Metrik evaluasi dari matriks konfusi (presisi/recall/F1 = rata-rata makro). */
export function metricsOf(confusion: number[][]): Metrics {
	const test = confusion.flat().reduce((a, b) => a + b, 0);
	let correct = 0;
	let precision = 0;
	let recall = 0;
	let f1 = 0;
	CLASSES.forEach((_, i) => {
		const tp = confusion[i][i];
		const predicted = confusion.reduce((a, r) => a + r[i], 0);
		const actual = confusion[i].reduce((a, b) => a + b, 0);
		const p = predicted === 0 ? 0 : tp / predicted;
		const r = actual === 0 ? 0 : tp / actual;
		correct += tp;
		precision += p;
		recall += r;
		f1 += p + r === 0 ? 0 : (2 * p * r) / (p + r);
	});
	const n = CLASSES.length;
	return {
		accuracy: test === 0 ? 0 : correct / test,
		precision: precision / n,
		recall: recall / n,
		f1: f1 / n,
		test
	};
}

export const METRICS: { id: keyof Omit<Metrics, 'test'>; label: string }[] = [
	{ id: 'accuracy', label: 'Akurasi' },
	{ id: 'precision', label: 'Presisi' },
	{ id: 'recall', label: 'Recall' },
	{ id: 'f1', label: 'F1 makro' }
];

export type Comparison =
	/** Versi terpilih = model aktif. */
	| { kind: 'self' }
	/** Tidak ada model aktif. */
	| { kind: 'none' }
	/** Data uji berbeda: tidak sebanding. */
	| { kind: 'different' }
	/** Data uji sama: bisa dibandingkan langsung. */
	| { kind: 'same'; active: Metrics };

/**
 * Bisakah versi terpilih dibandingkan dengan model aktif? Hanya bila dilatih dari hasil anotasi yang sama (data uji
 * sama); dataset sama dengan hasil anotasi lain = data uji berbeda.
 */
export function compare(selected: ModelVersion, active: ModelVersion | undefined): Comparison {
	if (!active) return { kind: 'none' };
	if (selected.version === active.version) return { kind: 'self' };
	if (selected.annotationRunId !== active.annotationRunId) return { kind: 'different' };
	return { kind: 'same', active: metricsOf(active.confusion) };
}

/** Kalimat di bawah judul kartu perbandingan. */
export function compareNote(selected: ModelVersion, c: Comparison, activeVersion?: number): string {
	const v = `v${selected.version}`;
	switch (c.kind) {
		case 'self':
			return `${v} adalah model aktif. Angka di bawah dari data ujinya.`;
		case 'none':
			return `Belum ada model aktif. Angka di bawah hanya milik ${v}.`;
		case 'different':
			return `Tidak sebanding: data uji berbeda. Angka di bawah hanya milik ${v}.`;
		case 'same':
			return `Data uji sama dengan v${activeVersion} (aktif), jadi bisa dibandingkan langsung.`;
	}
}

/** Selisih metrik bertanda: "+0,06", "−0,02", "0,00". */
export function formatDelta(d: number): string {
	const r = Math.round(d * 100) / 100;
	const s = new Intl.NumberFormat('id-ID', { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(
		Math.abs(r)
	);
	return r > 0 ? `+${s}` : r < 0 ? `−${s}` : s;
}

export const rowsOf = (d: { counts: Counts }) => d.counts.neg + d.counts.neu + d.counts.pos;

/** Di bawah ini sebuah label dianggap kurang dikenali model. */
const WEAK_RECALL = 0.5;
/** Nama label urut baris matriks konfusi (CLASSES: neg, neu, pos). */
const LABEL_NAMES = ['negatif', 'netral', 'positif'];

/**
 * Peringatan sebelum mengaktifkan model yang mengenali kurang dari separuh teks uji suatu label; '' = tidak perlu.
 * Tetap boleh diaktifkan.
 */
export function activateWarning(version: number, confusion: number[][]): string {
	const weak = confusion.flatMap((row, i) => {
		const actual = row.reduce((a, b) => a + b, 0);
		return actual > 0 && row[i] / actual < WEAK_RECALL ? [`${row[i]} dari ${actual} teks ${LABEL_NAMES[i]}`] : [];
	});
	if (!weak.length) return '';
	return `v${version} hanya mengenali ${weak.join(' dan ')} pada data uji, jadi angka di dashboard bisa condong ke label lain.`;
}

/** Dataset contoh → baris kartu Dataset. */
export const itemOf = (d: StoredDataset): DatasetItem => ({ ...d, rows: rowsOf(d), labels: 'done' });

/** Angka kartu ringkas: jumlah dataset, yang bisa dipetakan, total baris. */
export function datasetSummary(datasets: DatasetItem[]) {
	return {
		count: datasets.length,
		mappable: datasets.filter((d) => d.hasRegion).length,
		rows: datasets.reduce((a, d) => a + d.rows, 0)
	};
}

/** Akibat menghapus dataset: hasil anotasi dan model yang dilatih darinya ikut terhapus. */
export function deleteWarning(datasetId: string, models: ModelVersion[], activeVersion: number | undefined): string {
	const versions = models.filter((m) => m.datasetId === datasetId).map((m) => m.version);
	if (!versions.length) return 'Hasil anotasinya ikut terhapus.';
	const list = versions.map((v) => `v${v}`).join(', ');
	const active = activeVersion !== undefined && versions.includes(activeVersion) ? ', termasuk model aktif' : '';
	return `Hasil anotasi dan ${versions.length} versi model (${list}) ikut terhapus${active}.`;
}

const dateFull = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' });
const dateShort = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', timeZone: 'UTC' });

/** "10 Des 2026"; `year: false` → "10 Des". Tanggal ISO dibaca sebagai UTC agar tidak bergeser zona waktu. */
export function formatDate(iso: string, year = true): string {
	return (year ? dateFull : dateShort).format(new Date(`${iso}T00:00:00Z`));
}

/**
 * Data contoh yang tampil (dev `?contoh`, `?contoh&kosongkan=model,dataset`). Tanpa dataset tidak
 * ada model terlatih. Daftar model Hugging Face selalu dari backend (tanpa data contoh).
 */
export function shownSamples(
	url: Parameters<typeof sampleParts>[0],
	dev: boolean
): { models: boolean; datasets: boolean } {
	const s = sampleParts(url, dev, ['dataset', 'model'] as const);
	return { datasets: s.has('dataset'), models: s.has('dataset') && s.has('model') };
}

// --- Pemeriksaan CSV unggahan (di browser, sebelum dikirim ke backend) ---

/** Kolom yang dibaca dari CSV. */
export const CSV_COLUMNS = [
	{ name: 'teks', need: 'Wajib', note: 'kalimat asli' },
	{ name: 'daerah', need: 'Untuk peta', note: 'kabupaten/kota' },
	{ name: 'sumber', need: 'Opsional', note: 'media sosial, ulasan, forum, berita' },
	{ name: 'tanggal', need: 'Untuk tren', note: 'YYYY-MM-DD' }
] as const;

/** Batas ukuran file (30 MB), sama dengan DATASET_MAX_BYTES backend. */
export const MAX_CSV_BYTES = 30 * 1024 * 1024;

/** Pecah CSV (koma, kutip ganda `"…"` dengan `""` sebagai kutip, baris baru di dalam kutip). */
export function parseCsv(text: string): string[][] {
	const rows: string[][] = [];
	let row: string[] = [];
	let field = '';
	let quoted = false;
	const src = text.charCodeAt(0) === 0xfeff ? text.slice(1) : text; // buang BOM Excel
	for (let i = 0; i < src.length; i++) {
		const ch = src[i];
		if (quoted) {
			if (ch === '"') {
				if (src[i + 1] === '"') {
					field += '"';
					i++;
				} else quoted = false;
			} else field += ch;
		} else if (ch === '"') quoted = true;
		else if (ch === ',') {
			row.push(field);
			field = '';
		} else if (ch === '\n' || ch === '\r') {
			if (ch === '\r' && src[i + 1] === '\n') i++;
			row.push(field);
			rows.push(row);
			row = [];
			field = '';
		} else field += ch;
	}
	if (field !== '' || row.length > 0) {
		row.push(field);
		rows.push(row);
	}
	// Baris kosong (mis. baris baru di akhir file) diabaikan.
	return rows.filter((r) => r.some((c) => c.trim() !== ''));
}

const ISO_DATE = /^\d{4}-\d{2}-\d{2}$/;

export type CsvCheck =
	| { ok: false; errors: string[] }
	| {
			ok: true;
			rows: number;
			hasRegion: boolean;
			hasSource: boolean;
			hasDate: boolean;
			/** Baris dengan teks kosong atau tanggal bukan YYYY-MM-DD (tidak dihitung). */
			skipped: number;
	  };

/**
 * Periksa CSV tanpa label: kolom teks wajib, daerah/sumber/tanggal opsional. Label didapat
 * lewat halaman Anotasi, jadi kolom label (bila ada) diabaikan.
 */
export function checkCsv(text: string): CsvCheck {
	const [header, ...data] = parseCsv(text);
	if (!header) return { ok: false, errors: ['File kosong.'] };
	const cols = header.map((h) => h.trim().toLowerCase());
	const iText = cols.indexOf('teks');
	const iDate = cols.indexOf('tanggal');
	if (iText < 0) return { ok: false, errors: ['Kolom teks tidak ada di baris pertama.'] };
	if (data.length === 0) return { ok: false, errors: ['Belum ada baris data di bawah nama kolom.'] };

	let rows = 0;
	let skipped = 0;
	for (const r of data) {
		const badDate = iDate >= 0 && !ISO_DATE.test((r[iDate] ?? '').trim());
		if (!(r[iText] ?? '').trim() || badDate) skipped++;
		else rows++;
	}
	if (rows === 0) return { ok: false, errors: ['Tidak ada baris dengan teks.'] };
	return {
		ok: true,
		rows,
		hasRegion: cols.includes('daerah'),
		hasSource: cols.includes('sumber'),
		hasDate: iDate >= 0,
		skipped
	};
}
