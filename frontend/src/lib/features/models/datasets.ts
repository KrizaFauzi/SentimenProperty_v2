// Logika murni kartu Unggah dataset: pesan galat dan field yang dikirim bersama file.
import { ApiError, type DatasetFacts } from '#lib/api.js';
import type { CsvCheck } from './models';

const TOO_LARGE = 'File lebih dari 30 MB. Pecah jadi beberapa file.';

const ERRORS: Record<string, string> = {
	invalid_upload: 'File tidak bisa diunggah. Pilih ulang file CSV-nya.',
	too_large: TOO_LARGE,
	storage_unavailable: 'Penyimpanan file sedang tidak tersedia. Coba lagi.',
	not_found: 'Dataset sudah tidak ada. Muat ulang halaman.',
	unauthenticated: 'Sesi berakhir. Masuk lagi.',
	training_running: 'Dataset sedang dipakai training. Tunggu sampai selesai.',
	annotation_running: 'Dataset sedang dipakai anotasi. Tunggu sampai selesai.'
};

/**
 * Pesan galat untuk kartu; `fallback` = pesan untuk kode yang tidak dikenal (beda per aksi). 413 selalu
 * pesan ukuran: bila nginx yang menolak, body-nya HTML (kode `bad_response`), bukan JSON dari backend.
 */
export function datasetErrorMessage(e: unknown, fallback = 'Dataset gagal diunggah. Coba lagi.'): string {
	if (!(e instanceof ApiError)) return 'Server tidak bisa dihubungi.';
	if (e.status === 413) return TOO_LARGE;
	return Object.hasOwn(ERRORS, e.code) ? ERRORS[e.code] : fallback;
}

/** Hasil `checkCsv` yang lolos → field yang dikirim ke backend. */
export function factsOf(check: Extract<CsvCheck, { ok: true }>): DatasetFacts {
	return {
		rows: check.rows,
		skipped: check.skipped,
		has_region: check.hasRegion,
		has_source: check.hasSource,
		has_date: check.hasDate
	};
}
