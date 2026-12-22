import { describe, expect, it } from 'vitest';
import { ApiError, type HfModel } from '#lib/api.js';
import {
	addedMessage,
	checkHfLink,
	formatBytes,
	guessSentiment,
	hfErrorMessage,
	hfUrl,
	isPolling,
	progressText
} from './hf';

const ok = (repo: string) => ({ ok: true, repo });
const err = (error: string) => ({ ok: false, error });

describe('checkHfLink', () => {
	it('menerima link model dan mengambil pemilik/nama', () => {
		const repo = 'w11wo/indonesian-roberta-base-sentiment-classifier';
		expect(checkHfLink(`https://huggingface.co/${repo}`, [])).toEqual(ok(repo));
		expect(checkHfLink(`  http://www.huggingface.co/${repo}/  `, [])).toEqual(ok(repo));
		expect(checkHfLink(`huggingface.co/${repo}`, [])).toEqual(ok(repo));
		expect(checkHfLink(`https://hf.co/${repo}`, [])).toEqual(ok(repo));
		expect(checkHfLink(repo, [])).toEqual(ok(repo));
	});

	it('membuang ekor link: /tree/main, query, hash', () => {
		expect(checkHfLink('https://huggingface.co/a-b/c.d_e/tree/main?x=1#readme', [])).toEqual(ok('a-b/c.d_e'));
		expect(checkHfLink('https://HuggingFace.co/Org/Model?library=transformers', [])).toEqual(ok('Org/Model'));
	});

	it('kosong', () => {
		expect(checkHfLink('   ', [])).toEqual(err('Tempel link model Hugging Face.'));
	});

	it('domain lain', () => {
		expect(checkHfLink('https://github.com/a/b', [])).toEqual(err('Link harus dari huggingface.co.'));
		expect(checkHfLink('https://huggingface.co.evil.com/a/b', [])).toEqual(err('Link harus dari huggingface.co.'));
		expect(checkHfLink('ftp://huggingface.co/a/b', [])).toEqual(err('Link harus dari huggingface.co.'));
	});

	it('link dataset atau Space', () => {
		expect(checkHfLink('https://huggingface.co/datasets/a/b', [])).toEqual(err('Itu link dataset, bukan model.'));
		expect(checkHfLink('https://huggingface.co/spaces/a/b', [])).toEqual(err('Itu link Space, bukan model.'));
	});

	it('format tidak dikenali', () => {
		const bad = err('Link model tidak dikenali.');
		expect(checkHfLink('https://huggingface.co/', [])).toEqual(bad);
		expect(checkHfLink('https://huggingface.co/bert-base-uncased', [])).toEqual(bad);
		expect(checkHfLink('https://huggingface.co/docs/transformers', [])).toEqual(bad);
		expect(checkHfLink('https://huggingface.co/models?search=indo', [])).toEqual(bad);
		expect(checkHfLink('https://huggingface.co/-a/b', [])).toEqual(bad);
		expect(checkHfLink('a/b c', [])).toEqual(bad);
		expect(checkHfLink('https://huggingface.co/a/%20b', [])).toEqual(bad);
		expect(checkHfLink(`a/${'x'.repeat(97)}`, [])).toEqual(bad);
		expect(checkHfLink('http://', [])).toEqual(bad);
	});

	it('sudah ada di daftar (huruf besar/kecil sama saja)', () => {
		expect(checkHfLink('https://huggingface.co/Org/Model', ['org/model'])).toEqual(
			err('Model ini sudah ada di daftar.')
		);
	});
});

it('hfUrl', () => {
	expect(hfUrl('a/b')).toBe('https://huggingface.co/a/b');
});

const MB = 1024 ** 2;

function model(over: Partial<HfModel>): HfModel {
	return {
		id: 'm1',
		repo: 'a/b',
		revision: 'abc',
		status: 'downloading',
		progress: 0,
		message: '',
		size_bytes: 0,
		file_count: 0,
		labels: [],
		label_map: {},
		model_type: '',
		license: '',
		weights_format: 'safetensors',
		error: '',
		added_by: null,
		created_at: '2026-12-16T00:00:00Z',
		downloaded_at: null,
		...over
	};
}

