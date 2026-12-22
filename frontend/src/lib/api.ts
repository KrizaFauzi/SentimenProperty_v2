// Klien API backend Go. Semua permintaan lewat /api (di-proxy Vite saat dev, nginx saat produksi).
import type { Kind } from '#lib/features/annotation/annotation.js';
import type { LabelChoice } from '#lib/features/annotation/label-map.js';
import type { SummaryPeriod } from '#lib/features/dashboard/dashboard.js';
import type { SummaryData } from '#lib/features/dashboard/data.js';
import type { MapText } from '#lib/features/region-map/data.js';
import type { MultiPolygonCoords } from '#lib/map/leaflet.js';
import type { Counts, Sentiment } from '#lib/sentiment.js';

export type Health = { status: 'ok' | 'degraded'; checks: Record<string, string> };

export type JobStatus = {
	id: string;
	type: string;
	status: 'queued' | 'running' | 'done' | 'failed';
	progress: number;
	message: string;
	attempts: number;
	created_at: string;
	updated_at: string;
};

export type User = { id: string; email: string; name: string };

export type HfLabel = { id: number; name: string };

/** Model Hugging Face penanda sentimen (kartu Model & Dataset). `progress` hanya saat `downloading`. */
export type HfModel = {
	id: string;
	repo: string;
	revision: string;
	status: 'downloading' | 'ready' | 'failed';
	progress: number;
	/** Fase unduhan: `mengunduh`, `mengonversi`, `menyimpan` (kosong = masih antre). */
	message: string;
	size_bytes: number;
	file_count: number;
	labels: HfLabel[];
	/** Pemetaan label terakhir yang dipakai di Anotasi (isian awal). */
	label_map: Record<string, LabelChoice>;
	model_type: string;
	license: string;
	weights_format: 'safetensors' | 'bin';
	error: string;
	added_by: { name: string } | null;
	created_at: string;
	downloaded_at: string | null;
};

/** Dataset CSV unggahan (kartu Unggah dataset). Angka baris & kolom dihitung browser saat memeriksa file. */
export type Dataset = {
	id: string;
	file_name: string;
	size_bytes: number;
	rows: number;
	skipped: number;
	has_region: boolean;
	has_source: boolean;
	has_date: boolean;
	uploaded_by: { name: string } | null;
	created_at: string;
	/** Tebakan model aktif; `null` = tidak ada model aktif, atau tebakannya belum dibuat. */
	prediction: DatasetPrediction | null;
};

/** Label tebakan model aktif untuk satu dataset; jumlahnya baru bermakna saat `done`. */
export type DatasetPrediction = {
	status: 'running' | 'done' | 'failed';
	error: string;
	total: number;
	counts: { pos: number; neu: number; neg: number };
	/** Teks yang kosong setelah preprocessing: tidak diberi label. */
	skipped: number;
};

/** Hasil pemeriksaan CSV di browser yang ikut dikirim bersama file. */
export type DatasetFacts = {
	rows: number;
	skipped: number;
	has_region: boolean;
	has_source: boolean;
	has_date: boolean;
};

/** Satu hasil anotasi (halaman Anotasi). `progress`/`message` hanya bermakna saat `running`. */
export type AnnotationRunJSON = {
	id: string;
	dataset_id: string;
	/** `null` bila model sudah dihapus. */
	model_id: string | null;
	model_repo: string;
	number: number;
	label_map: Record<string, LabelChoice>;
	status: 'running' | 'done' | 'failed';
	progress: number;
	/** Saat berjalan: `memuat model`, `n/total`, `menyimpan` (kosong = masih antre). */
	message: string;
	error: string;
	total: number;
	counts: { pos: number; neu: number; neg: number };
	/** Teks berlabel "Abaikan". */
	skipped: number;
	created_at: string;
	finished_at: string | null;
};

export type AnnotationTextJSON = {
	row_no: number;
	teks: string;
	daerah: string;
	sumber: string;
	/** yyyy-mm-dd, `null` bila tidak ada. */
	tanggal: string | null;
	raw_label: string;
	score: number;
	/** `null` = diabaikan. */
	kind: Kind | null;
};

