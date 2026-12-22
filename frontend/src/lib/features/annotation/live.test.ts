import { describe, expect, it } from 'vitest';
import type { AnnotationRunJSON, AnnotationTextJSON } from '#lib/api.js';
import { itemFromApi, liveStatusText, metaLine, summaryFromApi } from './live';

function run(over: Partial<AnnotationRunJSON> = {}): AnnotationRunJSON {
	return {
		id: 'r1',
		dataset_id: 'd1',
		model_id: 'm1',
		model_repo: 'crypter70/IndoBERT-Sentiment-Analysis',
		number: 3,
		label_map: { POSITIVE: 'pos' },
		status: 'done',
		progress: 0,
		message: '',
		error: '',
		total: 2302,
		counts: { pos: 2000, neu: 100, neg: 202 },
		skipped: 0,
		created_at: '2026-12-19T10:00:00Z',
		finished_at: '2026-12-19T10:03:00Z',
		...over
	};
}

describe('metaLine', () => {
	it('melewati bagian kosong dan menulis tanggal lengkap', () => {
		expect(metaLine('Kota Surabaya', '', null)).toBe('Kota Surabaya');
		expect(metaLine('Kota Surabaya', 'Google Maps', '2025-01-02')).toBe('Kota Surabaya · Google Maps · 2 Jan 2025');
		expect(metaLine('', '', null)).toBe('');
	});
});

describe('liveStatusText', () => {
	it('menampilkan progres teks saat berjalan', () => {
		expect(liveStatusText(run({ status: 'running', progress: 42, message: '970/2302' }))).toBe(
			'Berjalan · 42% · 970/2.302 teks'
		);
	});

	it('antre bila worker belum mulai', () => {
		expect(liveStatusText(run({ status: 'running', message: '' }))).toBe('Mengantre…');
	});

	it('fase lain ditampilkan apa adanya', () => {
		expect(liveStatusText(run({ status: 'running', progress: 3, message: 'memuat model' }))).toBe(
			'Berjalan · memuat model'
		);
	});

	it('gagal dan selesai', () => {
		expect(liveStatusText(run({ status: 'failed', error: 'Model tidak bisa dimuat.' }))).toBe(
			'Gagal: Model tidak bisa dimuat.'
		);
		expect(liveStatusText(run())).toBe('Selesai. Hasil #3 ditambahkan ke riwayat.');
		expect(liveStatusText(undefined)).toBe('Siap dijalankan.');
	});
});

describe('summaryFromApi', () => {
	it('memetakan hasil API ke ringkasan kartu', () => {
		expect(summaryFromApi(run())).toEqual({
			id: 'r1',
			number: 3,
			created: '2026-12-19',
			repo: 'crypter70/IndoBERT-Sentiment-Analysis',
			counts: { pos: 2000, neu: 100, neg: 202 },
			skipped: 0,
			status: 'done',
			error: ''
		});
	});
});

describe('itemFromApi', () => {
	it('memetakan teks API ke baris daftar', () => {
		const t: AnnotationTextJSON = {
			row_no: 7,
			teks: 'Sering banjir',
			daerah: 'Kab. Sidoarjo',
			sumber: 'Google Maps',
			tanggal: null,
			raw_label: 'NEGATIVE',
			score: 0.91,
			kind: null
		};
		expect(itemFromApi(t)).toEqual({
			key: '7',
			meta: 'Kab. Sidoarjo · Google Maps',
			text: 'Sering banjir',
			kind: null,
			score: 0.91
		});
	});
});
