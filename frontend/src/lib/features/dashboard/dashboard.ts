// Logika murni dashboard Ringkasan: ringkasan angka, peringkat, filter daftar teks, laporan.
// Aturan sentimen (skor, ambang, minimal teks) tetap dari #lib/sentiment.
import type { RegionPage } from '#lib/api.js';
import { classify, formatNumber, score, total, type Counts, type Sentiment } from '#lib/sentiment.js';

type Kind = Exclude<Sentiment, 'nodata'>;

export function sumCounts(list: readonly { counts: Counts }[]): Counts {
	return list.reduce(
		(a, { counts: c }) => ({ pos: a.pos + c.pos, neu: a.neu + c.neu, neg: a.neg + c.neg }),
		{ pos: 0, neu: 0, neg: 0 }
	);
}

/** Daerah yang punya teks dalam periode (peringkat, "Perlu perhatian", jumlah daerah). */
export function withData<R extends { counts: Counts }>(list: readonly R[]): R[] {
	return list.filter((r) => total(r.counts) > 0);
}

/** Angka keseluruhan: semua daerah + teks yang daerahnya tidak dikenali (tidak ada di peta). */
export function overallCounts(regions: readonly { counts: Counts }[], unmatched: Counts): Counts {
	return sumCounts([...regions, { counts: unmatched }]);
}

export type RegionNote = '' | 'Daerah tidak dikenali' | 'Tanpa daerah';

/**
 * Nama daerah satu teks di daftar teks. Dikenali → nama standar; tidak dikenali → nama mentah
 * dari dataset + keterangan; nama kosong (dataset tanpa kolom `daerah`) → "Tanpa daerah".
 */
export function textRegion(
	t: { regionId: string; regionName?: string },
	names: Record<string, string>
): { name: string; note: RegionNote } {
	if (t.regionId) return { name: names[t.regionId] ?? t.regionName ?? '', note: '' };
	const raw = (t.regionName ?? '').trim();
	return raw ? { name: raw, note: 'Daerah tidak dikenali' } : { name: '', note: 'Tanpa daerah' };
}

export type RankedRegion<R> = R & { total: number; score: number; kind: Sentiment };

/**
 * Peringkat daerah: skor terendah (paling perlu perhatian) di atas.
 * Daerah "Data kurang" selalu di bawah, karena skornya belum bisa dipercaya.
 */
export function rankRegions<R extends { counts: Counts }>(list: readonly R[]): RankedRegion<R>[] {
	return list
		.map((r) => ({ ...r, total: total(r.counts), score: score(r.counts), kind: classify(r.counts) }))
		.sort((a, b) => Number(a.kind === 'nodata') - Number(b.kind === 'nodata') || a.score - b.score);
}

/** Baris per halaman peringkat daerah (= RegionPageSize di backend/internal/summary/rank.go). */
export const REGION_PAGE_SIZE = 10;

/**
 * Satu halaman peringkat untuk data contoh (`?contoh`), aturan sama dengan `PageRegions` di Go:
 * `page` dijepit ke 1..totalPages; `focus` (id daerah) yang ada di peringkat mengalahkan `page`.
 */
export function pageRegions(
	ranked: readonly RankedRegion<{ id: string; name: string }>[],
	page: number,
	period: SummaryPeriod,
	focus?: string
): RegionPage {
	const n = ranked.length;
	const totalPages = Math.ceil(n / REGION_PAGE_SIZE);
	const at = focus ? ranked.findIndex((r) => r.id === focus) : -1;
	const want = at >= 0 ? Math.floor(at / REGION_PAGE_SIZE) + 1 : page;
	const p = Math.max(1, Math.min(want, totalPages));
	const start = (p - 1) * REGION_PAGE_SIZE;
	const items = ranked.slice(start, start + REGION_PAGE_SIZE).map((r, i) => ({
		rank: start + i + 1,
		id: r.id,
		name: r.name,
		total: r.total,
		score: r.score,
		kind: r.kind
	}));
	return { period, page: p, pageSize: REGION_PAGE_SIZE, total: n, totalPages, items };
}