export type AnnotationTextPage = {
	total: number;
	counts: { all: number; pos: number; neu: number; neg: number; ignored: number };
	items: AnnotationTextJSON[];
};

export type TrainingOptions = {
	algorithms: { id: string; label: string; features: string; model: string }[];
	libraries: { id: string; label: string }[];
};

export type TrainingSourceRun = {
	id: string;
	number: number;
	model_repo: string;
	finished_at: string | null;
	pos: number;
	neu: number;
	neg: number;
};

export type TrainingSource = {
	dataset_id: string;
	file_name: string;
	has_region: boolean;
	runs: TrainingSourceRun[];
};

export type TrainingPreprocess = {
	caseFolding: boolean;
	cleanSymbols: boolean;
	stopwords: boolean;
	lemmatize: boolean;
};

export type TrainingJSON = {
	id: string;
	dataset_id: string;
	file_name: string;
	annotation_run_id: string;
	annotation_number: number;
	algorithm: string;
	library: string;
	preprocess: TrainingPreprocess;
	status: 'running' | 'done' | 'failed';
	progress: number;
	/** Kunci langkah worker: preprocess, features, fit, evaluate, save; kosong = masih antre. */
	step: string;
	message: string;
	version: number | null;
	/** Model aktif akun ini (paling banyak satu). */
	is_active: boolean;
	/** `running` = sedang menebak semua dataset sebelum menjadi aktif; `failed` = batal, model lama tetap aktif. */
	activation: '' | 'running' | 'failed';
	/** 0–100, hanya bermakna saat `activation` running. */
	activation_progress: number;
	activation_error: string;
	/** Null sampai training selesai. */
	train: number | null;
	test: number | null;
	/** Baris = label asli, kolom = prediksi, urutan neg, neu, pos. Null sampai done. */
	confusion: number[][] | null;
	error: string;
	created_at: string;
	finished_at: string | null;
};

export type PreviewItem = {
	row_no: number;
	teks: string;
	/** `result` null = dibuang. */
	tokens: { original: string; result: string | null }[];
};

export type TrainingPreview = { items: PreviewItem[] };

export type AnnotationTextFilter = { kind?: Kind | 'ignored'; q?: string; offset?: number; limit?: number };

export class ApiError extends Error {
	constructor(
		public status: number,
		public code: string,
		message: string,
		/** Pesan per kolom form untuk `invalid_input` (rute auth). */
		public fields?: Record<string, string>
	) {
		super(message);
		this.name = 'ApiError';
	}
}

async function request<T>(path: string, init?: RequestInit, okStatuses: number[] = []): Promise<T> {
	const res = await fetch(path, init);
	// 204: sukses tanpa body (mis. keluar).
	if (res.status === 204) return undefined as T;
	let body: unknown;
	try {
		body = await res.json();
	} catch {
		throw new ApiError(res.status, 'bad_response', `Respons tidak valid dari server (${res.status})`);
	}
	if (res.ok || okStatuses.includes(res.status)) return body as T;

	const err = (body as { error?: { code?: string; message?: string; fields?: Record<string, string> } })?.error;
	throw new ApiError(res.status, err?.code ?? 'unknown', err?.message ?? `HTTP ${res.status}`, err?.fields);
}

/** 503 tetap dikembalikan sebagai body: artinya ada dependensi yang tidak sehat. */
export const getHealth = () => request<Health>('/api/health', undefined, [503]);

export const enqueuePing = () => request<{ id: string }>('/api/jobs/ping', { method: 'POST' });

export const getJob = (id: string) => request<JobStatus>(`/api/jobs/${encodeURIComponent(id)}`);

/** Pengguna yang sedang masuk, atau `null` bila belum masuk (401). */
export async function getMe(): Promise<User | null> {
	try {
		return await request<User>('/api/auth/me');
	} catch (e) {
		if (e instanceof ApiError && e.status === 401) return null;
		throw e;
	}
}

