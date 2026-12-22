// Pemetaan label model Hugging Face ke sentimen di halaman Anotasi, diatur pengguna. Setiap hasil
// anotasi menyimpan salinan pemetaannya sendiri (backend), jadi mengubahnya tidak mengubah hasil lama.
import { guessSentiment } from '#lib/features/models/hf.js';
import type { Kind } from './annotation';

export type LabelChoice = Kind | 'ignore';

export const LABEL_CHOICES: { value: LabelChoice; label: string }[] = [
	{ value: 'pos', label: 'Positif' },
	{ value: 'neu', label: 'Netral' },
	{ value: 'neg', label: 'Negatif' },
	{ value: 'ignore', label: 'Abaikan' }
];

/** Isian awal per label: pemetaan terakhir model → tebakan dari nama label → kosong. */
export function initialLabelMap(
	labels: string[],
	saved: Record<string, LabelChoice>
): Record<string, LabelChoice | undefined> {
	return Object.fromEntries(
		labels.map((l) => [l, Object.hasOwn(saved, l) ? saved[l] : guessSentiment(l)])
	);
}

/** Alasan tombol Jalankan nonaktif, atau `undefined` bila pemetaan valid. */
export function labelMapProblem(
	labels: string[],
	map: Record<string, LabelChoice | undefined>
): string | undefined {
	if (labels.some((l) => !map[l])) return 'Pilih sentimen untuk setiap label model.';
	if (!labels.some((l) => map[l] !== 'ignore')) return 'Minimal satu label harus dipetakan ke sentimen.';
	return undefined;
}
