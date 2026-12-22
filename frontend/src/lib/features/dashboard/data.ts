// Sumber data dashboard Ringkasan: `GET /api/summary?periode=` (tebakan model aktif dalam periode
// terpilih, bawaan 30 hari); `?contoh` (dev) memuat data contoh. Halaman mengenal tiga hasil:
// ada data → tampilkan; periode terpilih kosong tetapi ada teks di periode lain → kepala + pemilih
// periode + satu kalimat (`isEmptyPeriod`); tidak ada data ATAU gagal dimuat → tampilan kosong.
import type { MultiPolygonCoords } from '#lib/map/leaflet.js';
import { ApiError, getSummary, getSummaryRegions, type RegionPage } from '#lib/api.js';
import { total, type Sentiment } from '#lib/sentiment.js';
import { pageRegions, parsePeriod, rankRegions, sumCounts, withData, type SummaryPeriod } from './dashboard';
import * as sample from './sample-data';

export type SummaryRegion = sample.Region & { shape: MultiPolygonCoords };

export type SummaryText = {
	id: number;
	regionId: string;
	/** Nama mentah dari dataset; `regionId` kosong bila daerah tidak dikenali. */
	regionName?: string;
	source: string;
	date: string;
	text: string;
	kind: Exclude<Sentiment, 'nodata'>;
	/** Semua aspek yang disebut teks; bisa kosong. */
	aspects: string[];
	lemmaPairs: [string, string][];
	words: string[];
};

export type SummaryData = {
	/** true = data contoh (bukan dari database); disebut di subjudul. */
	sample: boolean;
	area: string;
	/** Periode yang dihitung backend (data contoh: "30"). */
	period: SummaryPeriod;
	/** Filter aspek yang dihitung backend; '' = semua teks. `aspects`/`aspectTexts` tidak ikut tersaring. */
	aspect: string;
	/** Pilihan filter Aspek; kosong (data contoh) = filter tidak tampil. */
	aspectNames: string[];
	/** Teks aktif bertanggal di semua periode; > 0 dengan periode kosong = `isEmptyPeriod`. */
	allTimeTotal: number;
	periodLabel: string;
	periodDays: number;
	sourcesLabel: string;
	/** Tampilan awal peta [[lat, lng] barat daya, [lat, lng] timur laut]; tanpa ini = semua daerah. */
	mapView?: [[number, number], [number, number]];
	regions: SummaryRegion[];
	aspects: sample.Aspect[];
	/** Teks yang menyebut minimal satu aspek; bukan jumlah `aspects` (satu teks bisa beberapa aspek). */
	aspectTexts: number;
	trend: { label: string; counts: sample.Region['counts'] }[];
	cloudWords: sample.CloudWord[];
	texts: SummaryText[];
	/** Teks yang daerahnya tidak dikenali: ikut hitungan keseluruhan, tidak ada di peta. */
	unmatched: sample.Region['counts'];
	/** false = word cloud tanpa lematisasi (lemma = kata asli). */
	lemmatized: boolean;
};

/** Ada yang bisa ditampilkan bila ada teks, di daerah mana pun atau yang tak dikenali. */
export function hasData(d: SummaryData | null | undefined): d is SummaryData {
	return !!d && total(sumCounts(d.regions)) + total(d.unmatched) > 0;
}

/** Periode/aspek terpilih tanpa teks, tetapi hasil aktif punya teks lain: filter tetap tampil. */
export function isEmptyPeriod(d: SummaryData): boolean {
	return d.allTimeTotal > 0 && !hasData(d);
}

/**
 * Rapikan data dari sumber mana pun (nanti: respons API) agar kartu tidak pernah menerima
 * `undefined`: bagian yang tidak dikirim = daftar kosong, teks yang tidak dikirim = ''.
 * Kartu yang daftarnya kosong menampilkan kerangka pucat (lihat CardEmpty).
 */
export function normalizeSummary(raw: Partial<SummaryData>): SummaryData {
	return {
		sample: raw.sample ?? false,
		area: raw.area ?? '',
		period: parsePeriod(raw.period ?? null),
		aspect: raw.aspect ?? '',
		aspectNames: raw.aspectNames ?? [],
		allTimeTotal: raw.allTimeTotal ?? 0,
		periodLabel: raw.periodLabel ?? '',
		periodDays: raw.periodDays ?? 0,
		sourcesLabel: raw.sourcesLabel ?? '',
		mapView: raw.mapView,
		regions: (raw.regions ?? []).map((r) => ({ ...r, shape: r.shape ?? [] })),
		aspects: raw.aspects ?? [],
		aspectTexts: raw.aspectTexts ?? 0,
		trend: raw.trend ?? [],
		cloudWords: raw.cloudWords ?? [],
		texts: raw.texts ?? [],
		unmatched: raw.unmatched ?? { pos: 0, neu: 0, neg: 0 },
		lemmatized: raw.lemmatized ?? false
	};
}

/** Bagian yang bisa dikosongkan lewat `?kosongkan=` (dev) untuk mencoba kartu kosong. */
const BLANKABLE = {
	tren: 'trend',
	kata: 'cloudWords',
	aspek: 'aspects',
	teks: 'texts'
} as const;