export async function logout(): Promise<void> {
	await request<void>('/api/auth/logout', { method: 'POST' });
}

const postJSON = (body: unknown): RequestInit => ({
	method: 'POST',
	headers: { 'Content-Type': 'application/json' },
	body: JSON.stringify(body)
});

/** Daftar dengan email + sandi; selalu 202 (email verifikasi dikirim bila perlu). */
export async function signup(body: { name: string; email: string; company: string; password: string }): Promise<void> {
	await request<unknown>('/api/auth/signup', postJSON(body));
}

/** Masuk dengan email + sandi; sukses memasang cookie sesi. */
export const login = (email: string, password: string) =>
	request<User>('/api/auth/login', postJSON({ email, password }));

export async function resendVerification(email: string): Promise<void> {
	await request<unknown>('/api/auth/verify/resend', postJSON({ email }));
}

export async function forgotPassword(email: string): Promise<void> {
	await request<unknown>('/api/auth/password/forgot', postJSON({ email }));
}

/** Sandi baru dari tautan email; sukses memasang cookie sesi baru. */
export const resetPassword = (token: string, password: string) =>
	request<User>('/api/auth/password/reset', postJSON({ token, password }));

export const listHfModels = () => request<HfModel[]>('/api/hf-models', undefined);

export const addHfModel = (link: string) =>
	request<HfModel>('/api/hf-models', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ link })
	});

export const retryHfModel = (id: string) =>
	request<HfModel>(`/api/hf-models/${encodeURIComponent(id)}/retry`, { method: 'POST' });

export async function deleteHfModel(id: string): Promise<void> {
	await request<void>(`/api/hf-models/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export const listDatasets = () => request<Dataset[]>('/api/datasets', undefined);

/** Multipart: browser mengisi Content-Type (dengan boundary) sendiri, jadi header tidak diatur. */
export function uploadDataset(file: File, facts: DatasetFacts): Promise<Dataset> {
	const form = new FormData();
	form.append('file', file);
	for (const [k, v] of Object.entries(facts)) form.append(k, String(v));
	return request<Dataset>('/api/datasets', { method: 'POST', body: form });
}

export async function deleteDataset(id: string): Promise<void> {
	await request<void>(`/api/datasets/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export const listAnnotations = (datasetId: string) =>
	request<AnnotationRunJSON[]>(`/api/annotations?dataset_id=${encodeURIComponent(datasetId)}`, undefined);

export const startAnnotation = (body: {
	dataset_id: string;
	model_id: string;
	label_map: Record<string, LabelChoice>;
}) =>
	request<AnnotationRunJSON>('/api/annotations', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body)
	});

export const getTrainingOptions = () => request<TrainingOptions>('/api/trainings/options', undefined);

export const listTrainingSources = () => request<TrainingSource[]>('/api/trainings/sources', undefined);

export const listTrainings = () => request<TrainingJSON[]>('/api/trainings', undefined);

export const startTraining = (body: {
	annotation_run_id: string;
	algorithm: string;
	library: string;
	preprocess: TrainingPreprocess;
}) =>
	request<TrainingJSON>('/api/trainings', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body)
	});

export async function cancelTraining(id: string): Promise<void> {
	await request<void>(`/api/trainings/${encodeURIComponent(id)}/cancel`, { method: 'POST' });
}

/**
 * Mulai mengaktifkan versi ini (202, `activation: 'running'`): model menebak semua dataset dulu, baru menggantikan model
 * aktif. Versi yang sudah aktif (200) hanya mengulang tebakan yang gagal.
 */
export const activateTraining = (id: string) =>
	request<TrainingJSON>(`/api/trainings/${encodeURIComponent(id)}/activate`, { method: 'POST' });

/** Posisi akun di alur unggah → anotasi → training → model aktif. */
export type Pipeline = {
	datasets: number;
	/** Hasil anotasi yang selesai. */
	annotations: number;
	/** Model yang selesai dilatih. */
	models: number;
	active: { version: number; confusion: number[][] } | null;
	/** Dataset yang belum / gagal ditebak model aktif. */
	pending: number;
	failed: number;
	activating_version: number | null;
};

