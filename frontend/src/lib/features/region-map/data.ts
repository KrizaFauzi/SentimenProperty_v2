// Sumber data halaman Peta Daerah: `GET /api/map?periode=` (tebakan model aktif akun dalam periode
// terpilih); `?contoh` (dev) memuat data contoh. Aturan tampilan sama dengan Ringkasan
// (dashboard/data.ts). Rancangan: prompt/Feature-BE/MAP.md.
import type { MultiPolygonCoords } from '#lib/map/leaflet.js';
import { getRegionMap, type RegionMapJSON } from '#lib/api.js';
import { parsePeriod, SUMMARY_PERIODS } from '#lib/features/dashboard/dashboard.js';
import type { Load } from '#lib/features/dashboard/data.js';
import * as summary from '#lib/features/dashboard/sample-data.js';
import { total, type Counts, type Sentiment } from '#lib/sentiment.js';
import { regionCounts, tableReady, textsFor, type CellTable, type Level } from './region-map';
import * as sample from './sample-data';

export type MapRegionDef = {
	id: string;
	name: string;
	/** Nama pendek untuk label di peta. */
	short: string;
	shape: MultiPolygonCoords;
	labelAt?: [number, number];
};

export type MapText = {
	id: number;
	regionId: string;
	text: string;
	/** ISO yyyy-mm-dd. */
	date: string;
	kind: Exclude<Sentiment, 'nodata'>;
	/** Semua aspek yang disebut teks; bisa kosong. */
	aspects: string[];
};

export type LevelData = {
	/** Urutan = urutan baris tabel daerah × aspek. */
	regions: MapRegionDef[];
	/** Kunci periode → jumlah per daerah. Data API hanya berisi periode yang dimuat. */
	cells: Record<string, CellTable>;
};

export type RegionMapData = {
	/** true = data contoh (bukan dari database); disebut di subjudul. */
	sample: boolean;
	area: string;
	/** Pilihan periode. */
	periods: { key: string; label: string }[];
	/** Periode yang tampil pertama (data contoh) atau yang dihitung backend. */
	period: string;
	/** Kunci periode → rentang tanggal ("21 Nov – 20 Des 2026"). */
	periodLabels: Record<string, string>;
	/** Teks aktif bertanggal di semua periode; > 0 dengan periode kosong = `isEmptyPeriod`. */
	allTimeTotal: number;
	/** Kosong = filter dan tabel aspek tidak ditampilkan. */
	aspects: string[];
	/** Teks di peta yang tidak menyebut aspek apa pun (hanya masuk "Semua aspek"). */
	noAspect: number;
	/** Tampilan awal peta [[lat, lng] barat daya, [lat, lng] timur laut]; tanpa ini = semua daerah. */
	mapView?: [[number, number], [number, number]];
	levels: Record<Level, LevelData>;
	/** Teks yang daerahnya tidak dikenali: tidak ada di peta maupun rincian. */
	unmatched: Counts;
	/** Contoh teks satu periode, terbaru dulu; tanpa daerah = seluruh area. */
	texts: (f: { period: string; regionId?: string; aspect?: string }) => MapText[];
};

const emptyLevel = (): LevelData => ({ regions: [], cells: {} });

/** Ada teks aktif di periode mana pun (termasuk periode yang tidak sedang tampil). */
export function hasData(d: RegionMapData): boolean {
	return (
		d.allTimeTotal > 0 ||
		Object.values(d.levels).some((l) => Object.values(l.cells).some((t) => tableReady(t)))
	);
}

/** Periode yang dimuat tanpa teks sama sekali, tetapi ada teks di periode lain: pemilih tetap tampil. */
export function isEmptyPeriod(d: RegionMapData): boolean {
	return !d.sample && !tableReady(d.levels.wilayah.cells[d.period]) && total(d.unmatched) === 0;
}

/** Pilihan Tingkat hanya berguna bila Kawasan punya daerah; data contoh menampilkan semua filter. */
export const showLevels = (d: RegionMapData) => d.sample || d.levels.kawasan.regions.length > 0;

