import { describe, expect, it } from 'vitest';
import { classify } from '#lib/sentiment.js';
import { daerahOptions, featureMapRegions, regionMarkers, regions } from './sample-data';

describe('sample data', () => {
	it('warna peta carousel sama dengan label daerahnya', () => {
		regions.forEach((r, i) => {
			expect(regionMarkers[i].id).toBe(r.id);
			expect(regionMarkers[i].kind).toBe(classify(r.counts));
		});
	});

	it('daerah di peta fitur punya id unik dan batas wilayah di Indonesia', () => {
		const ids = featureMapRegions.map((r) => r.id);
		expect(new Set(ids).size).toBe(ids.length);
		for (const { name, shape } of featureMapRegions) {
			const points = shape.flat(2);
			expect(points.length, name).toBeGreaterThan(3);
			for (const [lng, lat] of points) {
				expect(lat, name).toBeGreaterThan(-11);
				expect(lat, name).toBeLessThan(6);
				expect(lng, name).toBeGreaterThan(95);
				expect(lng, name).toBeLessThan(141);
			}
		}
	});

	it('Jakarta Selatan sesuai mockup: 204 teks, positif', () => {
		const js = regions[0];
		expect(js.counts.pos + js.counts.neu + js.counts.neg).toBe(204);
		expect(classify(js.counts)).toBe('pos');
	});

	it('contoh mencakup keempat jenis label', () => {
		expect(new Set(regions.map((r) => classify(r.counts)))).toEqual(
			new Set(['pos', 'neu', 'neg', 'nodata'])
		);
	});

	it('pilihan daerah memuat semua daerah contoh', () => {
		for (const r of regions) expect(daerahOptions).toContain(r.name);
	});
});