/** Bagian data contoh yang kosong secara bawaan di `?contoh`, agar kartu kosong ikut terlihat. */
export const CONTOH_KOSONG = ['aspek'];

/** Dev: `kosongkan=tren,kata,aspek,teks,peta,perhatian` mengosongkan bagian data contoh. */
export function blankParts(d: SummaryData, parts: string[]): SummaryData {
	const out: SummaryData = { ...d };
	for (const p of parts) {
		if (p in BLANKABLE) (out as Record<string, unknown>)[BLANKABLE[p as keyof typeof BLANKABLE]] = [];
		if (p === 'peta') out.regions = out.regions.map((r) => ({ ...r, shape: [] }));
		// Tanpa daerah negatif → kartu "Perlu perhatian" kosong (teks negatif dipindah ke netral).
		if (p === 'perhatian')
			out.regions = out.regions.map((r) => ({
				...r,
				counts: { ...r.counts, neu: r.counts.neu + r.counts.neg, neg: 0 }
			}));
	}
	return out;
}

function sampleSummary(): SummaryData {
	return {
		sample: true,
		area: sample.AREA_NAME,
		period: '30',
		// Data contoh hanya berupa jumlah jadi: tidak bisa disaring per aspek.
		aspect: '',
		aspectNames: [],
		allTimeTotal: total(sumCounts(sample.regions)),
		periodLabel: sample.PERIOD_LABEL,
		periodDays: sample.PERIOD_DAYS,
		sourcesLabel: sample.SOURCES_LABEL,
		// Kota Surabaya di tengah, kabupaten sekitarnya terlihat sebagian.
		mapView: [
			[-7.43, 112.455],
			[-7.13, 112.9]
		],
		regions: sample.regions.map((r) => ({ ...r, shape: sample.shapeFor(r.id) })),
		aspects: sample.aspects,
		aspectTexts: total(sumCounts(sample.aspects)),
		trend: sample.trend,
		cloudWords: sample.cloudWords,
		texts: sample.texts,
		unmatched: { pos: 0, neu: 0, neg: 0 },
		lemmatized: true
	};
}

/** Ringkasan dari API; aspek tak dikenal (mis. `?aspek=` diketik sendiri) → semua aspek. */
async function fetchSummary(period: SummaryPeriod, aspect: string): Promise<Partial<SummaryData>> {
	try {
		return await getSummary(period, aspect);
	} catch (err) {
		if (aspect && err instanceof ApiError && err.code === 'invalid_aspect') return getSummary(period);
		throw err;
	}
}

type SummaryUrl = { searchParams: { has(name: string): boolean; get(name: string): string | null } };

/** Hasil muat: ada data (termasuk periode kosong), tidak ada data sama sekali, atau galat. Dipakai Peta Daerah juga. */
export type Load<T> = { kind: 'data'; data: T } | { kind: 'empty' } | { kind: 'error' };
export type SummaryLoad = Load<SummaryData>;

/**
 * Muat ringkasan. `null` = tidak ada data untuk ditampilkan, termasuk saat gagal dimuat
 * (galatnya dicatat ke console). Halaman memakai `loadSummaryState` agar galat saat memuat
 * ulang bisa dibedakan (`nextSummaryView`).
 */
export async function loadSummary(url: SummaryUrl): Promise<SummaryData | null> {
	const r = await loadSummaryState(url);
	return r.kind === 'data' ? r.data : null;
}

/**
 * Bawaan: ambil dari `GET /api/summary?periode=&aspek=` (dari URL; tak dikenal → "30" / semua aspek).
 * Periode terpilih kosong tetapi `allTimeTotal > 0` → `data` (`isEmptyPeriod`: pemilih periode
 * tetap tampil); tidak ada teks sama sekali → `empty`; galat → `error` (dicatat ke console).
 * Saat dev, `?contoh` memuat data contoh yang **sengaja tidak lengkap** (aspek kosong, lihat
 * CONTOH_KOSONG) agar kartu kosong ikut terlihat. `?contoh&lengkap` = semua bagian terisi;
 * `?contoh&kosongkan=tren,kata,aspek,teks,peta,perhatian` = pilih sendiri bagian yang dikosongkan.
 */
export async function loadSummaryState(url: SummaryUrl): Promise<SummaryLoad> {
	try {
		if (import.meta.env.DEV && url.searchParams.has('contoh')) {
			const chosen = url.searchParams.get('kosongkan');
			const parts = url.searchParams.has('lengkap')
				? []
				: chosen === null
					? CONTOH_KOSONG
					: chosen.split(',').map((s) => s.trim()).filter(Boolean);
			const data = normalizeSummary(blankParts(sampleSummary(), parts));
			return hasData(data) ? { kind: 'data', data } : { kind: 'empty' };
		}
		const data = normalizeSummary(
			await fetchSummary(parsePeriod(url.searchParams.get('periode')), url.searchParams.get('aspek') ?? '')
		);
		return hasData(data) || isEmptyPeriod(data) ? { kind: 'data', data } : { kind: 'empty' };
	} catch (err) {
		console.error('Ringkasan dashboard gagal dimuat', err);
		return { kind: 'error' };
	}
}