it('formatBytes', () => {
	expect(formatBytes(0)).toBe('0 KB');
	// File kecil (mis. CSV beberapa baris) tidak tampil "0 KB".
	expect(formatBytes(187)).toBe('< 1 KB');
	expect(formatBytes(512)).toBe('1 KB');
	expect(formatBytes(500 * 1024)).toBe('500 KB');
	expect(formatBytes(498 * MB)).toBe('498 MB');
	expect(formatBytes(1.5 * 1024 ** 3)).toBe('1,5 GB');
});

it('guessSentiment', () => {
	for (const l of ['positive', 'POS', 'positif']) expect(guessSentiment(l)).toBe('pos');
	for (const l of ['negative', 'neg', 'Negatif']) expect(guessSentiment(l)).toBe('neg');
	for (const l of ['neutral', 'neu', 'netral']) expect(guessSentiment(l)).toBe('neu');
	expect(guessSentiment('LABEL_0')).toBeUndefined();
	expect(guessSentiment('constructor')).toBeUndefined();
});

describe('hfErrorMessage', () => {
	const cases: Record<string, string> = {
		invalid_link: 'Link model tidak dikenali.',
		duplicate: 'Model ini sudah ada di daftar.',
		hf_not_found: 'Model tidak ditemukan atau privat.',
		hf_gated: 'Model ini butuh persetujuan akses di Hugging Face.',
		hf_not_classifier: 'Bukan model klasifikasi teks.',
		hf_no_labels: 'Model tidak punya daftar label.',
		hf_no_weights: 'Model tidak punya file yang bisa dipakai.',
		hf_too_large: 'Model terlalu besar (maks 2 GB).',
		hf_unavailable: 'Hugging Face sedang tidak bisa dihubungi. Coba lagi.',
		queue_unavailable: 'Antrean unduhan tidak tersedia. Coba lagi.',
		unauthenticated: 'Sesi berakhir. Masuk lagi.'
	};
	it('memetakan kode galat ke pesan kartu', () => {
		for (const [code, msg] of Object.entries(cases)) expect(hfErrorMessage(new ApiError(400, code, ''))).toBe(msg);
	});
	it('kode lain dan galat jaringan', () => {
		expect(hfErrorMessage(new ApiError(500, 'db_unavailable', ''))).toBe('Model gagal ditambahkan. Coba lagi.');
		expect(hfErrorMessage(new ApiError(500, 'toString', ''))).toBe('Model gagal ditambahkan. Coba lagi.');
		expect(hfErrorMessage(new TypeError('fetch failed'))).toBe('Server tidak bisa dihubungi.');
	});
	it('pesan cadangan per aksi', () => {
		expect(hfErrorMessage(new ApiError(500, 'db_unavailable', ''), 'Model gagal dihapus.')).toBe('Model gagal dihapus.');
	});
});

it('isPolling', () => {
	expect(isPolling([])).toBe(false);
	expect(isPolling([model({ status: 'ready' }), model({ status: 'failed' })])).toBe(false);
	expect(isPolling([model({ status: 'ready' }), model({ status: 'downloading' })])).toBe(true);
});

it('progressText', () => {
	expect(progressText(model({}))).toBe('Menunggu giliran…');
	expect(progressText(model({ progress: 42, message: 'mengunduh', size_bytes: 500 * MB }))).toBe(
		'Mengunduh 42% · 247 MB dari 500 MB'
	);
	expect(progressText(model({ progress: 87, message: 'mengonversi' }))).toBe('Mengonversi ke safetensors · 87%');
	expect(progressText(model({ progress: 95, message: 'menyimpan' }))).toBe('Menyimpan · 95%');
});

describe('addedMessage', () => {
	it('model yang file-nya sudah ada langsung siap dipakai', () => {
		expect(addedMessage({ repo: 'org/m', status: 'ready' })).toBe('org/m ditambahkan, siap dipakai.');
	});
	it('model baru (atau ikut unduhan akun lain) mulai diunduh', () => {
		expect(addedMessage({ repo: 'org/m', status: 'downloading' })).toBe('org/m ditambahkan, mulai diunduh.');
	});
});
