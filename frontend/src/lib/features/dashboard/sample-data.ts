// Data CONTOH untuk dashboard Ringkasan. Belum berasal dari backend; halaman
// selalu menyebut "Data contoh". Angka disusun agar konsisten satu sama lain:
// total daerah = total aspek = total tren = 1.240 teks (451 positif, 397 netral, 392 negatif).
import type { MultiPolygonCoords } from '#lib/map/leaflet.js';
import type { Counts, Sentiment } from '#lib/sentiment.js';
// Batas daerah: BPS via HDX/OCHA (CC BY-IGO). Surabaya = 5 wilayah Pemkot, digabung dari
// kecamatan BPS; kabupaten tetangga dari tingkat kab/kota (Mojokerto = kab + kota).
// Sudah disederhanakan, Pulau Bawean dibuang.
import boundaries from './boundaries.json';

export const AREA_NAME = 'Surabaya Raya';
export const PERIOD_LABEL = '8 Nov – 7 Des 2026';
export const PERIOD_DAYS = 30;
export const SOURCES_LABEL = 'media sosial, ulasan, forum, berita';

export type Region = {
	id: string;
	name: string;
	/** Nama pendek untuk label di peta. */
	short: string;
	counts: Counts;
	/** Aspek yang paling banyak dibicarakan di daerah ini (kartu Perlu perhatian di HP). */
	mainAspect: string;
	/** Titik label [lat, lng] bila pusat poligon tidak cocok (daerah besar yang terpotong peta). */
	labelAt?: [number, number];
};

export const regions: Region[] = [
	{ id: 'surabaya-utara', name: 'Surabaya Utara', short: 'Sby Utara', counts: { pos: 28, neu: 50, neg: 74 }, mainAspect: 'Banjir' },
	{ id: 'sidoarjo', name: 'Sidoarjo', short: 'Sidoarjo', counts: { pos: 32, neu: 46, neg: 65 }, mainAspect: 'Akses', labelAt: [-7.4, 112.74] },
	{ id: 'surabaya-timur', name: 'Surabaya Timur', short: 'Sby Timur', counts: { pos: 28, neu: 39, neg: 54 }, mainAspect: 'Legalitas tanah' },
	{ id: 'surabaya-barat', name: 'Surabaya Barat', short: 'Sby Barat', counts: { pos: 38, neu: 38, neg: 42 }, mainAspect: 'Akses' },
	{ id: 'mojokerto', name: 'Mojokerto', short: 'Mojokerto', counts: { pos: 28, neu: 25, neg: 25 }, mainAspect: 'Harga', labelAt: [-7.39, 112.51] },
	{ id: 'gresik', name: 'Gresik', short: 'Gresik', counts: { pos: 54, neu: 44, neg: 42 }, mainAspect: 'Harga', labelAt: [-7.25, 112.55] },
	{ id: 'surabaya-pusat', name: 'Surabaya Pusat', short: 'Sby Pusat', counts: { pos: 43, neu: 31, neg: 22 }, mainAspect: 'Keamanan' },
	{ id: 'surabaya-selatan', name: 'Surabaya Selatan', short: 'Sby Selatan', counts: { pos: 104, neu: 64, neg: 36 }, mainAspect: 'Fasilitas' },
	{ id: 'bangkalan', name: 'Bangkalan', short: 'Bangkalan', counts: { pos: 92, neu: 56, neg: 28 }, mainAspect: 'Akses', labelAt: [-7.13, 112.78] },
	{ id: 'lamongan', name: 'Lamongan', short: 'Lamongan', counts: { pos: 4, neu: 4, neg: 4 }, mainAspect: 'Keamanan', labelAt: [-7.19, 112.49] }
];

const shapeOf = new Map(
	boundaries.features.map((f) => [f.properties.id, f.geometry.coordinates as MultiPolygonCoords])
);

export function shapeFor(id: string): MultiPolygonCoords {
	const s = shapeOf.get(id);
	if (!s) throw new Error(`Batas wilayah '${id}' tidak ada di dashboard/boundaries.json`);
	return s;
}

export type Aspect = { name: string; counts: Counts };

export const aspects: Aspect[] = [
	{ name: 'Banjir', counts: { pos: 20, neu: 46, neg: 148 } },
	{ name: 'Legalitas tanah', counts: { pos: 17, neu: 66, neg: 43 } },
	{ name: 'Harga', counts: { pos: 67, neu: 119, neg: 82 } },
	{ name: 'Keamanan', counts: { pos: 67, neu: 38, neg: 27 } },
	{ name: 'Akses', counts: { pos: 150, neu: 70, neg: 61 } },
	{ name: 'Fasilitas', counts: { pos: 130, neu: 58, neg: 31 } }
];

