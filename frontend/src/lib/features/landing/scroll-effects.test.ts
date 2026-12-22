import { describe, expect, it } from 'vitest';
import { revealOrder, stepSegments } from './scroll-effects';

describe('revealOrder', () => {
	it('mengurutkan dari barat ke timur', () => {
		const items = [
			{ id: 'sby', lng: 112.7 },
			{ id: 'bdg', lng: 107.6 },
			{ id: 'smg', lng: 110.4 }
		];
		expect(revealOrder(items)).toEqual(['bdg', 'smg', 'sby']);
	});

	it('tidak mengubah array asal', () => {
		const items = [
			{ id: 'b', lng: 2 },
			{ id: 'a', lng: 1 }
		];
		revealOrder(items);
		expect(items.map((i) => i.id)).toEqual(['b', 'a']);
	});
});

describe('stepSegments', () => {
	it('kartu pertama mulai di awal, kartu terakhir selesai di akhir', () => {
		const seg = stepSegments(4);
		expect(seg[0]).toEqual({ at: 0, duration: 1 });
		const last = seg[3];
		expect(last.at + last.duration).toBe(4);
	});

	it('tiap kartu selesai di ujung bagiannya, mulai sedikit lebih awal', () => {
		const seg = stepSegments(4, 0.25);
		expect(seg.map((s) => s.at)).toEqual([0, 0.75, 1.75, 2.75]);
		expect(seg.map((s) => s.at + s.duration)).toEqual([1, 2, 3, 4]);
	});

	it('tanpa tumpang tindih, bagiannya berurutan rapat', () => {
		expect(stepSegments(2, 0)).toEqual([
			{ at: 0, duration: 1 },
			{ at: 1, duration: 1 }
		]);
	});
});
