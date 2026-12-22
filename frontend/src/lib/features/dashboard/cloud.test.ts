import { describe, expect, it, vi } from 'vitest';
import { CLOUD_UPRIGHT, cloudBaseline, cloudMode, cloudRotate, wordBox, cloudSize, cloudWeight, fitCloud, seededRandom } from './cloud';

describe('cloudSize', () => {
	it('skala akar 13–54px', () => {
		expect(cloudSize(8, 8, 96)).toBe(13);
		expect(cloudSize(96, 8, 96)).toBe(54);
		expect(cloudSize(30, 8, 96)).toBeCloseTo(13 + Math.sqrt(22 / 88) * 41, 2);
	});
	it('semua frekuensi sama → tengah', () => {
		expect(cloudSize(5, 5, 5)).toBe(33.5);
	});
});

describe('cloudWeight', () => {
	it('800 / 700 / 600 menurut posisi relatif', () => {
		expect(cloudWeight(40, 0, 100)).toBe(800);
		expect(cloudWeight(20, 0, 100)).toBe(700);
		expect(cloudWeight(10, 0, 100)).toBe(600);
		expect(cloudWeight(5, 5, 5)).toBe(800);
	});
});

describe('cloudRotate', () => {
	const lemmas = ['banjir', 'akses', 'strategis', 'macet', 'harga', 'aman', 'tanah', 'nyaman', 'cicilan', 'sengketa',
		'jangkau', 'bangun', 'rusak', 'dekat', 'sekolah', 'rawat', 'genang', 'mahal', 'sertifikat', 'sejuk', 'tol',
		'developer', 'bising', 'lingkungan', 'dp', 'tawar', 'listrik', 'taman', 'angkot', 'retak'];

	it(`${CLOUD_UPRIGHT} kata teratas selalu mendatar`, () => {
		for (let i = 0; i < CLOUD_UPRIGHT; i++) for (const l of lemmas) expect(cloudRotate(l, i)).toBe(0);
	});
	it('sisanya stabil per lemma, tidak bergantung urutan', () => {
		for (const l of lemmas) {
			expect(cloudRotate(l, 7)).toBe(cloudRotate(l, 20));
			expect(cloudRotate(l, 7)).toBe(cloudRotate(l, 7));
		}
	});
	it('campuran 0° dan 90°', () => {
		const got = new Set(lemmas.map((l) => cloudRotate(l, CLOUD_UPRIGHT)));
		expect(got).toEqual(new Set([0, 90]));
	});
});

describe('cloudBaseline', () => {
	it('jarak atas kotak (line-height 1) ke garis dasar dari metrik font', () => {
		// Kotak 10px, isi font 12px (ascent 9 + descent 3) → setengah leading −1, garis dasar di 8px.
		expect(cloudBaseline(10, 0.9, 0.3)).toBeCloseTo(8, 9);
		expect(cloudBaseline(20, 0.8, 0.2)).toBeCloseTo(16, 9);
	});
});

describe('seededRandom', () => {
	it('benih sama → urutan sama, nilai di [0, 1)', () => {
		const a = seededRandom(42);
		const b = seededRandom(42);
		const xs = Array.from({ length: 5 }, a);
		expect(Array.from({ length: 5 }, b)).toEqual(xs);
		for (const x of xs) expect(x >= 0 && x < 1).toBe(true);
		expect(Array.from({ length: 5 }, seededRandom(7))).not.toEqual(xs);
	});
});

describe('fitCloud', () => {
	it('muat semua pada skala 1 → sekali coba', () => {
		const tryScale = vi.fn(() => [1, 2, 3]);
		expect(fitCloud(3, tryScale)).toEqual({ placed: [1, 2, 3], scale: 1, complete: true });
		expect(tryScale).toHaveBeenCalledTimes(1);
	});
	it('perkecil bertahap 0,06 sampai muat', () => {
		const r = fitCloud(3, (s) => (s <= 0.82 + 1e-9 ? [1, 2, 3] : [1, 2]));
		expect(r.complete).toBe(true);
		expect(r.scale).toBeCloseTo(0.82, 9);
	});
	it('tidak pernah muat → berhenti di 0,5, kembalikan percobaan dengan kata terbanyak', () => {
		const scales: number[] = [];
		const r = fitCloud(5, (s) => {
			scales.push(s);
			return s > 0.7 ? [1, 2] : [1, 2, 3, 4];
		});
		expect(Math.min(...scales)).toBeGreaterThanOrEqual(0.5 - 1e-9);
		expect(r.complete).toBe(false);
		expect(r.placed).toEqual([1, 2, 3, 4]);
	});
});

describe('wordBox', () => {
	it('kotak tombol = kotak mask d3-cloud, jangkar teks relatif ke kotak', () => {
		// Jangkar (100, 50); mask relatif jangkar x −30..30, y −20..6.
		expect(wordBox(100, 50, { x0: -30, y0: -20, x1: 30, y1: 6 })).toEqual({
			left: 70,
			top: 30,
			width: 60,
			height: 26,
			ox: 30,
			oy: 20
		});
	});
});

describe('cloudMode', () => {
	it('tanpa kata → kosong, sebelum layout pertama → menunggu', () => {
		expect(cloudMode(false, 'done', 5)).toBe('empty');
		expect(cloudMode(true, 'pending', 0)).toBe('pending');
	});

	it('layout gagal atau tidak ada kata yang tergambar → daftar biasa, agar kata tetap bisa diklik', () => {
		expect(cloudMode(true, 'failed', 0)).toBe('list');
		expect(cloudMode(true, 'done', 0)).toBe('list');
		expect(cloudMode(true, 'done', 12)).toBe('cloud');
	});
});
