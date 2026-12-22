// Logika murni halaman Peta Daerah: jumlah per daerah/aspek untuk satu periode, isi peta,
// tabel daerah × aspek, dan contoh teks. Aturan sentimen tetap dari #lib/sentiment.
import { classify, formatScore, score, total, type Counts, type MapKind, type Sentiment } from '#lib/sentiment.js';
import type { MultiPolygonCoords } from '#lib/map/leaflet.js';
import { sumCounts } from '#lib/features/dashboard/dashboard.js';

export type Level = 'wilayah' | 'kawasan';
export type Highlight = Exclude<Sentiment, 'nodata'>;

/**
 * Jumlah per daerah: `all` = semua teks daerah itu, `aspects` = per aspek (urutan = daftar aspek data).
 * `all` bukan jumlah `aspects`: teks bisa tanpa aspek atau menyebut beberapa aspek.
 */
export type CellTable = Record<string, { all: Counts; aspects: Counts[] }>;

/** Keterangan cara membaca angka aspek (rincian daerah dan kartu Aspek Ringkasan). */
export const ASPECT_NOTE = 'Sentimen aspek mengikuti sentimen seluruh teks yang menyebutnya.';

const ZERO: Counts = { pos: 0, neu: 0, neg: 0 };

/** Jumlah satu daerah: satu aspek (indeks) atau semua teks (undefined). */
export function regionCounts(table: CellTable, regionId: string, aspect?: number): Counts {
	const row = table[regionId];
	return (aspect === undefined ? row?.all : row?.aspects[aspect]) ?? ZERO;
}

/** Jumlah seluruh area (semua daerah) untuk satu aspek atau semua aspek. */
export function areaCounts(table: CellTable, aspect?: number): Counts {
	return sumCounts(Object.keys(table).map((id) => ({ counts: regionCounts(table, id, aspect) })));
}

export type Scored = { counts: Counts; total: number; score: number; kind: Sentiment };

export function scored(counts: Counts): Scored {
	return { counts, total: total(counts), score: score(counts), kind: classify(counts) };
}

/** Isi baris kedua label peta / isi kotak tabel: skor, atau "n = 18" bila data kurang. */
export const cellValue = (s: Scored) => (s.kind === 'nodata' ? `n = ${s.total}` : formatScore(s.score));

/** Daerah yang tidak cocok dengan sorotan diredupkan; tanpa sorotan semua tampil biasa. */
export const isDimmed = (kind: MapKind, highlight?: Highlight) => !!highlight && kind !== highlight;

/**
 * Tiap daerah hanya dengan poligon terluasnya (kotak batas), untuk menghitung tampilan awal peta: pulau
 * kecil yang jauh (mis. Kangean, Masalembu di Sumenep) tidak menggeser peta dari daratan utama.
 */
export function mainShapes(list: readonly { shape: MultiPolygonCoords }[]): { shape: MultiPolygonCoords }[] {
	const area = (poly: MultiPolygonCoords[number]) => {
		const xs = poly[0].map((p) => p[0]);
		const ys = poly[0].map((p) => p[1]);
		return (Math.max(...xs) - Math.min(...xs)) * (Math.max(...ys) - Math.min(...ys));
	};
	return list
		.filter((r) => r.shape.length > 0)
		.map((r) => ({ shape: [r.shape.reduce((a, b) => (area(b) > area(a) ? b : a))] }));
}

/** Judul kartu peta; tanpa daftar aspek cukup "Sentimen". */
export function mapTitle(aspects: readonly string[], aspect?: number): string {
	if (!aspects.length) return 'Sentimen';
	return `Sentimen ${aspect === undefined ? 'semua aspek' : aspects[aspect].toLowerCase()}`;
}

/** Ada yang bisa ditampilkan bila minimal satu daerah punya teks. */
export const tableReady = (table: CellTable | undefined) => !!table && total(areaCounts(table)) > 0;

const DAY = 86_400_000;

/**
 * Contoh teks untuk panel rincian: dalam jendela periode (mundur dari `end`), opsional
 * disaring daerah & aspek. Urutan asli dipertahankan (terbaru dulu di data).
 */
export function textsFor<T extends { regionId: string; aspects: string[]; date: string }>(
	list: readonly T[],
	f: { end: string; days: number; regionId?: string; aspect?: string }
): T[] {
	const from = Date.parse(`${f.end}T00:00:00Z`) - (f.days - 1) * DAY;
	return list.filter(
		(t) =>
			Date.parse(`${t.date}T00:00:00Z`) >= from &&
			(!f.regionId || t.regionId === f.regionId) &&
			(!f.aspect || t.aspects.includes(f.aspect))
	);
}