/** Tren per 5 hari, urut dari periode terlama. */
export const trend: { label: string; counts: Counts }[] = [
	{ label: '8–12 Nov', counts: { pos: 84, neu: 62, neg: 54 } },
	{ label: '13–17', counts: { pos: 80, neu: 64, neg: 58 } },
	{ label: '18–22', counts: { pos: 77, neu: 66, neg: 61 } },
	{ label: '23–27', counts: { pos: 74, neu: 68, neg: 67 } },
	{ label: '28–2 Des', counts: { pos: 70, neu: 68, neg: 72 } },
	{ label: '3–7 Des', counts: { pos: 66, neu: 69, neg: 80 } }
];

export type CloudWord = {
	lemma: string;
	/** Bentuk asli yang paling sering muncul (mode "Kata asli"). */
	original: string;
	count: number;
	kind: Exclude<Sentiment, 'nodata'>;
};

// Urutan = urutan tampil (disusun seperti mockup).
export const cloudWords: CloudWord[] = [
	{ lemma: 'sertifikat', original: 'sertifikat', count: 19, kind: 'neu' },
	{ lemma: 'jangkau', original: 'terjangkau', count: 30, kind: 'pos' },
	{ lemma: 'macet', original: 'kemacetan', count: 58, kind: 'neg' },
	{ lemma: 'rawat', original: 'terawat', count: 22, kind: 'pos' },
	{ lemma: 'sengketa', original: 'bersengketa', count: 31, kind: 'neg' },
	{ lemma: 'aman', original: 'aman', count: 44, kind: 'pos' },
	{ lemma: 'tawar', original: 'ditawar', count: 12, kind: 'neu' },
	{ lemma: 'strategis', original: 'strategis', count: 64, kind: 'pos' },
	{ lemma: 'banjir', original: 'kebanjiran', count: 96, kind: 'neg' },
	{ lemma: 'akses', original: 'aksesnya', count: 82, kind: 'pos' },
	{ lemma: 'harga', original: 'harganya', count: 57, kind: 'neu' },
	{ lemma: 'genang', original: 'tergenang', count: 21, kind: 'neg' },
	{ lemma: 'nyaman', original: 'nyaman', count: 40, kind: 'pos' },
	{ lemma: 'tanah', original: 'tanah', count: 43, kind: 'neu' },
	{ lemma: 'rusak', original: 'rusak', count: 29, kind: 'neg' },
	{ lemma: 'dekat', original: 'dekat', count: 28, kind: 'pos' },
	{ lemma: 'bangun', original: 'pembangunan', count: 30, kind: 'neu' },
	{ lemma: 'mahal', original: 'mahal', count: 20, kind: 'neg' }
];

export type SampleText = {
	id: number;
	regionId: string;
	source: string;
	/** ISO yyyy-mm-dd */
	date: string;
	text: string;
	kind: Exclude<Sentiment, 'nodata'>;
	aspects: string[];
	/** Pasangan [kata asli, lemma] yang berubah saat lematisasi. */
	lemmaPairs: [string, string][];
	/** Lemma kata word cloud yang ada di teks ini (untuk filter klik kata). */
	words: string[];
};

