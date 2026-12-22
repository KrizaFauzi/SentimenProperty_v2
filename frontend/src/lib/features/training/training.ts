// Logika murni halaman Training: pembagian data, pratinjau preprocessing, langkah training,
// dan hasil evaluasi SIMULASI. Belum ada backend training: semua angka hanya contoh.
import type { Counts } from '#lib/sentiment.js';

export type Dataset = {
	id: string;
	file: string;
	/** Jumlah baris per label sentimen. */
	counts: Counts;
	/** Ada kolom daerah → hasilnya bisa dipetakan. */
	hasRegion: boolean;
};

export type Algorithm = {
	id: string;
	label: string;
	/** Nama ekstraksi fitur di langkah training, mis. "TF-IDF". */
	features: string;
	/** Nama model di langkah training, mis. "SVM". */
	model: string;
	/** Recall dasar simulasi (sebelum bonus preprocessing). */
	base: number;
	/** Lama simulasi di layar, milidetik. */
	durationMs: number;
};

export type PreprocessId = 'caseFolding' | 'cleanSymbols' | 'stopwords' | 'lemmatize';
export type Preprocess = Record<PreprocessId, boolean>;

/** Urutan = urutan dijalankan (atas ke bawah). */
export const PREPROCESS_STEPS: { id: PreprocessId; label: string; hint: string }[] = [
	{ id: 'caseFolding', label: 'Case folding', hint: 'Semua huruf menjadi kecil' },
	{ id: 'cleanSymbols', label: 'Hapus URL dan simbol', hint: 'Tautan, mention, tanda baca' },
	{ id: 'stopwords', label: 'Hapus stopword', hint: 'Negasi (tidak, bukan, belum) tetap disimpan' },
	{ id: 'lemmatize', label: 'Lemmatization', hint: 'Kata dikembalikan ke bentuk dasar' }
];

export const TEST_RATIO = 0.2;

/** Pembagian latih/uji 80:20. Data uji dibulatkan ke atas, sama seperti train_test_split sklearn (selisih 1e-9: galat float). */
export function split(rows: number): { train: number; test: number } {
	const test = Math.max(0, Math.ceil(rows * TEST_RATIO - 1e-9));
	return { train: rows - test, test };
}

// --- Pratinjau preprocessing (kamus kecil, bukan lemmatizer asli) ---

const NEGATIONS = new Set(['tidak', 'bukan', 'belum', 'tak', 'jangan', 'enggak', 'nggak', 'gak']);

const STOPWORDS = new Set([
	'yang', 'dan', 'di', 'ke', 'dari', 'ini', 'itu', 'untuk', 'dengan', 'tapi', 'tetapi', 'setiap',
	'juga', 'saja', 'ada', 'karena', 'pada', 'akan', 'sudah', 'atau', 'sangat', 'lebih', 'oleh',
	'dalam', 'kalau', 'jadi', 'masih', 'agak', 'bisa'
]);

const LEMMAS: Record<string, string> = {
	aksesnya: 'akses',
	kebanjiran: 'banjir',
	banjirnya: 'banjir',
	perumahan: 'rumah',
	rumahnya: 'rumah',
	harganya: 'harga',
	kemahalan: 'mahal',
	keamanan: 'aman',
	keamanannya: 'aman',
	fasilitasnya: 'fasilitas',
	jalannya: 'jalan',
	macetnya: 'macet',
	kemacetan: 'macet',
	sertifikatnya: 'sertifikat',
	tergenang: 'genang',
	pembangunan: 'bangun',
	dibangun: 'bangun',
	kenyamanan: 'nyaman',
	lingkungannya: 'lingkungan'
};

