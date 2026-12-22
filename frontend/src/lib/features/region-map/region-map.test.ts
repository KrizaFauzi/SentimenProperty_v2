import { describe, expect, it } from 'vitest';
import * as summary from '#lib/features/dashboard/sample-data.js';
import { formatScore, total } from '#lib/sentiment.js';
import {
	areaCounts,
	cellValue,
	isDimmed,
	mainShapes,
	mapTitle,
	regionCounts,
	scored,
	tableReady,
	textsFor
} from './region-map';
import { ASPECTS, cells, REGION_ORDER } from './sample-data';

describe('data contoh Peta Daerah', () => {
	it('30 hari = Ringkasan: jumlah per daerah dan per aspek sama persis', () => {
		const t = cells[30];
		for (const r of summary.regions)
			expect(regionCounts(t, r.id)).toEqual(r.counts);
		summary.aspects.forEach((a) => {
			const i = ASPECTS.indexOf(a.name as (typeof ASPECTS)[number]);
			expect(areaCounts(t, i)).toEqual(a.counts);
		});
		expect(total(areaCounts(t))).toBe(1240);
	});

	it('semua periode punya semua daerah dan 6 aspek', () => {
		for (const days of [7, 30, 90]) {
			expect(Object.keys(cells[days]).sort()).toEqual([...REGION_ORDER].sort());
			for (const row of Object.values(cells[days]))
				expect(row.aspects).toHaveLength(ASPECTS.length);
		}
	});

	it('90 hari mengikuti mockup (contoh beberapa sel)', () => {
		const v = (id: string, aspect: string) =>
			cellValue(
				scored(regionCounts(cells[90], id, ASPECTS.indexOf(aspect as never)))
			);
		expect(v('gresik', 'Banjir')).toBe(formatScore(-0.49));
		expect(v('sidoarjo', 'Harga')).toBe(formatScore(-0.34));
		expect(v('bangkalan', 'Akses')).toBe(formatScore(0.62));
		expect(v('surabaya-pusat', 'Banjir')).toBe(formatScore(0));
		expect(v('lamongan', 'Banjir')).toBe('n = 3');
	});
});

describe('logika Peta Daerah', () => {
	it('isDimmed: tanpa sorotan tidak ada yang redup', () => {
		expect(isDimmed('neg')).toBe(false);
		expect(isDimmed('neg', 'neg')).toBe(false);
		expect(isDimmed('pos', 'neg')).toBe(true);
		expect(isDimmed('nodata', 'neu')).toBe(true);
	});

	it('mainShapes: hanya poligon terluas tiap daerah; daerah tanpa batas dilewati', () => {
		const box = (x: number, size: number) => [[[x, 0], [x + size, 0], [x + size, size], [x, 0]]];
		expect(mainShapes([{ shape: [box(9, 1), box(0, 3)] }, { shape: [] }])).toEqual([{ shape: [box(0, 3)] }]);
	});

	it('mapTitle: tanpa aspek cukup "Sentimen"', () => {
		expect(mapTitle([])).toBe('Sentimen');
		expect(mapTitle(['Banjir'])).toBe('Sentimen semua aspek');
		expect(mapTitle(['Banjir'], 0)).toBe('Sentimen banjir');
	});

	it('regionCounts: daerah tak dikenal = 0', () => {
		expect(regionCounts({}, 'x')).toEqual({ pos: 0, neu: 0, neg: 0 });
		expect(tableReady({})).toBe(false);
		expect(tableReady(cells[7])).toBe(true);
	});

	it('textsFor: jendela periode mundur dari hari terakhir, plus daerah & aspek', () => {
		const list = [
			{ id: 1, regionId: 'a', aspects: ['Banjir'], date: '2026-12-07' },
			{ id: 2, regionId: 'b', aspects: ['Banjir', 'Harga'], date: '2026-12-01' },
			{ id: 3, regionId: 'a', aspects: ['Harga'], date: '2026-11-30' }
		];
		const end = '2026-12-07';
		expect(textsFor(list, { end, days: 7 }).map((t) => t.id)).toEqual([1, 2]);
		expect(textsFor(list, { end, days: 30 }).map((t) => t.id)).toEqual([
			1, 2, 3
		]);
		expect(
			textsFor(list, { end, days: 30, regionId: 'a' }).map((t) => t.id)
		).toEqual([1, 3]);
		expect(
			textsFor(list, { end, days: 30, aspect: 'Harga' }).map((t) => t.id)
		).toEqual([2, 3]);
	});
});