/** Teks kontrol halaman: "11–20 dari 23 daerah". */
export function rangeLabel(p: Pick<RegionPage, 'page' | 'pageSize' | 'total'>): string {
	if (p.total === 0) return '0 daerah';
	const from = (p.page - 1) * p.pageSize + 1;
	const to = Math.min(p.page * p.pageSize, p.total);
	return `${formatNumber(from)}–${formatNumber(to)} dari ${formatNumber(p.total)} daerah`;
}

/** Daerah dengan skor terendah yang datanya cukup; undefined bila tidak ada yang negatif. */
export function needsAttention<R extends { counts: Counts }>(list: readonly R[]) {
	const worst = rankRegions(list)[0];
	return worst && worst.kind === 'neg' ? worst : undefined;
}

/** Semua daerah negatif, skor terendah dulu (kartu geser "Perlu perhatian" di HP). */
export function attentionList<R extends { counts: Counts }>(list: readonly R[]) {
	return rankRegions(list).filter((r) => r.kind === 'neg');
}

/** Aspek dengan teks negatif terbanyak; undefined bila tidak ada teks negatif yang menyebut aspek. */
function mostNegative<A extends { counts: Counts }>(list: readonly A[]): A | undefined {
	const top = [...list].sort((a, b) => b.counts.neg - a.counts.neg)[0];
	return top?.counts.neg ? top : undefined;
}

/**
 * Kalimat singkat tren keluhan untuk HP: "Keluhan naik dari 54 ke 80 per periode, terutama soal banjir."
 * Aspek disebut hanya bila keluhan naik.
 */
export function complaintInsight(
	periods: readonly { counts: Counts }[],
	aspectList: readonly { name: string; counts: Counts }[]
): string {
	if (periods.length < 2) return '';
	const first = periods[0].counts.neg;
	const last = periods[periods.length - 1].counts.neg;
	if (last === first) return `Keluhan tetap ${first} per periode.`;
	if (last < first) return `Keluhan turun dari ${first} ke ${last} per periode.`;
	const top = mostNegative(aspectList);
	const tail = top ? `, terutama soal ${top.name.toLowerCase()}` : '';
	return `Keluhan naik dari ${first} ke ${last} per periode${tail}.`;
}

/** Kalimat ringkasan tren teks negatif, plus aspek dengan teks negatif terbanyak. */
export function trendInsight(
	periods: readonly { counts: Counts }[],
	aspectList: readonly { name: string; counts: Counts }[]
): string {
	if (periods.length < 2) return '';
	const first = periods[0].counts.neg;
	const last = periods[periods.length - 1].counts.neg;
	const verb = last > first ? 'naik' : last < first ? 'turun' : 'tetap';
	const head =
		verb === 'tetap'
			? `Teks negatif tetap ${first} per periode.`
			: `Teks negatif ${verb} dari ${first} ke ${last} per periode.`;
	const top = mostNegative(aspectList);
	return top ? `${head} Aspek terbesarnya: ${top.name.toLowerCase()}.` : head;
}

export type TextFilter = {
	regionId?: string;
	word?: string;
	kind?: Kind;
	query?: string;
};

type FilterableText = { regionId: string; kind: Kind; text: string; words: string[] };

function matchesBase(t: FilterableText, f: TextFilter): boolean {
	if (f.regionId && t.regionId !== f.regionId) return false;
	if (f.word && !t.words.includes(f.word)) return false;
	const q = f.query?.trim().toLowerCase();
	if (q && !t.text.toLowerCase().includes(q)) return false;
	return true;
}

export function filterTexts<T extends FilterableText>(list: readonly T[], f: TextFilter): T[] {
	return list.filter((t) => matchesBase(t, f) && (!f.kind || t.kind === f.kind));
}

/** Jumlah per tab sentimen, mengikuti filter lain (daerah, kata, cari) tapi bukan tab itu sendiri. */
export function kindCounts(list: readonly FilterableText[], f: TextFilter) {
	const base = list.filter((t) => matchesBase(t, f));
	return {
		all: base.length,
		pos: base.filter((t) => t.kind === 'pos').length,
		neg: base.filter((t) => t.kind === 'neg').length,
		neu: base.filter((t) => t.kind === 'neu').length
	};
}

const dateFmt = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', timeZone: 'UTC' });

/** '2026-12-07' → '7 Des' */
export const formatShortDate = (iso: string) => dateFmt.format(new Date(`${iso}T00:00:00Z`));

