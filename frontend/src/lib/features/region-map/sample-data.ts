// Data CONTOH halaman Peta Daerah. Belum berasal dari backend; halaman selalu menyebut
// "Data contoh". Disusun agar konsisten dengan Ringkasan:
// - 30 hari = data contoh Ringkasan per sel daerah × aspek: jumlah per daerah dan per aspek
//   sama persis dengan dashboard/sample-data.ts (1.240 teks: 451/397/392).
// - 90 hari mengikuti skor tiap sel di mockup "Peta Daerah"; 7 hari ≈ seperempat 30 hari.
// Dibuat sekali dengan skrip Node (tidak disimpan di repo); dijaga unit test.
import { sumCounts } from '#lib/features/dashboard/dashboard.js';
import type { Counts } from '#lib/sentiment.js';
import type { CellTable } from './region-map';

/** Urutan aspek = urutan kolom tabel dan urutan isi `cells`. */
export const ASPECTS = ['Banjir', 'Legalitas tanah', 'Harga', 'Keamanan', 'Akses', 'Fasilitas'] as const;

/** Urutan daerah = urutan baris tabel daerah × aspek (seperti mockup). */
export const REGION_ORDER = [
	'gresik',
	'surabaya-barat',
	'surabaya-utara',
	'surabaya-pusat',
	'surabaya-selatan',
	'surabaya-timur',
	'sidoarjo',
	'bangkalan',
	'mojokerto',
	'lamongan'
] as const;

/** Hari terakhir data contoh (ISO); jendela periode dihitung mundur dari sini. */
export const END_DATE = '2026-12-07';

export const PERIODS = [
	{ days: 7, label: '1 – 7 Des 2026' },
	{ days: 30, label: '8 Nov – 7 Des 2026' },
	{ days: 90, label: '9 Sep – 7 Des 2026' }
] as const;

type Raw = [pos: number, neu: number, neg: number];

/** Per periode (hari) → per daerah → per aspek (urutan ASPECTS): [positif, netral, negatif]. */
const RAW: Record<number, Record<string, Raw[]>> = {
	7: {
		gresik: [[0, 1, 4], [0, 2, 1], [2, 3, 2], [2, 1, 0], [4, 2, 1], [4, 1, 1]],
		'surabaya-barat': [[0, 1, 4], [0, 1, 1], [1, 2, 2], [2, 1, 1], [3, 1, 1], [3, 1, 1]],
		'surabaya-utara': [[0, 2, 7], [0, 2, 2], [1, 3, 3], [1, 1, 1], [2, 2, 3], [2, 2, 1]],
		'surabaya-pusat': [[1, 0, 1], [0, 1, 0], [1, 3, 2], [1, 1, 1], [3, 1, 1], [4, 1, 0]],
		'surabaya-selatan': [[1, 2, 4], [1, 3, 1], [4, 5, 2], [4, 1, 0], [8, 3, 0], [8, 2, 0]],
		'surabaya-timur': [[0, 1, 6], [0, 1, 1], [1, 3, 2], [1, 1, 1], [2, 1, 2], [2, 1, 1]],
		sidoarjo: [[0, 1, 5], [0, 2, 2], [1, 3, 2], [1, 1, 1], [3, 2, 4], [2, 1, 1]],
		bangkalan: [[1, 1, 3], [1, 2, 1], [3, 4, 2], [3, 1, 0], [7, 2, 0], [6, 2, 0]],
		mojokerto: [[1, 0, 1], [0, 1, 0], [1, 2, 2], [1, 0, 0], [3, 1, 1], [1, 0, 1]],
		lamongan: [[0, 0, 0], [0, 0, 0], [0, 0, 0], [0, 0, 0], [0, 0, 0], [0, 0, 0]]
	},
	30: {
		gresik: [[2, 5, 16], [3, 9, 5], [9, 13, 9], [7, 4, 3], [17, 7, 6], [16, 6, 3]],
		'surabaya-barat': [[2, 6, 17], [1, 6, 4], [5, 10, 8], [7, 4, 3], [12, 6, 6], [11, 6, 4]],
		'surabaya-utara': [[0, 7, 31], [1, 8, 7], [4, 14, 13], [6, 5, 5], [9, 8, 12], [8, 8, 6]],
		'surabaya-pusat': [[3, 2, 4], [1, 4, 2], [6, 11, 7], [4, 3, 3], [14, 6, 4], [15, 5, 2]],
		'surabaya-selatan': [[4, 7, 17], [4, 11, 5], [15, 20, 9], [15, 5, 1], [34, 11, 2], [32, 10, 2]],
		'surabaya-timur': [[1, 6, 23], [1, 6, 5], [4, 11, 10], [6, 5, 4], [8, 6, 8], [8, 5, 4]],
		sidoarjo: [[0, 5, 22], [2, 9, 8], [4, 12, 10], [5, 5, 5], [13, 9, 15], [8, 6, 5]],
		bangkalan: [[5, 6, 14], [3, 9, 4], [14, 17, 7], [13, 5, 1], [30, 10, 1], [27, 9, 1]],
		mojokerto: [[3, 2, 4], [1, 3, 2], [6, 10, 8], [3, 2, 2], [12, 6, 6], [3, 2, 3]],
		lamongan: [[0, 0, 0], [0, 1, 1], [0, 1, 1], [1, 0, 0], [1, 1, 1], [2, 1, 1]]
	},
	90: {
		gresik: [[8, 22, 44], [14, 17, 22], [28, 24, 29], [23, 13, 8], [42, 23, 11], [39, 20, 9]],
		'surabaya-barat': [[4, 27, 56], [10, 15, 20], [18, 20, 29], [21, 16, 16], [27, 20, 15], [23, 18, 14]],
		'surabaya-utara': [[0, 32, 73], [10, 17, 26], [20, 24, 36], [26, 18, 17], [33, 23, 19], [28, 21, 18]],
		'surabaya-pusat': [[9, 8, 9], [8, 7, 8], [19, 18, 19], [10, 8, 10], [29, 16, 7], [29, 14, 5]],
		'surabaya-selatan': [[10, 28, 51], [20, 19, 24], [37, 30, 30], [31, 16, 4], [59, 29, 4], [51, 24, 6]],
		'surabaya-timur': [[5, 28, 59], [9, 14, 23], [19, 22, 30], [24, 17, 14], [30, 20, 15], [28, 17, 13]],
		sidoarjo: [[0, 26, 72], [10, 22, 38], [13, 23, 38], [18, 18, 23], [35, 31, 35], [21, 20, 21]],
		bangkalan: [[12, 25, 43], [18, 17, 22], [36, 27, 24], [30, 15, 3], [55, 26, 3], [47, 22, 5]],
		mojokerto: [[8, 7, 8], [7, 6, 7], [19, 18, 21], [8, 7, 8], [28, 18, 9], [7, 6, 7]],
		lamongan: [[1, 1, 1], [6, 5, 6], [3, 3, 3], [2, 2, 2], [3, 3, 3], [3, 3, 3]]
	}
};

const toCounts = ([pos, neu, neg]: Raw): Counts => ({ pos, neu, neg });

/** Setiap teks contoh punya tepat satu aspek: jumlah daerah = jumlah semua aspeknya. */
const toRow = (list: Raw[]) => {
	const aspects = list.map(toCounts);
	return { all: sumCounts(aspects.map((counts) => ({ counts }))), aspects };
};

export const cells: Record<string, CellTable> = Object.fromEntries(
	Object.entries(RAW).map(([days, byRegion]) => [
		days,
		Object.fromEntries(Object.entries(byRegion).map(([id, list]) => [id, toRow(list)]))
	])
);