// Tiap teks contoh ditulis dengan satu aspek.
const singleAspectTexts: (Omit<SampleText, 'aspects'> & { aspect: string })[] = [
	{
		id: 1,
		regionId: 'surabaya-utara',
		source: 'Media sosial',
		date: '2026-12-07',
		text: 'Setiap hujan deras jalan depan klaster kebanjiran, air menggenangi garasi.',
		kind: 'neg',
		aspect: 'Banjir',
		lemmaPairs: [['kebanjiran', 'banjir'], ['menggenangi', 'genang']],
		words: ['banjir', 'genang']
	},
	{
		id: 2,
		regionId: 'bangkalan',
		source: 'Ulasan',
		date: '2026-12-07',
		text: 'Aksesnya enak banget, dekat stasiun dan pintu tol. Lingkungannya nyaman.',
		kind: 'pos',
		aspect: 'Akses',
		lemmaPairs: [['aksesnya', 'akses'], ['lingkungannya', 'lingkung']],
		words: ['akses', 'dekat', 'nyaman']
	},
	{
		id: 3,
		regionId: 'gresik',
		source: 'Forum',
		date: '2026-12-06',
		text: 'Harga tanah di sini berapa ya per meter sekarang?',
		kind: 'neu',
		aspect: 'Harga',
		lemmaPairs: [],
		words: ['harga', 'tanah']
	},
	{
		id: 4,
		regionId: 'surabaya-selatan',
		source: 'Ulasan',
		date: '2026-12-06',
		text: 'Lokasinya strategis, fasilitasnya lengkap dan terawat.',
		kind: 'pos',
		aspect: 'Fasilitas',
		lemmaPairs: [['fasilitasnya', 'fasilitas'], ['terawat', 'rawat']],
		words: ['strategis', 'rawat']
	},
	{
		id: 5,
		regionId: 'sidoarjo',
		source: 'Media sosial',
		date: '2026-12-05',
		text: 'Kemacetan di jalan utama makin parah, berangkat kerja bisa dua jam.',
		kind: 'neg',
		aspect: 'Akses',
		lemmaPairs: [['kemacetan', 'macet'], ['berangkat', 'angkat']],
		words: ['macet']
	},
	{
		id: 6,
		regionId: 'surabaya-pusat',
		source: 'Berita',
		date: '2026-12-05',
		text: 'Kawasan pusat kota dinilai aman dan nyaman untuk keluarga muda.',
		kind: 'pos',
		aspect: 'Keamanan',
		lemmaPairs: [['dinilai', 'nilai']],
		words: ['aman', 'nyaman']
	},
	{
		id: 7,
		regionId: 'bangkalan',
		source: 'Media sosial',
		date: '2026-12-04',
		text: 'Harganya masih terjangkau, cicilan ringan untuk rumah pertama.',
		kind: 'pos',
		aspect: 'Harga',
		lemmaPairs: [['harganya', 'harga'], ['terjangkau', 'jangkau']],
		words: ['harga', 'jangkau']
	},
	{
		id: 8,
		regionId: 'surabaya-timur',
		source: 'Forum',
		date: '2026-12-04',
		text: 'Tanah kavling di sebelah masih bersengketa, sertifikat belum bisa dipecah.',
		kind: 'neg',
		aspect: 'Legalitas tanah',
		lemmaPairs: [['bersengketa', 'sengketa'], ['dipecah', 'pecah']],
		words: ['tanah', 'sengketa', 'sertifikat']
	},
	{
		id: 9,
		regionId: 'surabaya-barat',
		source: 'Media sosial',
		date: '2026-12-04',
		text: 'Ada yang tahu pembangunan tol di Benowo selesai kapan?',
		kind: 'neu',
		aspect: 'Akses',
		lemmaPairs: [['pembangunan', 'bangun']],
		words: ['bangun']
	},
	{
		id: 10,
		regionId: 'surabaya-selatan',
		source: 'Forum',
		date: '2026-12-03',
		text: 'Dekat sekolah dan rumah sakit, lokasinya strategis sekali.',
		kind: 'pos',
		aspect: 'Fasilitas',
		lemmaPairs: [['lokasinya', 'lokasi']],
		words: ['dekat', 'strategis']
	},
	{
		id: 11,
		regionId: 'surabaya-utara',
		source: 'Berita',
		date: '2026-12-03',
		text: 'Jalan lingkungan rusak dan tergenang sejak pekan lalu.',
		kind: 'neg',
		aspect: 'Banjir',
		lemmaPairs: [['tergenang', 'genang']],
		words: ['rusak', 'genang']
	},
	{
		id: 12,
		regionId: 'mojokerto',
		source: 'Forum',
		date: '2026-12-03',
		text: 'Rumah di perumahan ini masih bisa ditawar atau harga pas?',
		kind: 'neu',
		aspect: 'Harga',
		lemmaPairs: [['perumahan', 'rumah'], ['ditawar', 'tawar']],
		words: ['tawar', 'harga']
	},
	{
		id: 13,
		regionId: 'gresik',
		source: 'Ulasan',
		date: '2026-12-02',
		text: 'Akses ke tol baru bikin perjalanan ke Surabaya jauh lebih cepat.',
		kind: 'pos',
		aspect: 'Akses',
		lemmaPairs: [['perjalanan', 'jalan']],
		words: ['akses']
	},
	{
		id: 14,
		regionId: 'surabaya-timur',
		source: 'Berita',
		date: '2026-12-02',
		text: 'Pemkot mendata ulang sertifikat tanah warga di kawasan pesisir.',
		kind: 'neu',
		aspect: 'Legalitas tanah',
		lemmaPairs: [['mendata', 'data']],
		words: ['sertifikat', 'tanah']
	},
	{
		id: 15,
		regionId: 'sidoarjo',
		source: 'Ulasan',
		date: '2026-12-01',
		text: 'Harga rumah naik terus, terlalu mahal untuk gaji pekerja pabrik.',
		kind: 'neg',
		aspect: 'Harga',
		lemmaPairs: [],
		words: ['harga', 'mahal']
	},
	{
		id: 16,
		regionId: 'lamongan',
		source: 'Ulasan',
		date: '2026-12-01',
		text: 'Lingkungannya biasa saja, keamanan dijaga satpam bergantian.',
		kind: 'neu',
		aspect: 'Keamanan',
		lemmaPairs: [['lingkungannya', 'lingkung'], ['keamanan', 'aman'], ['dijaga', 'jaga']],
		words: ['aman']
	}
];
export const texts: SampleText[] = singleAspectTexts.map(({ aspect, ...t }) => ({ ...t, aspects: [aspect] }));