const csvCell = (v: string | number) => {
	const s = String(v);
	return /[",\n]/.test(s) ? `"${s.replaceAll('"', '""')}"` : s;
};

/** Laporan CSV: ringkasan per daerah lalu per aspek. Skor memakai titik desimal agar mudah diolah. */
export function reportCsv(
	regionList: readonly { name: string; counts: Counts }[],
	aspectList: readonly { name: string; counts: Counts }[],
	meta: { area: string; period: string; sample: boolean }
): string {
	const label: Record<Sentiment, string> = {
		pos: 'Positif',
		neu: 'Netral',
		neg: 'Negatif',
		nodata: 'Data kurang'
	};
	const row = (kind: string, name: string, c: Counts) =>
		[kind, name, total(c), c.pos, c.neu, c.neg, score(c).toFixed(2), label[classify(c)]]
			.map(csvCell)
			.join(',');
	return [
		`# Ringkasan sentimen ${meta.area}${meta.sample ? ' (data contoh)' : ''}, ${meta.period}`,
		'jenis,nama,teks,positif,netral,negatif,skor,label',
		...rankRegions(regionList).map((r) => row('daerah', r.name, r.counts)),
		...aspectList.map((a) => row('aspek', a.name, a.counts))
	].join('\n');
}

// ── Isi per kartu ──────────────────────────────────────────────────────────────
// Dashboard bisa punya data tetapi satu kartu kosong (mis. dataset tanpa tanggal → tren kosong,
// model tanpa aspek → aspek kosong). Kartu tetap tampil dengan judulnya dan kerangka pucat.

const hasCounts = (c: Counts | undefined) => !!c && total(c) > 0;

/** Tren butuh minimal 2 periode dengan teks: satu batang belum menunjukkan tren. */
export const trendReady = (periods: readonly { counts: Counts }[] | undefined) =>
	(periods ?? []).filter((p) => hasCounts(p.counts)).length >= 2;

export const wordsReady = (words: readonly { count: number }[] | undefined) =>
	(words ?? []).some((w) => w.count > 0);

export const aspectsReady = (list: readonly { counts: Counts }[] | undefined) =>
	(list ?? []).some((a) => hasCounts(a.counts));

export const regionsReady = (list: readonly { counts: Counts }[] | undefined) =>
	(list ?? []).some((r) => hasCounts(r.counts));

/** Peta butuh minimal satu daerah yang punya batas wilayah. */
export const mapReady = (list: readonly { shape?: unknown[] }[] | undefined) =>
	(list ?? []).some((r) => Array.isArray(r.shape) && r.shape.length > 0);

export const textsReady = (list: readonly unknown[] | undefined) => (list ?? []).length > 0;

/** Kotak batas semua daerah [[lat, lng] barat daya, [lat, lng] timur laut]; cadangan bila API tidak
 *  mengirim tampilan awal peta. GeoJSON menyimpan [lng, lat]. */
export function shapesBounds(
	list: readonly { shape?: number[][][][] }[]
): [[number, number], [number, number]] | undefined {
	let s = Infinity,
		w = Infinity,
		n = -Infinity,
		e = -Infinity;
	for (const r of list)
		for (const poly of r.shape ?? [])
			for (const ring of poly)
				for (const [lng, lat] of ring) {
					s = Math.min(s, lat);
					n = Math.max(n, lat);
					w = Math.min(w, lng);
					e = Math.max(e, lng);
				}
	return Number.isFinite(s) ? [[s, w], [n, e]] : undefined;
}

/**
 * Subjudul daftar teks. `loaded` = teks yang dimuat (maks. 2.000 terbaru), `all` = seluruh teks
 * periode, `shown` = hitungan setelah filter daerah/kata. Terpotong (loaded < all) disebut.
 */
export function textsSubtitle(shown: number, loaded: number, all: number): string {
	if (all <= loaded) return `${formatNumber(shown)} contoh teks`;
	if (shown === loaded) return `${formatNumber(loaded)} teks terbaru dari ${formatNumber(all)}`;
	return `${formatNumber(shown)} dari ${formatNumber(loaded)} teks terbaru (total ${formatNumber(all)})`;
}

/** Kunci periode Ringkasan, sama persis dengan `?periode=` di `GET /api/summary`. */
export type SummaryPeriod = '30' | '90' | '365' | 'semua';

/** Pilihan pemilih periode, urut dari terpendek. Bawaan = yang pertama ("30"). */
export const SUMMARY_PERIODS: readonly { key: SummaryPeriod; label: string }[] = [
	{ key: '30', label: '30 hari' },
	{ key: '90', label: '90 hari' },
	{ key: '365', label: '1 tahun' },
	{ key: 'semua', label: 'Semua' }
];

/** Nilai `?periode=` dari URL; kosong atau tak dikenal → "30" (bawaan). */
export function parsePeriod(v: string | null): SummaryPeriod {
	return SUMMARY_PERIODS.find((p) => p.key === v)?.key ?? '30';
}

/** Panjang periode untuk "24 daerah · 30 hari"; `periodDays` dari respons untuk 30/90 hari. */
export function periodSpanLabel(key: SummaryPeriod, periodDays: number): string {
	if (key === 'semua') return 'semua periode';
	if (key === '365') return '1 tahun';
	return `${periodDays || Number(key)} hari`;
}

/** Satu kalimat saat periode terpilih tanpa teks; "semua" tidak pernah kosong (null). */
export function emptyPeriodText(key: SummaryPeriod): string | null {
	if (key === 'semua') return null;
	const span = key === '365' ? '1 tahun' : `${key} hari`;
	return `Tidak ada teks dalam ${span} terakhir. Pilih periode yang lebih panjang.`;
}

/** Kalimat saat periode (dan aspek) terpilih tanpa teks. Aspek '' = `emptyPeriodText`. */
export function emptyFilterText(key: SummaryPeriod, aspect: string): string {
	if (!aspect) return emptyPeriodText(key) ?? '';
	const about = `Tidak ada teks yang menyebut ${aspect.toLowerCase()}`;
	if (key === 'semua') return `${about}. Pilih aspek lain.`;
	const span = key === '365' ? '1 tahun' : `${key} hari`;
	return `${about} dalam ${span} terakhir. Pilih aspek lain atau periode yang lebih panjang.`;
}

/**
 * Judul kartu Tren: 6 batang, panjang batang = ceil(hari / 6) (aturan backend; untuk "semua"
 * `periodDays` sudah kelipatan 6). Batang ≤ 31 hari → "Tren per 5 hari"; < 365 hari → kira-kira
 * dalam bulan ("Tren per ±2 bulan" untuk 1 tahun); lebih panjang → dalam tahun.
 */
export function trendTitle(key: SummaryPeriod, periodDays: number): string {
	const bucket = Math.ceil((periodDays || Number(key) || 6) / 6);
	if (bucket <= 31) return `Tren per ${bucket} hari`;
	if (bucket < 365) return `Tren per ±${Math.round(bucket / 30)} bulan`;
	return `Tren per ±${Math.round(bucket / 365)} tahun`;
}

/** Query URL untuk periode terpilih: "30" (bawaan) tanpa `periode`, query lain tetap. '' = tanpa query. */
export function periodSearch(current: string | URLSearchParams, key: SummaryPeriod): string {
	const next = new URLSearchParams(current);
	if (key === '30') next.delete('periode');
	else next.set('periode', key);
	const s = next.toString();
	return s ? `?${s}` : '';
}

/** Query URL untuk filter aspek: '' (semua aspek) tanpa `aspek`, query lain tetap. '' = tanpa query. */
export function aspectSearch(current: string | URLSearchParams, aspect: string): string {
	const next = new URLSearchParams(current);
	if (aspect) next.set('aspek', aspect);
	else next.delete('aspek');
	const s = next.toString();
	return s ? `?${s}` : '';
}

/**
 * Filter daftar teks setelah data berganti (ganti periode): daerah yang tidak lagi punya teks dan
 * kata yang tidak lagi ada di word cloud dilepas, agar daftar teks tidak kosong tanpa alasan.
 */
export function keepFilters(
	f: { regionId?: string; word?: string },
	d: { regions: readonly { id: string; counts: Counts }[]; cloudWords: readonly { lemma: string }[] }
): { regionId: string | undefined; word: string | undefined } {
	const regionOk = !!f.regionId && withData(d.regions).some((r) => r.id === f.regionId);
	const wordOk = !!f.word && d.cloudWords.some((w) => w.lemma === f.word);
	return { regionId: regionOk ? f.regionId : undefined, word: wordOk ? f.word : undefined };
}
