// Aturan sentimen bersama (landing & dashboard). Sumber: UI/Sistem Desain.png.

export type Sentiment = 'pos' | 'neu' | 'neg' | 'nodata';

export type Counts = { pos: number; neu: number; neg: number };

/** Di bawah jumlah teks ini sebuah daerah dianggap "Data kurang". */
export const MIN_TEXTS = 15;
/** Skor di atas +ambang = positif, di bawah −ambang = negatif. */
export const THRESHOLD = 0.1;

export const total = (c: Counts) => c.pos + c.neu + c.neg;

export function score(c: Counts): number {
	const t = total(c);
	return t === 0 ? 0 : (c.pos - c.neg) / t;
}

export function classify(c: Counts): Sentiment {
	if (total(c) < MIN_TEXTS) return 'nodata';
	// Dibulatkan dulu agar 0,1 hasil pembagian float tidak jatuh ke sisi yang salah.
	const s = Math.round(score(c) * 1e6) / 1e6;
	if (s > THRESHOLD) return 'pos';
	if (s < -THRESHOLD) return 'neg';
	return 'neu';
}

/** Jenis isian peta: 'empty' = 0 teks (Belum ada data), 'nodata' = 1 sampai MIN_TEXTS-1 (Data kurang). */
export type MapKind = Sentiment | 'empty';

export function mapKind(c: Counts): MapKind {
	return total(c) === 0 ? 'empty' : classify(c);
}

const numberFmt = new Intl.NumberFormat('id-ID');

export const formatNumber = (n: number) => numberFmt.format(n);

export function pct(part: number, whole: number): string {
	return whole === 0 ? '0%' : `${Math.round((part / whole) * 100)}%`;
}

export function wrapIndex(i: number, length: number): number {
	return ((i % length) + length) % length;
}

export function findByName(items: readonly { name: string }[], name: string): number {
	const needle = name.trim().toLowerCase();
	return items.findIndex((it) => it.name.toLowerCase() === needle);
}

const scoreFmt = new Intl.NumberFormat('id-ID', {
	minimumFractionDigits: 2,
	maximumFractionDigits: 2,
	signDisplay: 'negative'
});

/** Skor dua desimal format Indonesia, minus tipografis: −0,30 · 0,05. */
export const formatScore = (s: number) => scoreFmt.format(s).replace('-', '−');