/** Daerah terpilih setelah data berganti: tetap bila masih punya teks, selain itu dilepas. */
export function keepRegion(d: RegionMapData, regionId: string | undefined): string | undefined {
	const table = d.levels.wilayah.cells[d.period];
	return regionId && table && total(regionCounts(table, regionId)) > 0 ? regionId : undefined;
}

/** Respons `GET /api/map` → data tampilan. Tingkat Kawasan belum ada di API. */
export function fromApi(raw: RegionMapJSON): RegionMapData {
	const byRegion = new Map(raw.regions.map((r) => [r.id, r.texts]));
	return {
		sample: false,
		area: raw.area,
		periods: SUMMARY_PERIODS.map((p) => ({ ...p })),
		period: raw.period,
		periodLabels: { [raw.period]: raw.periodLabel },
		allTimeTotal: raw.allTimeTotal,
		aspects: raw.aspects,
		noAspect: raw.noAspect,
		levels: {
			wilayah: {
				regions: raw.regions.map(({ id, name, short, shape }) => ({ id, name, short, shape })),
				cells: {
					[raw.period]: Object.fromEntries(
						raw.regions.map((r) => [r.id, { all: r.counts, aspects: r.cells }])
					)
				}
			},
			kawasan: emptyLevel()
		},
		unmatched: raw.unmatched,
		texts: ({ regionId, aspect }) =>
			(regionId ? (byRegion.get(regionId) ?? []) : raw.areaTexts).filter(
				(t) => !aspect || t.aspects.includes(aspect)
			)
	};
}

function sampleRegionMap(): RegionMapData {
	const byId = new Map(summary.regions.map((r) => [r.id, r]));
	return {
		sample: true,
		area: summary.AREA_NAME,
		periods: sample.PERIODS.map((p) => ({ key: String(p.days), label: `${p.days} hari` })),
		period: String(sample.PERIODS.at(-1)!.days),
		periodLabels: Object.fromEntries(sample.PERIODS.map((p) => [String(p.days), p.label])),
		allTimeTotal: 0,
		aspects: [...sample.ASPECTS],
		noAspect: 0,
		// Sama dengan Ringkasan: Kota Surabaya di tengah, kabupaten sekitarnya sebagian.
		mapView: [
			[-7.43, 112.455],
			[-7.13, 112.9]
		],
		levels: {
			wilayah: {
				regions: sample.REGION_ORDER.map((id) => {
					const r = byId.get(id)!;
					return { id, name: r.name, short: r.short, labelAt: r.labelAt, shape: summary.shapeFor(id) };
				}),
				cells: sample.cells
			},
			// Batas kawasan (kecamatan/kelurahan) belum ada: tingkat ini tampil kosong.
			kawasan: emptyLevel()
		},
		unmatched: { pos: 0, neu: 0, neg: 0 },
		texts: ({ period, regionId, aspect }) =>
			textsFor(summary.texts, { end: sample.END_DATE, days: Number(period), regionId, aspect })
	};
}

/**
 * Muat Peta Daerah untuk `?periode=` di URL (tak dikenal → "30"). Periode kosong tetapi ada teks di
 * periode lain → `data` (`isEmptyPeriod`); tidak ada teks sama sekali → `empty`; galat → `error`
 * (dicatat ke console). Saat dev, `?contoh` memuat data contoh tanpa request.
 */
export async function loadRegionMap(url: {
	searchParams: { has(name: string): boolean; get(name: string): string | null };
}): Promise<Load<RegionMapData>> {
	try {
		const data =
			import.meta.env.DEV && url.searchParams.has('contoh')
				? sampleRegionMap()
				: fromApi(await getRegionMap(parsePeriod(url.searchParams.get('periode'))));
		return hasData(data) ? { kind: 'data', data } : { kind: 'empty' };
	} catch (err) {
		console.error('Data peta daerah gagal dimuat', err);
		return { kind: 'error' };
	}
}
