// Logika murni kartu "Model Hugging Face" di Model & Dataset. `checkHfLink` memeriksa format link di
// browser (cepat, tanpa request); modelnya sendiri diperiksa dan diunduh backend (`/api/hf-models`).
import { ApiError, type HfModel } from '#lib/api.js';
import type { Kind } from '#lib/features/annotation/annotation.js';

export type HfCheck = { ok: true; repo: string } | { ok: false; error: string };

const HOSTS = new Set(['huggingface.co', 'hf.co']);
/** Segmen pertama yang bukan pemilik model (halaman situs Hugging Face). */
const RESERVED = new Set(['docs', 'blog', 'models', 'organizations', 'settings', 'collections', 'papers', 'tasks', 'learn', 'join', 'login', 'pricing', 'api']);
/** Nama pemilik/model: huruf, angka, `-`, `_`, `.`; diawali huruf/angka. */
const PART = /^[A-Za-z0-9][A-Za-z0-9_.-]*$/;
/** Batas panjang id repo Hugging Face. */
const MAX_REPO = 96;

const unknown: HfCheck = { ok: false, error: 'Link model tidak dikenali.' };

/**
 * Ambil `pemilik/nama` dari link model Hugging Face (`https://huggingface.co/…`, `hf.co/…`, tanpa
 * skema, atau `pemilik/nama` saja). Ekor link (`/tree/main`, query, hash) dibuang. `existing` = repo
 * yang sudah ada di daftar; dibandingkan tanpa membedakan huruf besar/kecil.
 */
export function checkHfLink(input: string, existing: readonly string[]): HfCheck {
	const text = input.trim();
	if (!text) return { ok: false, error: 'Tempel link model Hugging Face.' };

	let parts: string[];
	// `pemilik/nama` saja: pemilik tanpa titik, jadi bukan nama domain.
	if (/^[^/.:]+\/[^/]+$/.test(text)) {
		parts = text.split('/');
	} else {
		let url: URL;
		try {
			url = new URL(/^[a-z][a-z0-9+.-]*:/i.test(text) ? text : `https://${text}`);
		} catch {
			return unknown;
		}
		const host = url.hostname.toLowerCase().replace(/^www\./, '');
		if (!HOSTS.has(host) || !/^https?:$/.test(url.protocol)) {
			return url.hostname ? { ok: false, error: 'Link harus dari huggingface.co.' } : unknown;
		}
		parts = url.pathname.split('/').filter(Boolean);
		if (parts[0] === 'datasets') return { ok: false, error: 'Itu link dataset, bukan model.' };
		if (parts[0] === 'spaces') return { ok: false, error: 'Itu link Space, bukan model.' };
		if (RESERVED.has(parts[0] ?? '')) return unknown;
	}

	const [owner, name] = parts;
	if (!owner || !name || !PART.test(owner) || !PART.test(name)) return unknown;
	const repo = `${owner}/${name}`;
	if (repo.length > MAX_REPO) return unknown;
	if (existing.some((r) => r.toLowerCase() === repo.toLowerCase()))
		return { ok: false, error: 'Model ini sudah ada di daftar.' };
	return { ok: true, repo };
}

/** Halaman model di Hugging Face. */
export const hfUrl = (repo: string) => `https://huggingface.co/${repo}`;

const KB = 1024;
const MB = KB ** 2;
const GB = KB ** 3;

/** Ukuran file: KB/MB dibulatkan, GB satu desimal dengan koma. */
export function formatBytes(n: number): string {
	if (n > 0 && n < KB / 2) return '< 1 KB';
	if (n < MB) return `${Math.round(n / KB)} KB`;
	if (n < GB) return `${Math.round(n / MB)} MB`;
	return `${(n / GB).toFixed(1).replace('.', ',')} GB`;
}

const SENTIMENT: Record<string, Kind> = {
	positive: 'pos',
	pos: 'pos',
	positif: 'pos',
	negative: 'neg',
	neg: 'neg',
	negatif: 'neg',
	neutral: 'neu',
	neu: 'neu',
	netral: 'neu'
};

/** Tebakan sentimen dari nama label model (hanya untuk tampilan). `LABEL_0` dst. tidak dikenali. */
export function guessSentiment(label: string): Kind | undefined {
	const key = label.trim().toLowerCase();
	return Object.hasOwn(SENTIMENT, key) ? SENTIMENT[key] : undefined;
}

const ERRORS: Record<string, string> = {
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

/** Pesan galat untuk kartu; `fallback` = pesan untuk kode yang tidak dikenal (beda per aksi). */
export function hfErrorMessage(e: unknown, fallback = 'Model gagal ditambahkan. Coba lagi.'): string {
	if (e instanceof ApiError) return Object.hasOwn(ERRORS, e.code) ? ERRORS[e.code] : fallback;
	return 'Server tidak bisa dihubungi.';
}

/** Pengumuman setelah tambah model: file yang sudah ada di sistem langsung siap, sisanya diunduh. */
export function addedMessage(m: Pick<HfModel, 'repo' | 'status'>): string {
	return m.status === 'ready' ? `${m.repo} ditambahkan, siap dipakai.` : `${m.repo} ditambahkan, mulai diunduh.`;
}

/** Kartu perlu menanyakan ulang daftar selama ada model yang sedang diunduh. */
export const isPolling = (models: readonly HfModel[]) => models.some((m) => m.status === 'downloading');

/** Batas progres fase unduh (sisanya konversi 85–90, simpan 90–100; lihat ml/src/ml/hfmodel.py). */
const DOWNLOAD_END = 85;

/** Teks progres model yang sedang diunduh. */
export function progressText(m: HfModel): string {
	const p = m.progress;
	switch (m.message) {
		case 'mengunduh': {
			const done = (m.size_bytes * Math.min(p, DOWNLOAD_END)) / DOWNLOAD_END;
			return `Mengunduh ${p}% · ${formatBytes(done)} dari ${formatBytes(m.size_bytes)}`;
		}
		case 'mengonversi':
			return `Mengonversi ke safetensors · ${p}%`;
		case 'menyimpan':
			return `Menyimpan · ${p}%`;
		default:
			return p > 0 ? `Mengunduh ${p}%` : 'Menunggu giliran…';
	}
}
