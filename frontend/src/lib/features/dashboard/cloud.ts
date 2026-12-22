// Logika murni word cloud Ringkasan: ukuran, ketebalan, sudut, angka acak berbenih, dan "perkecil sampai muat".
// Tata letak sendiri dihitung d3-cloud di cloud-layout.ts (butuh canvas browser).

/** Ukuran huruf terkecil / terbesar (px) pada skala 1. */
export const CLOUD_MIN_PX = 13;
export const CLOUD_MAX_PX = 54;
/** Jumlah kata dengan frekuensi tertinggi yang selalu mendatar (pola C). */
export const CLOUD_UPRIGHT = 5;

const ratio = (count: number, min: number, max: number) => (max <= min ? 1 : (count - min) / (max - min));

/** Ukuran huruf (px) berskala akar frekuensi, agar satu kata dominan tidak mengecilkan sisanya. */
export function cloudSize(count: number, min: number, max: number): number {
	if (max <= min) return (CLOUD_MIN_PX + CLOUD_MAX_PX) / 2;
	return CLOUD_MIN_PX + Math.sqrt(ratio(count, min, max)) * (CLOUD_MAX_PX - CLOUD_MIN_PX);
}

/** Ketebalan huruf menurut posisi relatif frekuensi. */
export function cloudWeight(count: number, min: number, max: number): 600 | 700 | 800 {
	const t = ratio(count, min, max);
	return t >= 0.4 ? 800 : t >= 0.15 ? 700 : 600;
}

/** FNV-1a 32-bit. */
function hash(s: string): number {
	let h = 0x811c9dc5;
	for (let i = 0; i < s.length; i++) {
		h ^= s.charCodeAt(i);
		h = Math.imul(h, 0x01000193) >>> 0;
	}
	return h;
}

/**
 * Sudut kata (pola C): `index` = urutan frekuensi turun. Lima teratas mendatar; sisanya 0° atau 90° dari hash
 * lemma, jadi kata yang sama tetap tegak/mendatar walau periode diganti.
 */
export function cloudRotate(lemma: string, index: number): 0 | 90 {
	if (index < CLOUD_UPRIGHT) return 0;
	return hash(lemma) % 100 < 45 ? 90 : 0;
}

/**
 * Jarak (px) dari atas kotak teks ber-`line-height: 1` ke garis dasar. `ascent`/`descent` = metrik font dibagi
 * ukuran huruf. Dipakai untuk meletakkan tombol tepat di jangkar d3-cloud (tengah horizontal, garis dasar).
 */
export function cloudBaseline(size: number, ascent: number, descent: number): number {
	return (size - (ascent + descent) * size) / 2 + ascent * size;
}

/**
 * Kotak tombol kata = kotak mask d3-cloud (tinta + padding, sudah diputar), dari kiri-atas area. Mask tidak pernah
 * bertumpuk dan selalu di dalam area, jadi area klik dan cincin fokus juga tidak. `ox`/`oy` = jangkar teks (tengah,
 * garis dasar) di dalam kotak.
 */
export function wordBox(
	ax: number,
	ay: number,
	b: { x0: number; y0: number; x1: number; y1: number }
): { left: number; top: number; width: number; height: number; ox: number; oy: number } {
	return { left: ax + b.x0, top: ay + b.y0, width: b.x1 - b.x0, height: b.y1 - b.y0, ox: -b.x0, oy: -b.y0 };
}

/**
 * Tampilan kartu: `list` = daftar tombol biasa bila d3-cloud gagal atau tidak menggambar satu kata pun (mis. canvas
 * diblokir anti-fingerprinting), agar kata tetap bisa diklik dan difokus.
 */
export function cloudMode(
	ready: boolean,
	status: 'pending' | 'done' | 'failed',
	placedCount: number
): 'empty' | 'pending' | 'cloud' | 'list' {
	if (!ready) return 'empty';
	if (status === 'pending') return 'pending';
	return status === 'failed' || placedCount === 0 ? 'list' : 'cloud';
}

/** Angka acak deterministik di [0, 1) (mulberry32), agar susunan sama untuk data yang sama. */
export function seededRandom(seed: number): () => number {
	let a = seed >>> 0;
	return () => {
		a = (a + 0x6d2b79f5) >>> 0;
		let t = a;
		t = Math.imul(t ^ (t >>> 15), t | 1);
		t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
		return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
	};
}

/**
 * Coba tata letak pada skala 1, lalu perkecil `step` tiap percobaan sampai `total` kata termuat atau skala
 * mencapai `minScale`. Tidak pernah muat → hasil percobaan dengan kata terbanyak, `complete: false`.
 */
export function fitCloud<T>(
	total: number,
	tryScale: (scale: number) => T[],
	{ step = 0.06, minScale = 0.5 }: { step?: number; minScale?: number } = {}
): { placed: T[]; scale: number; complete: boolean } {
	let best: { placed: T[]; scale: number } = { placed: [], scale: 1 };
	for (let n = 0; ; n++) {
		const scale = 1 - n * step;
		if (scale < minScale - 1e-9) break;
		const placed = tryScale(scale);
		if (placed.length >= total) return { placed, scale, complete: true };
		if (placed.length > best.placed.length) best = { placed, scale };
	}
	return { ...best, complete: false };
}
