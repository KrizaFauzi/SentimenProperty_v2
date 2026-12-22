import { describe, expect, it } from 'vitest';
import { ApiError } from '#lib/api.js';
import { datasetErrorMessage, factsOf } from './datasets';

describe('datasetErrorMessage', () => {
	const err = (status: number, code: string) => new ApiError(status, code, 'x');

	it('413 selalu pesan ukuran, juga bila body proxy bukan JSON', () => {
		const want = 'File lebih dari 30 MB. Pecah jadi beberapa file.';
		expect(datasetErrorMessage(err(413, 'too_large'))).toBe(want);
		expect(datasetErrorMessage(err(413, 'bad_response'))).toBe(want);
	});

	it('kode yang dikenal', () => {
		expect(datasetErrorMessage(err(400, 'invalid_upload'))).toBe('File tidak bisa diunggah. Pilih ulang file CSV-nya.');
		expect(datasetErrorMessage(err(503, 'storage_unavailable'))).toBe('Penyimpanan file sedang tidak tersedia. Coba lagi.');
		expect(datasetErrorMessage(err(404, 'not_found'))).toBe('Dataset sudah tidak ada. Muat ulang halaman.');
		expect(datasetErrorMessage(err(401, 'unauthenticated'))).toBe('Sesi berakhir. Masuk lagi.');
	});

	it('hapus dataset yang sedang dipakai training atau anotasi', () => {
		expect(datasetErrorMessage(err(409, 'training_running'), 'Gagal hapus.')).toBe(
			'Dataset sedang dipakai training. Tunggu sampai selesai.'
		);
		expect(datasetErrorMessage(err(409, 'annotation_running'), 'Gagal hapus.')).toBe(
			'Dataset sedang dipakai anotasi. Tunggu sampai selesai.'
		);
	});

	it('kode tak dikenal atau properti bawaan Object → fallback', () => {
		expect(datasetErrorMessage(err(500, 'db_unavailable'))).toBe('Dataset gagal diunggah. Coba lagi.');
		expect(datasetErrorMessage(err(500, 'constructor'), 'Gagal hapus.')).toBe('Gagal hapus.');
	});

	it('bukan ApiError → server tidak terjangkau', () => {
		expect(datasetErrorMessage(new TypeError('Failed to fetch'))).toBe('Server tidak bisa dihubungi.');
	});
});

describe('factsOf', () => {
	it('mengubah hasil checkCsv ke field yang dikirim', () => {
		expect(
			factsOf({ ok: true, rows: 5, skipped: 1, hasRegion: true, hasSource: false, hasDate: true })
		).toEqual({ rows: 5, skipped: 1, has_region: true, has_source: false, has_date: true });
	});
});
