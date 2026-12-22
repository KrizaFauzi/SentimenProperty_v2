import { afterEach, describe, expect, it, vi } from 'vitest';
import { attentionList, aspectsReady, mapReady, regionsReady, textsReady, trendReady, wordsReady } from './dashboard';
import {
	changedRef,
	hasData,
	isEmptyPeriod,
	latestOnly,
	loadRegionPage,
	loadSummary,
	loadSummaryState,
	needsFocusLoad,
	nextRankView,
	nextSummaryView,
	normalizeSummary,
	startRankLoad,
	startReload,
	type RankView,
	type SummaryData
} from './data';
import type { RegionPage } from '#lib/api.js';

function stubApi(status: number, body: unknown) {
	vi.stubGlobal(
		'fetch',
		vi.fn(async () => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))
	);
}
afterEach(() => {
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

const region = (pos: number, neu = 0, neg = 0) => ({
	id: '3578',
	name: 'Kota Surabaya',
	short: 'Surabaya',
	counts: { pos, neu, neg },
	mainAspect: '',
	shape: []
});
const text = {
	id: 1,
	regionId: '3578',
	regionName: 'KOTA SURABAYA',
	source: 'Twitter',
	date: '2026-12-19',
	text: 'rumah bagus',
	kind: 'pos',
	aspects: [],
	lemmaPairs: [],
	words: []
};

describe('hasData', () => {
	it('kosong bila null, tanpa daerah, atau semua daerah 0 teks', async () => {
		const d = (await loadSummary(new URL('http://x/dashboard?contoh'))) as SummaryData;
		expect(hasData(d)).toBe(true);
		expect(hasData(null)).toBe(false);
		expect(hasData({ ...d, regions: [] })).toBe(false);
		const zero = d.regions.map((r) => ({ ...r, counts: { pos: 0, neu: 0, neg: 0 } }));
		expect(hasData({ ...d, regions: zero })).toBe(false);
	});
});

describe('loadSummary', () => {
	it('?contoh memuat data contoh (dev)', async () => {
		expect((await loadSummary(new URL('http://x/dashboard?contoh')))?.sample).toBe(true);
	});

	it('tanpa ?contoh memuat dari API', async () => {
		stubApi(200, { sample: false, area: 'Jawa Timur', regions: [region(2)], texts: [text] });
		const d = await loadSummary(new URL('http://x/dashboard'));
		expect(d?.sample).toBe(false);
		expect(d?.area).toBe('Jawa Timur');
		expect(d?.texts).toHaveLength(1);
	});

	it('API kosong (tanpa teks 30 hari) → null', async () => {
		stubApi(200, { area: 'Jawa Timur', regions: [region(0)], unmatched: { pos: 0, neu: 0, neg: 0 } });
		expect(await loadSummary(new URL('http://x/dashboard'))).toBeNull();
	});

	it('hanya teks tak dikenali tetap ada data', async () => {
		stubApi(200, { area: 'Jawa Timur', regions: [region(0)], unmatched: { pos: 1, neu: 0, neg: 0 } });
		expect(await loadSummary(new URL('http://x/dashboard'))).not.toBeNull();
	});

	it('API gagal → null', async () => {
		const err = vi.spyOn(console, 'error').mockImplementation(() => {});
		stubApi(500, { error: { code: 'internal', message: 'x' } });
		expect(await loadSummary(new URL('http://x/dashboard'))).toBeNull();
		expect(err).toHaveBeenCalled();
	});

	it('?contoh bawaan tidak lengkap (aspek kosong); ?contoh&lengkap terisi semua', async () => {
		const partial = (await loadSummary(new URL('http://x/dashboard?contoh'))) as SummaryData;
		expect(aspectsReady(partial.aspects)).toBe(false);
		expect(trendReady(partial.trend)).toBe(true);
		const full = (await loadSummary(new URL('http://x/dashboard?contoh&lengkap'))) as SummaryData;
		expect(aspectsReady(full.aspects)).toBe(true);
		const onlyWords = (await loadSummary(new URL('http://x/dashboard?contoh&kosongkan=kata'))) as SummaryData;
		expect(trendReady(onlyWords.trend)).toBe(true);
		expect(wordsReady(onlyWords.cloudWords)).toBe(false);
	});
});

describe('normalizeSummary & kosongkan (dev)', () => {
	it('bagian yang tidak dikirim jadi daftar kosong, bukan undefined', () => {
		const d = normalizeSummary({ area: 'X' });
		expect(d.trend).toEqual([]);
		expect(d.cloudWords).toEqual([]);
		expect(d.aspects).toEqual([]);
		expect(d.aspectTexts).toBe(0);
		expect(d.texts).toEqual([]);
		expect(d.regions).toEqual([]);
		expect(hasData(d)).toBe(false);
	});

	it('normalizeSummary mengisi unmatched {0,0,0} dan lemmatized false', () => {
		const d = normalizeSummary({});
		expect(d.unmatched).toEqual({ pos: 0, neu: 0, neg: 0 });
		expect(d.lemmatized).toBe(false);
	});

	it('?kosongkan= mengosongkan bagian tertentu, dashboard tetap ada', async () => {
		const d = (await loadSummary(
			new URL('http://x/dashboard?contoh&kosongkan=tren,kata,aspek,teks,peta,perhatian')
		)) as SummaryData;
		expect(hasData(d)).toBe(true);
		expect(trendReady(d.trend)).toBe(false);
		expect(wordsReady(d.cloudWords)).toBe(false);
		expect(aspectsReady(d.aspects)).toBe(false);
		expect(textsReady(d.texts)).toBe(false);
		expect(mapReady(d.regions)).toBe(false);
		expect(attentionList(d.regions)).toEqual([]);
		expect(regionsReady(d.regions)).toBe(true);
	});
});

describe('isi per kartu', () => {
	const c = (pos: number, neu = 0, neg = 0) => ({ counts: { pos, neu, neg } });
	it('tren butuh minimal 2 periode berisi', () => {
		expect(trendReady(undefined)).toBe(false);
		expect(trendReady([c(5)])).toBe(false);
		expect(trendReady([c(5), c(0)])).toBe(false);
		expect(trendReady([c(5), c(1)])).toBe(true);
	});
	it('kata, aspek, daerah, peta, teks', () => {
		expect(wordsReady([{ count: 0 }])).toBe(false);
		expect(wordsReady([{ count: 3 }])).toBe(true);
		expect(aspectsReady([c(0)])).toBe(false);
		expect(regionsReady([c(0, 1)])).toBe(true);
		expect(mapReady([{ shape: [] }])).toBe(false);
		expect(mapReady([{ shape: [[[[1, 2]]]] }])).toBe(true);
		expect(textsReady([])).toBe(false);
	});
});

describe('periode ringkasan', () => {
	it('loadSummary meneruskan ?periode= ke API; tanpa query / tak dikenal → 30', async () => {
		stubApi(200, { period: '90', regions: [region(2)], texts: [text], allTimeTotal: 5 });
		await loadSummary(new URL('http://x/dashboard?periode=90'));
		expect(fetch).toHaveBeenLastCalledWith('/api/summary?periode=90', undefined);
		await loadSummary(new URL('http://x/dashboard?periode=semua'));
		expect(fetch).toHaveBeenLastCalledWith('/api/summary?periode=semua', undefined);
		await loadSummary(new URL('http://x/dashboard'));
		expect(fetch).toHaveBeenLastCalledWith('/api/summary?periode=30', undefined);
		await loadSummary(new URL('http://x/dashboard?periode=7'));
		expect(fetch).toHaveBeenLastCalledWith('/api/summary?periode=30', undefined);
	});

	it('loadSummary meneruskan ?aspek=, dan peringkat memakai aspek data yang tampil', async () => {
		stubApi(200, { period: '90', aspect: 'Legalitas tanah', regions: [region(2)], texts: [text], allTimeTotal: 5 });
		const d = (await loadSummary(new URL('http://x/dashboard?periode=90&aspek=Legalitas+tanah'))) as SummaryData;
		expect(fetch).toHaveBeenLastCalledWith('/api/summary?periode=90&aspek=Legalitas%20tanah', undefined);
		await loadRegionPage(d, 2);
		expect(fetch).toHaveBeenLastCalledWith(
			'/api/summary/regions?periode=90&aspek=Legalitas%20tanah&page=2',
			undefined
		);
	});

	it('aspek tak dikenal di URL → dimuat ulang tanpa aspek, bukan galat', async () => {
		const json = (status: number, body: unknown) =>
			new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
		const mock = vi
			.fn()
			.mockResolvedValueOnce(json(400, { error: { code: 'invalid_aspect', message: 'x' } }))
			.mockResolvedValueOnce(json(200, { regions: [region(2)], texts: [text], allTimeTotal: 2 }));
		vi.stubGlobal('fetch', mock);
		const d = await loadSummary(new URL('http://x/dashboard?aspek=ngawur'));
		expect(d?.aspect).toBe('');
		expect(mock).toHaveBeenLastCalledWith('/api/summary?periode=30', undefined);
	});

	it('normalizeSummary mengisi period dan allTimeTotal', () => {
		const d = normalizeSummary({});
		expect(d.period).toBe('30');
		expect(d.allTimeTotal).toBe(0);
		const e = normalizeSummary({ period: '365', allTimeTotal: 911 });
		expect(e.period).toBe('365');
		expect(e.allTimeTotal).toBe(911);
	});

	it('periode terpilih kosong tetapi ada teks di periode lain → data dengan penanda periode kosong', async () => {
		stubApi(200, { period: '30', regions: [region(0)], texts: [], allTimeTotal: 2302 });
		const d = await loadSummary(new URL('http://x/dashboard'));
		expect(d).not.toBeNull();
		expect(hasData(d)).toBe(false);
		expect(isEmptyPeriod(d!)).toBe(true);
		expect(d?.period).toBe('30');
	});

	it('tidak ada teks sama sekali (allTimeTotal 0) → null', async () => {
		stubApi(200, { period: '90', regions: [region(0)], texts: [], allTimeTotal: 0 });
		expect(await loadSummary(new URL('http://x/dashboard?periode=90'))).toBeNull();
	});

	it('periode berisi → bukan penanda periode kosong', async () => {
		stubApi(200, { period: '30', regions: [region(2)], texts: [text], allTimeTotal: 2 });
		const d = (await loadSummary(new URL('http://x/dashboard'))) as SummaryData;
		expect(isEmptyPeriod(d)).toBe(false);
	});

	it('?contoh: periode 30, allTimeTotal = total data contoh', async () => {
		const d = (await loadSummary(new URL('http://x/dashboard?contoh&periode=90'))) as SummaryData;
		expect(d.period).toBe('30');
		expect(d.allTimeTotal).toBe(1240);
	});

	it('latestOnly: respons lama yang datang terlambat ditandai bukan terbaru', async () => {
		const pending: ((v: string) => void)[] = [];
		const load = latestOnly((_: string) => new Promise<string>((r) => pending.push(r)));
		const first = load.run('30');
		const second = load.run('90');
		pending[1]('baru');
		pending[0]('lama');
		expect(await second).toEqual({ current: true, value: 'baru' });
		expect(await first).toEqual({ current: false, value: 'lama' });
	});

	it('latestOnly: cancel membuat respons yang sedang berjalan bukan terbaru', async () => {
		const load = latestOnly(async (v: number) => v);
		const p = load.run(1);
		load.cancel();
		expect(await p).toEqual({ current: false, value: 1 });
	});
});

describe('muat ulang gagal', () => {
	it('loadSummaryState membedakan data, kosong, dan galat', async () => {
		stubApi(200, { regions: [region(2)], texts: [text] });
		expect((await loadSummaryState(new URL('http://x/dashboard'))).kind).toBe('data');
		stubApi(200, { regions: [region(0)], allTimeTotal: 0 });
		expect(await loadSummaryState(new URL('http://x/dashboard'))).toEqual({ kind: 'empty' });
		const err = vi.spyOn(console, 'error').mockImplementation(() => {});
		stubApi(500, { error: { code: 'internal', message: 'x' } });
		expect(await loadSummaryState(new URL('http://x/dashboard?periode=90'))).toEqual({ kind: 'error' });
		expect(err).toHaveBeenCalled();
	});

	it('nextSummaryView: galat setelah berhasil → tampilan lama + failed; galat pertama → kosong', async () => {
		const data = (await loadSummary(new URL('http://x/dashboard?contoh'))) as SummaryData;
		const ready = nextSummaryView({ status: 'loading' }, { kind: 'data', data });
		expect(ready).toEqual({ status: 'ready', data, failed: false });
		expect(nextSummaryView(ready, { kind: 'error' })).toEqual({ status: 'ready', data, failed: true });
		expect(nextSummaryView({ status: 'loading' }, { kind: 'error' })).toEqual({ status: 'empty' });
		expect(nextSummaryView({ status: 'empty' }, { kind: 'error' })).toEqual({ status: 'empty' });
		// Tidak ada data sama sekali (mis. dataset dihapus) tetap kosong walau sebelumnya tampil.
		expect(nextSummaryView(ready, { kind: 'empty' })).toEqual({ status: 'empty' });
		// Berhasil lagi setelah gagal → failed hilang.
		const failed = nextSummaryView(ready, { kind: 'error' });
		expect(nextSummaryView(failed, { kind: 'data', data })).toEqual({ status: 'ready', data, failed: false });
	});

	it('startReload: catatan gagal dihapus begitu muat baru dimulai, data lama tetap', async () => {
		const data = (await loadSummary(new URL('http://x/dashboard?contoh'))) as SummaryData;
		const failed = nextSummaryView({ status: 'ready', data, failed: false }, { kind: 'error' });
		expect(failed).toEqual({ status: 'ready', data, failed: true });
		expect(startReload(failed)).toEqual({ status: 'ready', data, failed: false });
		// Coba lagi gagal lagi → catatan muncul lagi.
		expect(nextSummaryView(startReload(failed), { kind: 'error' })).toEqual({ status: 'ready', data, failed: true });
		expect(startReload({ status: 'loading' })).toEqual({ status: 'loading' });
		expect(startReload({ status: 'empty' })).toEqual({ status: 'empty' });
	});
});

describe('halaman peringkat daerah', () => {
	const page = (n: number, ids: string[]): RegionPage => ({
		period: '30',
		page: n,
		pageSize: 10,
		total: 12,
		totalPages: 2,
		items: ids.map((id, i) => ({ rank: (n - 1) * 10 + i + 1, id, name: id, total: 20, score: 0, kind: 'neu' }))
	});
	const regionsOf = (n: number) =>
		Array.from({ length: n }, (_, i) => ({ ...region(0, 0, i + 1), id: `r${String(i + 1).padStart(2, '0')}` }));

	it('data contoh: dipotong di browser, tanpa fetch', async () => {
		const fn = vi.fn();
		vi.stubGlobal('fetch', fn);
		const d = normalizeSummary({ sample: true, regions: [...regionsOf(12), region(0)] });
		const p = await loadRegionPage(d, 2);
		expect(fn).not.toHaveBeenCalled();
		expect(p).toMatchObject({ page: 2, total: 12, totalPages: 2 });
		expect(p?.items.map((r) => r.rank)).toEqual([11, 12]);
	});

	it('data sungguhan: API dengan periode data yang tampil', async () => {
		stubApi(200, page(2, ['r11']));
		const d = normalizeSummary({ period: '90', regions: regionsOf(12) });
		const p = await loadRegionPage(d, 2, 'r11');
		expect(fetch).toHaveBeenCalledWith('/api/summary/regions?periode=90&page=2&daerah=r11', undefined);
		expect(p?.items[0].id).toBe('r11');
	});

	it('galat API → null', async () => {
		vi.spyOn(console, 'error').mockImplementation(() => {});
		stubApi(500, { error: { code: 'db_unavailable', message: 'x' } });
		expect(await loadRegionPage(normalizeSummary({ regions: regionsOf(3) }), 1)).toBeNull();
	});

	it('nextRankView: berhasil, gagal setelah tampil, gagal pertama', () => {
		const ready: RankView = { status: 'ready', page: page(1, ['a']), busy: true, failed: false };
		expect(nextRankView({ status: 'loading' }, page(1, ['a']))).toEqual({ ...ready, busy: false });
		expect(nextRankView(ready, null)).toEqual({ ...ready, busy: false, failed: true });
		expect(nextRankView({ status: 'loading' }, null)).toEqual({ status: 'error' });
	});

	it('nextRankView memakai halaman dari respons (dijepit server), bukan yang diminta', () => {
		const v = nextRankView({ status: 'loading' }, page(2, ['r11']));
		expect(v.status === 'ready' && v.page.page).toBe(2);
	});

	it('startRankLoad: tampilan lama diredupkan, catatan galat dihapus', () => {
		const ready: RankView = { status: 'ready', page: page(1, ['a']), busy: false, failed: true };
		expect(startRankLoad(ready)).toEqual({ ...ready, busy: true, failed: false });
		expect(startRankLoad({ status: 'error' })).toEqual({ status: 'loading' });
	});

	it('changedRef: benar hanya bila objeknya lain (muat ulang gagal / "Coba lagi" tidak memuat ulang peringkat)', () => {
		const changed = changedRef<SummaryData>();
		const a = normalizeSummary({ period: '30' });
		const b = normalizeSummary({ period: '90' });
		expect(changed(a)).toBe(true);
		// SummaryPage mengganti objek `view` ({ ...prev, failed }) tetapi `data` tetap objek yang sama.
		expect(changed(a)).toBe(false);
		expect(changed(b)).toBe(true);
		expect(changed(a)).toBe(true);
	});

	it('needsFocusLoad hanya bila daerah terpilih tidak ada di halaman yang tampil', () => {
		const ready: RankView = { status: 'ready', page: page(1, ['a', 'b']), busy: false, failed: false };
		expect(needsFocusLoad(ready, undefined)).toBe(false);
		expect(needsFocusLoad({ status: 'loading' }, 'z')).toBe(false);
		expect(needsFocusLoad(ready, 'b')).toBe(false);
		expect(needsFocusLoad(ready, 'z')).toBe(true);
	});
});
