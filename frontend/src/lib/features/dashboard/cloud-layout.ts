// Tata letak word cloud dengan d3-cloud 2.x (API sinkron: getSprite() lalu place() per kata). Butuh canvas
// browser, jadi tidak diuji di node; aturan ukuran/sudut/ketebalan/kotak ada di cloud.ts (diuji).
import CloudLayout, { type CloudSprite } from 'd3-cloud';
import { cloudBaseline, cloudRotate, cloudSize, cloudWeight, fitCloud, seededRandom, wordBox } from './cloud';
import type { CloudWord } from './sample-data';

/** Harus sama dengan font tombol kata (fontsource di layout.css), agar ukuran canvas = ukuran HTML. */
export const CLOUD_FONT = "'Plus Jakarta Sans Variable'";

export type PlacedWord = {
	lemma: string;
	text: string;
	kind: CloudWord['kind'];
	count: number;
	/** Kotak tombol = kotak mask d3-cloud, dari kiri-atas area (px); lihat wordBox. */
	left: number;
	top: number;
	width: number;
	height: number;
	/** Jangkar teks (tengah, garis dasar) di dalam kotak tombol (px). */
	ox: number;
	oy: number;
	/** Jarak atas kotak teks (line-height 1) ke garis dasar (px); lihat cloudBaseline. */
	baseline: number;
	rotate: 0 | 90;
	size: number;
	weight: 600 | 700 | 800;
};

type Prepared = { word: CloudWord; text: string; rotate: 0 | 90; size: number; weight: 600 | 700 | 800 };

// Satu canvas kerja untuk semua layout: tanpa ini tiap layout membuat canvas 2048² baru (~16 MB).
let scratch: HTMLCanvasElement | undefined;
const canvas = () => (scratch ??= document.createElement('canvas'));

// Sprite tidak bergantung ukuran area (README: berlaku di layout mana pun), jadi disimpan antar-hitungan; saat
// lebar kartu berubah hanya place() yang diulang. Dibatasi agar tidak tumbuh tanpa batas.
const SPRITE_CACHE_MAX = 600;
const sprites = new Map<string, CloudSprite<undefined, never> | null>();

function sprite(layout: CloudLayout, text: string, weight: number, size: number, rotate: number) {
	const key = `${text}|${weight}|${size.toFixed(3)}|${rotate}`;
	if (sprites.has(key)) return sprites.get(key) ?? null;
	if (sprites.size >= SPRITE_CACHE_MAX) sprites.clear();
	// 2px terlalu sesak untuk huruf tebal besar (dicek di browser); 4px tetap padat tapi terbaca.
	const s = layout.getSprite(text, { font: CLOUD_FONT, weight, size, rotate, padding: 4 });
	sprites.set(key, s);
	return s;
}

let metrics: { ascent: number; descent: number } | undefined;

/** Ascent/descent font kata (dibagi ukuran huruf), dari canvas; cadangan bila browser tidak memberi metrik. */
function fontMetrics(): { ascent: number; descent: number } {
	if (metrics) return metrics;
	const ctx = document.createElement('canvas').getContext('2d');
	if (!ctx) return { ascent: 0.9, descent: 0.25 };
	ctx.font = `700 100px ${CLOUD_FONT}`;
	const m = ctx.measureText('Hg');
	if (!m.fontBoundingBoxAscent) return { ascent: 0.9, descent: 0.25 };
	return (metrics = { ascent: m.fontBoundingBoxAscent / 100, descent: m.fontBoundingBoxDescent / 100 });
}

/**
 * Posisi semua kata di area `width × height`, urut frekuensi turun (= urutan Tab). Susunan sama untuk data dan
 * ukuran yang sama (benih tetap). `complete: false` → ada kata yang tetap tidak muat pada skala terkecil.
 * Bisa melempar galat dari d3-cloud (mis. canvas tanpa konteks 2d); pemanggil yang menangani.
 */
export function layoutCloud(
	words: readonly CloudWord[],
	mode: 'lemma' | 'original',
	width: number,
	height: number
): { placed: PlacedWord[]; complete: boolean } {
	const sorted = [...words].sort((a, b) => b.count - a.count || a.lemma.localeCompare(b.lemma));
	const counts = sorted.map((w) => w.count);
	const min = Math.min(...counts);
	const max = Math.max(...counts);
	const prepared: Prepared[] = sorted.map((word, i) => ({
		word,
		text: mode === 'lemma' ? word.lemma : word.original,
		rotate: cloudRotate(word.lemma, i),
		size: cloudSize(word.count, min, max),
		weight: cloudWeight(word.count, min, max)
	}));

	const { ascent, descent } = fontMetrics();
	const layout = new CloudLayout().canvas(canvas).size([width, height]).overflow(false);
	const result = fitCloud(prepared.length, (scale) => {
		layout.clear().random(seededRandom(42));
		const placed: PlacedWord[] = [];
		for (const p of prepared) {
			const size = p.size * scale;
			const s = sprite(layout, p.text, p.weight, size, p.rotate);
			const w = s && layout.place(s);
			if (!w) continue;
			placed.push({
				lemma: p.word.lemma,
				text: p.text,
				kind: p.word.kind,
				count: p.word.count,
				...wordBox(w.x + width / 2, w.y + height / 2, w),
				baseline: cloudBaseline(size, ascent, descent),
				rotate: p.rotate,
				size,
				weight: p.weight
			});
		}
		return placed;
	});
	if (!result.complete && import.meta.env.DEV) {
		console.warn(`Word cloud: ${prepared.length - result.placed.length} kata tidak muat di ${width}×${height}px`);
	}
	return { placed: result.placed, complete: result.complete };
}

/** Tunggu font kata (semua ketebalan yang dipakai) sebelum layoutCloud. */
export function cloudFontsReady(): Promise<unknown> {
	return Promise.all([600, 700, 800].map((w) => document.fonts.load(`${w} 20px ${CLOUD_FONT}`)));
}