export type ViewState<T> =
	| { status: 'loading' }
	| { status: 'ready'; data: T; failed: boolean }
	| { status: 'empty' };
export type SummaryViewState = ViewState<SummaryData>;

/** Catatan kecil saat ganti periode/aspek gagal (disertai tombol "Coba lagi"); tampilan sebelumnya tetap. */
export const RELOAD_ERROR_TEXT = 'Gagal memuat pilihan ini.';

/**
 * Tampilan berikutnya setelah satu muat. Galat saat memuat ulang (sudah pernah tampil) → data
 * sebelumnya tetap dengan `failed: true` (pemilih periode tetap bisa dipakai); galat pada muat
 * pertama dan "tidak ada data" → `EmptyDashboard`.
 */
export function nextSummaryView<T>(prev: ViewState<T>, load: Load<T>): ViewState<T> {
	if (load.kind === 'data') return { status: 'ready', data: load.data, failed: false };
	if (load.kind === 'error' && prev.status === 'ready') return { ...prev, failed: true };
	return { status: 'empty' };
}

/**
 * Awal satu muat (ganti periode atau "Coba lagi"): catatan galat sebelumnya dihapus; data lama
 * tetap tampil sampai hasil baru datang.
 */
export function startReload<T>(prev: ViewState<T>): ViewState<T> {
	return prev.status === 'ready' && prev.failed ? { ...prev, failed: false } : prev;
}

/** Kartu Peringkat daerah: muat pertama, gagal pada muat pertama, atau satu halaman tampil. */
export type RankView =
	| { status: 'loading' }
	| { status: 'error' }
	| { status: 'ready'; page: RegionPage; busy: boolean; failed: boolean };

/**
 * Satu halaman peringkat daerah (10 baris). Data contoh → dipotong di browser (`pageRegions`), tanpa
 * request; selain itu `GET /api/summary/regions` dengan periode **data yang tampil** (`d.period`), agar
 * peringkat cocok dengan peta. `focus` (id daerah) → halaman tempat daerah itu. Galat → null (dicatat).
 */
export async function loadRegionPage(d: SummaryData, page: number, focus?: string): Promise<RegionPage | null> {
	if (d.sample) return pageRegions(rankRegions(withData(d.regions)), page, d.period, focus);
	try {
		return await getSummaryRegions(d.period, { page, daerah: focus, aspek: d.aspect });
	} catch (err) {
		console.error('Peringkat daerah gagal dimuat', err);
		return null;
	}
}

/** Awal satu muat halaman: halaman lama tetap tampil (diredupkan) dan catatan galat dihapus. */
export function startRankLoad(prev: RankView): RankView {
	return prev.status === 'ready' ? { ...prev, busy: true, failed: false } : { status: 'loading' };
}

/**
 * Tampilan berikutnya setelah satu muat halaman. Halaman dari respons yang dipakai (server bisa
 * menjepitnya). Gagal setelah pernah tampil → halaman lama + `failed`; gagal pertama → `error`.
 */
export function nextRankView(prev: RankView, page: RegionPage | null): RankView {
	if (page) return { status: 'ready', page, busy: false, failed: false };
	return prev.status === 'ready' ? { ...prev, busy: false, failed: true } : { status: 'error' };
}

/**
 * Penjaga "data benar-benar berganti": benar pada panggilan pertama dan bila objeknya lain (`!==`) dari
 * panggilan sebelumnya. `SummaryPage` mengganti objek `view` saat muat ulang gagal / "Coba lagi"
 * (`{ ...prev, failed }`) tanpa mengganti `data`, dan efek yang membaca `data` ikut terpicu; tanpa
 * penjaga ini peringkat kembali ke halaman 1.
 */
export function changedRef<T>(): (value: T) => boolean {
	let seen = false;
	let last: T | undefined;
	return (value) => {
		const changed = !seen || value !== last;
		seen = true;
		last = value;
		return changed;
	};
}

/** Daerah terpilih (mis. diklik di peta) tidak ada di halaman yang tampil → muat halamannya. */
export function needsFocusLoad(view: RankView, regionId?: string): boolean {
	return !!regionId && view.status === 'ready' && !view.page.items.some((r) => r.id === regionId);
}

/**
 * Hanya hasil permintaan terakhir yang dipakai (penghitung permintaan): ganti periode dua kali
 * dengan cepat → respons pilihan lama yang datang belakangan `current: false` dan diabaikan.
 * `cancel()` (mis. saat halaman ditutup) membuat permintaan yang sedang berjalan ikut usang.
 */
export function latestOnly<A extends unknown[], T>(fn: (...args: A) => Promise<T>) {
	let seq = 0;
	return {
		run(...args: A): Promise<{ current: boolean; value: T }> {
			const id = ++seq;
			return fn(...args).then((value) => ({ current: id === seq, value }));
		},
		cancel() {
			seq++;
		}
	};
}
