// Data CONTOH untuk landing page. Tidak berasal dari backend dan selalu
// ditampilkan dengan label "Data hanyalah contoh".
import type { MapRegion, MultiPolygonCoords } from '#lib/map/leaflet.js';
import { classify, type Counts } from '#lib/sentiment.js';
import type { CloudWord } from '#lib/features/dashboard/sample-data.js';
// Batas daerah: BPS via geoBoundaries (CC BY 3.0 IGO), sudah disederhanakan.
import boundaries from './boundaries.json';

const shapeOf = new Map(
	boundaries.features.map((f) => [f.properties.id, f.geometry.coordinates as MultiPolygonCoords])
);

function shape(id: string): MultiPolygonCoords {
	const s = shapeOf.get(id);
	if (!s) throw new Error(`Batas wilayah '${id}' tidak ada di boundaries.json`);
	return s;
}

export type RegionSample = {
	name: string;
	mainAspect: string;
	topWords: string[];
	counts: Counts;
	interpretation: string;
	/** id fitur di boundaries.json. */
	id: string;
};

export const regions: RegionSample[] = [
	{
		name: 'Jakarta Selatan',
		mainAspect: 'Fasilitas',
		topWords: ['strategis', 'nyaman', 'aman'],
		counts: { pos: 108, neu: 55, neg: 41 },
		interpretation: 'Warga cenderung puas, terutama soal fasilitas.',
		id: 'jakarta-selatan'
	},
	{
		name: 'Surabaya',
		mainAspect: 'Banjir',
		topWords: ['genangan', 'macet', 'banjir'],
		counts: { pos: 39, neu: 56, neg: 91 },
		interpretation: 'Keluhan genangan dan banjir mendominasi saat musim hujan.',
		id: 'surabaya'
	},
	{
		name: 'Bandung',
		mainAspect: 'Akses',
		topWords: ['asri', 'macet', 'sejuk'],
		counts: { pos: 50, neu: 52, neg: 40 },
		interpretation: 'Pendapat terbelah: lingkungan asri, tetapi akses sering macet.',
		id: 'bandung'
	},
	{
		name: 'Sidoarjo',
		mainAspect: 'Harga',
		topWords: ['harga', 'sertifikat', 'akses'],
		counts: { pos: 5, neu: 4, neg: 3 },
		interpretation: 'Teks belum cukup untuk disimpulkan. Tunggu data periode berikutnya.',
		id: 'sidoarjo'
	}
];

/** Daerah contoh carousel sebagai poligon peta. */
export const regionMarkers: MapRegion[] = regions.map((r) => ({
	id: r.id,
	name: r.name,
	shape: shape(r.id),
	kind: classify(r.counts)
}));

/** Peta di kartu "Peta Daerah" (bagian Fitur): daerah contoh + beberapa kota lain di Jawa. */
export const featureMapRegions: MapRegion[] = [
	...regionMarkers,
	{ id: 'bekasi', name: 'Bekasi', shape: shape('bekasi'), kind: 'neg' },
	{ id: 'semarang', name: 'Semarang', shape: shape('semarang'), kind: 'neg' },
	{ id: 'yogyakarta', name: 'Yogyakarta', shape: shape('yogyakarta'), kind: 'pos' },
	{ id: 'malang', name: 'Malang', shape: shape('malang'), kind: 'nodata' }
];

export const daerahOptions = ['Surabaya', 'Jakarta Selatan', 'Bandung', 'Sidoarjo', 'Malang'];
export const aspekOptions = [
	'Semua aspek',
	'Harga',
	'Akses',
	'Banjir',
	'Keamanan',
	'Fasilitas',
	'Legalitas tanah'
];
export const periodeOptions = ['30 hari terakhir', '7 hari terakhir', '90 hari terakhir'];

const word = (lemma: string, count: number, kind: CloudWord['kind']): CloudWord => ({
	lemma,
	original: lemma,
	count,
	kind
});

/** Kata contoh kartu Word Cloud (bagian Fitur); posisinya dihitung d3-cloud. */
export const cloudWords: CloudWord[] = [
	word('banjir', 96, 'neg'),
	word('strategis', 90, 'pos'),
	word('akses', 58, 'neu'),
	word('harga', 54, 'neu'),
	word('nyaman', 40, 'pos'),
	word('macet', 38, 'neg'),
	word('aman', 36, 'pos'),
	word('fasilitas', 26, 'neu'),
	word('rusak', 24, 'neg'),
	word('bersih', 20, 'pos'),
	word('genangan', 18, 'neg'),
	word('asri', 17, 'pos'),
	word('sertifikat', 16, 'neu'),
	word('bising', 14, 'neg'),
	word('sejuk', 13, 'pos'),
	word('cicilan', 12, 'neu')
];

export const preprocessSteps = ['Case folding', 'Hapus stopword', 'Lemmatisasi'];
export const trainingProgress = 72;

export const modelVersions = ['v1', 'v2', 'v3'] as const;
export const activeModel = 'v2';

export const datasets = [
	{ file: 'ulasan_properti_contoh.csv', rows: 3000 },
	{ file: 'media_sosial_okt.csv', rows: 1850 }
];

export const steps = [
	{ title: 'Unggah data', body: 'File CSV berisi teks warga, daerah, dan tanggalnya.' },
	{ title: 'Anotasi', body: 'Model Hugging Face memberi label sentimen sebagai bahan belajar.' },
	{ title: 'Latih model', body: 'Teks dirapikan ke kata dasar, lalu model Anda dilatih dan diuji.' },
	{ title: 'Baca hasil', body: 'Aktifkan model; tebakannya mengisi Ringkasan dan Peta Daerah.' }
];

/** Sebelum → sesudah preprocessing. */
export const tokenPairs = [
	{ raw: 'aksesnya', clean: 'akses' },
	{ raw: 'tidak', clean: 'tidak' },
	{ raw: 'macet', clean: 'macet' },
	{ raw: 'tapi', clean: 'tapi' },
	{ raw: 'sering', clean: 'sering' },
	{ raw: 'kebanjiran', clean: 'banjir' }
];
