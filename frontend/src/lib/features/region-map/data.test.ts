import { afterEach, describe, expect, it, vi } from 'vitest';
import type { RegionMapJSON } from '#lib/api.js';
import type { Counts } from '#lib/sentiment.js';
import { fromApi, hasData, isEmptyPeriod, keepRegion, loadRegionMap, showLevels, type MapText } from './data';
import { areaCounts, regionCounts } from './region-map';

const zero: Counts = { pos: 0, neu: 0, neg: 0 };
const text = (id: number, regionId: string, aspects: string[] = []): MapText => ({
	id,
	regionId,
	text: `teks ${id}`,
	date: '2026-12-20',
	kind: 'pos',
	aspects
});

function raw(over: Partial<RegionMapJSON> = {}): RegionMapJSON {
	return {
		area: 'Jawa Timur',
		period: '90',
		periodLabel: '22 Sep – 20 Des 2026',
		allTimeTotal: 50,
		aspects: [],
		noAspect: 0,
		regions: [
			{ id: '3507', name: 'Kabupaten Malang', short: 'Kab. Malang', shape: [], counts: { pos: 20, neu: 1, neg: 2 }, cells: [], texts: [text(2, '3507')] },
			{ id: '3578', name: 'Kota Surabaya', short: 'Surabaya', shape: [], counts: zero, cells: [], texts: [] }
		],
		areaTexts: [text(2, '3507')],
		unmatched: zero,
		...over
	};
}
const noTexts = () => raw().regions.map((r) => ({ ...r, counts: zero, texts: [] }));

describe('fromApi', () => {
	it('jumlah daerah dari `counts` walau belum ada aspek', () => {
		const d = fromApi(raw());
		const table = d.levels.wilayah.cells['90'];
		expect(regionCounts(table, '3507')).toEqual({ pos: 20, neu: 1, neg: 2 });
		expect(areaCounts(table)).toEqual({ pos: 20, neu: 1, neg: 2 });
		expect(d.levels.wilayah.regions.map((r) => r.id)).toEqual(['3507', '3578']);
		expect(d.periods.map((p) => p.key)).toEqual(['30', '90', '365', 'semua']);
		expect(d.periodLabels['90']).toBe('22 Sep – 20 Des 2026');
		expect(d.aspects).toEqual([]);
		expect(showLevels(d)).toBe(false);
	});

	it('contoh teks: seluruh area atau satu daerah', () => {
		const d = fromApi(raw());
		expect(d.texts({ period: '90' }).map((t) => t.id)).toEqual([2]);
		expect(d.texts({ period: '90', regionId: '3507' }).map((t) => t.id)).toEqual([2]);
		expect(d.texts({ period: '90', regionId: '3578' })).toEqual([]);
	});

	it('contoh teks disaring aspek; teks dengan beberapa aspek ada di setiap aspeknya', () => {
		const d = fromApi(
			raw({ aspects: ['Banjir', 'Harga'], noAspect: 1, areaTexts: [text(1, '3507'), text(2, '3507', ['Banjir', 'Harga']), text(3, '3507', ['Harga'])] })
		);
		const ids = (aspect?: string) => d.texts({ period: '90', aspect }).map((t) => t.id);
		expect(ids()).toEqual([1, 2, 3]);
		expect(ids('Banjir')).toEqual([2]);
		expect(ids('Harga')).toEqual([2, 3]);
		expect(d.noAspect).toBe(1);
	});

	it('jumlah per aspek tidak mengubah jumlah daerah (teks bisa tanpa aspek)', () => {
		const [first, ...rest] = raw().regions;
		const d = fromApi(raw({ aspects: ['Banjir'], regions: [{ ...first, cells: [{ pos: 1, neu: 0, neg: 1 }] }, ...rest] }));
		const table = d.levels.wilayah.cells['90'];
		expect(regionCounts(table, '3507', 0)).toEqual({ pos: 1, neu: 0, neg: 1 });
		expect(regionCounts(table, '3507')).toEqual({ pos: 20, neu: 1, neg: 2 });
	});
});

describe('keadaan kosong', () => {
	it('isEmptyPeriod: tanpa teks di periode ini, ada di periode lain', () => {
		expect(isEmptyPeriod(fromApi(raw()))).toBe(false);
		const d = fromApi(raw({ regions: noTexts() }));
		expect(isEmptyPeriod(d)).toBe(true);
		expect(hasData(d)).toBe(true);
	});

	it('semua teks tanpa daerah dikenali: bukan periode kosong, peta tetap tampil', () => {
		expect(isEmptyPeriod(fromApi(raw({ regions: noTexts(), unmatched: { pos: 3, neu: 0, neg: 0 } })))).toBe(false);
	});

	it('keepRegion: daerah tanpa teks di data baru dilepas', () => {
		const d = fromApi(raw());
		expect(keepRegion(d, '3507')).toBe('3507');
		expect(keepRegion(d, '3578')).toBeUndefined();
		expect(keepRegion(d, 'x')).toBeUndefined();
		expect(keepRegion(d, undefined)).toBeUndefined();
	});
});

describe('loadRegionMap', () => {
	const load = (q = '') => loadRegionMap(new URL(`http://x/dashboard/map${q}`));
	const mockApi = (status: number, body: unknown) => {
		const f = vi.fn(async () => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }));
		vi.stubGlobal('fetch', f);
		return f;
	};
	afterEach(() => {
		vi.unstubAllGlobals();
		vi.restoreAllMocks();
	});

	it('?periode= diteruskan ke API; tak dikenal → 30', async () => {
		const f = mockApi(200, raw());
		expect((await load('?periode=90')).kind).toBe('data');
		expect(f).toHaveBeenLastCalledWith('/api/map?periode=90', undefined);
		await load('?periode=7');
		expect(f).toHaveBeenLastCalledWith('/api/map?periode=30', undefined);
	});

	it('tanpa teks sama sekali → empty; galat → error', async () => {
		mockApi(200, raw({ allTimeTotal: 0, regions: noTexts() }));
		expect(await load()).toEqual({ kind: 'empty' });
		vi.spyOn(console, 'error').mockImplementation(() => {});
		mockApi(500, { error: { code: 'db_unavailable', message: 'x' } });
		expect(await load()).toEqual({ kind: 'error' });
	});

	it('?contoh (dev): data contoh lengkap tanpa request', async () => {
		const f = mockApi(200, raw());
		const r = await load('?contoh');
		if (r.kind !== 'data') throw new Error(r.kind);
		const d = r.data;
		expect(f).not.toHaveBeenCalled();
		expect(d.sample).toBe(true);
		expect(d.period).toBe('90');
		expect(d.aspects).toHaveLength(6);
		expect(showLevels(d)).toBe(true);
		expect(isEmptyPeriod(d)).toBe(false);
		expect(d.levels.wilayah.regions).toHaveLength(10);
		// Batas kawasan belum ada: tingkat Kawasan kosong.
		expect(d.levels.kawasan.regions).toEqual([]);
		expect(d.texts({ period: '30' }).length).toBeGreaterThan(0);
	});
});