export const getPipeline = () => request<Pipeline>('/api/pipeline', undefined);

export const previewTraining = (body: {
	annotation_run_id: string;
	library: string;
	preprocess: TrainingPreprocess;
	row_nos?: number[];
}) =>
	request<TrainingPreview>('/api/trainings/preview', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body)
	});

/** Parameter kosong tidak dikirim. */
export function annotationTexts(id: string, f: AnnotationTextFilter): Promise<AnnotationTextPage> {
	const params: string[] = [];
	const add = (k: string, v: string | number | undefined) => {
		if (v !== undefined && String(v).trim() !== '') params.push(`${k}=${encodeURIComponent(String(v))}`);
	};
	add('kind', f.kind);
	add('q', f.q?.trim());
	add('offset', f.offset);
	add('limit', f.limit);
	const qs = params.length ? `?${params.join('&')}` : '';
	return request<AnnotationTextPage>(`/api/annotations/${encodeURIComponent(id)}/texts${qs}`, undefined);
}

/**
 * Ringkasan dashboard dari tebakan model aktif untuk satu periode (kunci di `dashboard.ts`: 30, 90,
 * 365, semua), opsional hanya teks yang menyebut `aspect` (nama tak dikenal → 400 `invalid_aspect`).
 * Bagian yang tidak ada dirapikan `normalizeSummary`.
 */
export const getSummary = (period: SummaryPeriod, aspect = '') =>
	request<Partial<SummaryData>>(
		`/api/summary?periode=${period}${aspect ? `&aspek=${encodeURIComponent(aspect)}` : ''}`
	);

/** Isi Peta Daerah (`prompt/Feature-BE/MAP.md`, aspek: `ASPEK.md`). */
export type RegionMapJSON = {
	area: string;
	period: SummaryPeriod;
	periodLabel: string;
	allTimeTotal: number;
	aspects: string[];
	/** Teks di peta yang tidak menyebut aspek apa pun. */
	noAspect: number;
	regions: {
		id: string;
		name: string;
		short: string;
		shape: MultiPolygonCoords;
		counts: Counts;
		/** Jumlah per aspek, urutan `aspects`. */
		cells: Counts[];
		/** Terbaru dulu: 3 teks terbaru daerah ini + 3 terbaru tiap aspek (tanpa ganda). */
		texts: MapText[];
	}[];
	/** Sama seperti `texts`, dari semua daerah yang dikenali. */
	areaTexts: MapText[];
	unmatched: Counts;
};

export const getRegionMap = (period: SummaryPeriod) =>
	request<RegionMapJSON>('/api/map?periode=' + period, undefined);

/** Satu baris peringkat daerah; `rank` = posisi di seluruh peringkat (1-based). */
export type RegionRankItem = { rank: number; id: string; name: string; total: number; score: number; kind: Sentiment };

/** Satu halaman peringkat daerah (10 baris). `page` bisa berbeda dari yang diminta (dijepit server). */
export type RegionPage = {
	period: SummaryPeriod;
	page: number;
	pageSize: number;
	total: number;
	/** 0 bila tidak ada daerah bertekst. */
	totalPages: number;
	items: RegionRankItem[];
};

/**
 * Halaman peringkat daerah dari `GET /api/summary/regions`. `daerah` (id) mengalahkan `page`: server
 * mengembalikan halaman tempat daerah itu berada. Parameter kosong tidak dikirim.
 */
export function getSummaryRegions(
	period: SummaryPeriod,
	opts: { page?: number; daerah?: string; aspek?: string } = {}
): Promise<RegionPage> {
	let qs = `periode=${encodeURIComponent(period)}`;
	if (opts.aspek) qs += `&aspek=${encodeURIComponent(opts.aspek)}`;
	if (opts.page !== undefined) qs += `&page=${opts.page}`;
	if (opts.daerah) qs += `&daerah=${encodeURIComponent(opts.daerah)}`;
	return request<RegionPage>(`/api/summary/regions?${qs}`, undefined);
}
