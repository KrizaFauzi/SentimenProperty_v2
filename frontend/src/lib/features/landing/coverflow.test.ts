import { describe, expect, it } from 'vitest';
import { coverflowOffset, coverflowPose } from './coverflow';

describe('coverflowOffset', () => {
	it('kartu aktif di tengah, tetangga di kiri/kanan, melingkar', () => {
		expect([0, 1, 2, 3].map((i) => coverflowOffset(i, 0, 4))).toEqual([0, 1, -2, -1]);
		expect([0, 1, 2, 3].map((i) => coverflowOffset(i, 3, 4))).toEqual([1, -2, -1, 0]);
	});

	it('jumlah ganjil seimbang kiri-kanan', () => {
		expect([0, 1, 2, 3, 4].map((i) => coverflowOffset(i, 2, 5))).toEqual([-2, -1, 0, 1, 2]);
	});
});

describe('coverflowPose', () => {
	it('tengah tanpa transform, samping miring menghadap tengah, jauh tersembunyi', () => {
		expect(coverflowPose(0)).toMatchObject({
			x: '0%',
			rotateY: 0,
			scale: 1,
			opacity: 1
		});
		expect(coverflowPose(1)).toMatchObject({
			x: '58%',
			rotateY: -38,
			opacity: 1
		});
		expect(coverflowPose(-1)).toMatchObject({
			x: '-58%',
			rotateY: 38,
			opacity: 1
		});
		expect(coverflowPose(-2).opacity).toBe(0);
		expect(coverflowPose(0).zIndex).toBeGreaterThan(coverflowPose(1).zIndex);
	});
});