const isLink = (t: string) => /^(https?:\/\/|www\.)/i.test(t);
const isMention = (t: string) => /^[@#]/.test(t);

export type PreviewToken = {
	original: string;
	/** null = dibuang. */
	result: string | null;
	changed: boolean;
};

/** Jalankan langkah yang aktif berurutan pada tiap kata (dipisah spasi). */
export function preprocessPreview(text: string, on: Preprocess): PreviewToken[] {
	return text
		.split(/\s+/)
		.filter(Boolean)
		.map((original) => {
			let t: string | null = original;
			if (on.caseFolding) t = t.toLowerCase();
			if (on.cleanSymbols && t !== null) {
				t = isLink(t) || isMention(t) ? null : t.replace(/[^\p{L}\p{N}]/gu, '') || null;
			}
			if (on.stopwords && t !== null) {
				const w = t.toLowerCase();
				if (STOPWORDS.has(w) && !NEGATIONS.has(w)) t = null;
			}
			if (on.lemmatize && t !== null) t = LEMMAS[t.toLowerCase()] ?? t;
			return { original, result: t, changed: t !== original };
		});
}

// --- Langkah training ---

/** Tanpa algoritma (belum ada pilihan): nama langkah umum. */
export function trainingSteps(algo?: Algorithm): string[] {
	return [
		'Preprocessing',
		algo ? `Ekstraksi fitur ${algo.features}` : 'Ekstraksi fitur',
		algo ? `Melatih ${algo.model}` : 'Melatih model',
		'Evaluasi pada data uji'
	];
}

export type StepState = 'pending' | 'active' | 'done';

/** Keadaan langkah ke-i dari n saat kemajuan `progress` (0–1). Langkah sama panjang. */
export function stepState(i: number, n: number, progress: number): StepState {
	if (progress >= 1) return 'done';
	const current = Math.min(n - 1, Math.floor(progress * n));
	return i < current ? 'done' : i === current && progress > 0 ? 'active' : 'pending';
}

// --- Hasil evaluasi (simulasi, deterministik dari konfigurasi) ---

export const CLASSES = ['neg', 'neu', 'pos'] as const;
export type Class = (typeof CLASSES)[number];

export type ClassMetrics = { precision: number; recall: number; f1: number; support: number };

export type TrainingResult = {
	version: number;
	annotationRunId: string;
	algorithmId: string;
	/** Baris = label asli, kolom = prediksi; urutan CLASSES. */
	confusion: number[][];
	perClass: Record<Class, ClassMetrics>;
	accuracy: number;
	macroF1: number;
	test: number;
	/** Versi ini model aktif (diaktifkan di Model & Dataset). */
	active?: boolean;
};

const PREPROCESS_BONUS: Record<PreprocessId, number> = {
	caseFolding: 0.015,
	cleanSymbols: 0.02,
	stopwords: 0.005,
	lemmatize: 0.01
};
/** Netral paling sulit dibedakan; negatif sedikit lebih mudah. */
const CLASS_SHIFT: Record<Class, number> = { neg: 0.01, neu: -0.06, pos: 0 };
/** Ke mana tebakan salah jatuh, per label asli (urutan CLASSES). */
const MISS_SHARE: Record<Class, number[]> = {
	neg: [0, 0.7, 0.3],
	neu: [0.5, 0, 0.5],
	pos: [0.3, 0.7, 0]
};

/** Teks uji per label: 20% tiap label, dijumlah sama dengan split().test. */
export function testCounts(counts: Counts): Record<Class, number> {
	const rows = counts.neg + counts.neu + counts.pos;
	const out = {
		neg: Math.round(counts.neg * TEST_RATIO),
		neu: Math.round(counts.neu * TEST_RATIO),
		pos: Math.round(counts.pos * TEST_RATIO)
	};
	out.neu += split(rows).test - (out.neg + out.neu + out.pos);
	return out;
}

export function simulateResult(
	dataset: Dataset,
	algo: Algorithm,
	pre: Preprocess,
	version: number
): TrainingResult {
	const rows = dataset.counts.neg + dataset.counts.neu + dataset.counts.pos;
	const bonus = (Object.keys(PREPROCESS_BONUS) as PreprocessId[]).reduce(
		(s, id) => s + (pre[id] ? PREPROCESS_BONUS[id] : 0),
		0
	);
	const sizePenalty = rows < 1000 ? 0.04 : rows < 2000 ? 0.015 : 0;
	const support = testCounts(dataset.counts);

	const confusion = CLASSES.map((c) => {
		const n = support[c];
		const recall = Math.min(0.97, Math.max(0.3, algo.base + bonus - sizePenalty + CLASS_SHIFT[c]));
		const hit = Math.round(n * recall);
		const miss = n - hit;
		const shares = MISS_SHARE[c];
		const row = shares.map((s) => Math.floor(miss * s));
		// Sisa pembulatan ke kelas salah yang porsinya terbesar.
		const rest = miss - row.reduce((a, b) => a + b, 0);
		row[shares.indexOf(Math.max(...shares))] += rest;
		row[CLASSES.indexOf(c)] = hit;
		return row;
	});

	return resultFromConfusion(confusion, {
		version,
		annotationRunId: dataset.id,
		algorithmId: algo.id
	});
}

/** Metrik per kelas, akurasi, dan F1 makro dari matriks konfusi (baris = asli, kolom = prediksi). */
export function resultFromConfusion(
	confusion: number[][],
	meta: { version: number; annotationRunId: string; algorithmId: string }
): TrainingResult {
	const perClass = {} as Record<Class, ClassMetrics>;
	CLASSES.forEach((c, i) => {
		const tp = confusion[i][i];
		const actual = confusion[i].reduce((a, b) => a + b, 0);
		const predicted = confusion.reduce((a, r) => a + r[i], 0);
		const precision = predicted === 0 ? 0 : tp / predicted;
		const recall = actual === 0 ? 0 : tp / actual;
		const f1 = precision + recall === 0 ? 0 : (2 * precision * recall) / (precision + recall);
		perClass[c] = { precision, recall, f1, support: actual };
	});

	const test = confusion.flat().reduce((a, b) => a + b, 0);
	const correct = CLASSES.reduce((a, _, i) => a + confusion[i][i], 0);
	return {
		version: meta.version,
		annotationRunId: meta.annotationRunId,
		algorithmId: meta.algorithmId,
		confusion,
		perClass,
		accuracy: test === 0 ? 0 : correct / test,
		macroF1: CLASSES.reduce((a, c) => a + perClass[c].f1, 0) / CLASSES.length,
		test
	};
}

const metricFmt = new Intl.NumberFormat('id-ID', {
	minimumFractionDigits: 2,
	maximumFractionDigits: 2
});

/** Metrik dua desimal format Indonesia: 0,86. */
export const formatMetric = (n: number) => metricFmt.format(n);

// --- Versi HP: langkah wizard dan perbandingan dengan model aktif ---

/** Langkah wizard HP (SYSTEM DESIGN.md §8): Data → Preprocessing → Latih. */
export const WIZARD_STEPS = ['Data', 'Preprocessing', 'Latih'] as const;

/** Ringkasan konfigurasi satu baris: "file.csv · SVM · lemma ya". */
export function configSummary(file: string, model: string, lemmatize: boolean): string {
	return `${file} · ${model} · lemma ${lemmatize ? 'ya' : 'tidak'}`;
}

export type ActiveModel = {
	version: number;
	model: string;
	macroF1: number;
	lemmatize: boolean;
	/** Hasil anotasi tempat model aktif dievaluasi; beda hasil = data uji beda = tidak sebanding. */
	annotationRunId: string;
};

/** Kalimat perbandingan hasil baru dengan model aktif. */
export function compareNote(result: TrainingResult, active: ActiveModel): string {
	if (result.annotationRunId !== active.annotationRunId)
		return `Tidak sebanding dengan v${active.version} (aktif): data ujinya berbeda.`;
	const diff = result.macroF1 - active.macroF1;
	if (Math.abs(diff) < 0.005) return `Setara dengan v${active.version} (aktif) pada data uji yang sama.`;
	return `${diff > 0 ? 'Lebih baik' : 'Lebih buruk'} ${formatMetric(Math.abs(diff))} F1 makro dari v${active.version} (aktif) pada data uji yang sama.`;
}
