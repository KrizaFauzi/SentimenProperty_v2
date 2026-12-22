// Pilihan filter & legenda Peta Daerah, dipakai bersama versi desktop dan HP.
import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
import type { MapKind } from '#lib/sentiment.js';
import type { Highlight, Level } from './region-map';

// Bentuk { value, label } = `options` FilterGroup. `highlightChoices` juga dipakai Ringkasan.
export const highlightChoices: { value: Highlight | undefined; label: string }[] = [
	{ value: undefined, label: 'Semua' },
	{ value: 'neg', label: `${SENTIMENT_LABEL.neg.symbol} Negatif` },
	{ value: 'neu', label: `${SENTIMENT_LABEL.neu.symbol} Netral` },
	{ value: 'pos', label: `${SENTIMENT_LABEL.pos.symbol} Positif` }
];

export const levelChoices: { value: Level; label: string }[] = [
	{ value: 'wilayah', label: 'Wilayah' },
	{ value: 'kawasan', label: 'Kawasan' }
];

/** Pilihan aspek Peta Daerah: nilai = indeks di `aspects`, undefined = semua aspek. */
export const aspectChoices = (aspects: readonly string[]): { value: number | undefined; label: string }[] => [
	{ value: undefined, label: 'Semua aspek' },
	...aspects.map((label, value) => ({ value, label }))
];

const withSymbol = (k: Highlight) => `${SENTIMENT_LABEL[k].symbol} ${SENTIMENT_LABEL[k].text}`;

/** Legenda peta; `swatch` = kelas kotak warna (`sp-hatch-swatch` didefinisikan di komponen). */
export const legend: { kind: MapKind; swatch: string; text: string }[] = [
	{ kind: 'neg', swatch: 'bg-neg', text: withSymbol('neg') },
	{ kind: 'neu', swatch: 'bg-neu', text: withSymbol('neu') },
	{ kind: 'pos', swatch: 'bg-pos', text: withSymbol('pos') },
	{ kind: 'nodata', swatch: 'sp-hatch-swatch', text: SENTIMENT_LABEL.nodata.text },
	{ kind: 'empty', swatch: 'bg-empty', text: 'Belum ada data' }
];
