import { afterEach, describe, expect, it, vi } from 'vitest';
import {
	ApiError,
	activateTraining,
	addHfModel,
	annotationTexts,
	cancelTraining,
	getTrainingOptions,
	listTrainings,
	listTrainingSources,
	previewTraining,
	startTraining,
	deleteDataset,
	deleteHfModel,
	enqueuePing,
	getHealth,
	getJob,
	getMe,
	getRegionMap,
	getPipeline,
	getSummary,
	getSummaryRegions,
	listAnnotations,
	listDatasets,
	listHfModels,
	logout,
	retryHfModel,
	startAnnotation,
	uploadDataset,
	signup,
	login,
	resendVerification,
	forgotPassword,
	resetPassword
} from './api';

function mockFetch(status: number, body: string, contentType = 'application/json') {
	vi.stubGlobal(
		'fetch',
		vi.fn(async () => new Response(body, { status, headers: { 'Content-Type': contentType } }))
	);
}

afterEach(() => vi.unstubAllGlobals());

describe('getHealth', () => {
	it('mengembalikan body degraded pada 503 (bukan error)', async () => {
		mockFetch(503, JSON.stringify({ status: 'degraded', checks: { redis: 'unavailable' } }));
		await expect(getHealth()).resolves.toEqual({
			status: 'degraded',
			checks: { redis: 'unavailable' }
		});
	});
});

describe('getJob', () => {
	it('melempar ApiError dengan code dari error envelope', async () => {
		mockFetch(404, JSON.stringify({ error: { code: 'job_not_found', message: 'tidak ada' } }));
		const err = await getJob('x').catch((e) => e);
		expect(err).toBeInstanceOf(ApiError);
		expect(err.status).toBe(404);
		expect(err.code).toBe('job_not_found');
	});

	it('mengembalikan status job pada 200', async () => {
		mockFetch(200, JSON.stringify({ id: 'x', status: 'done', progress: 100 }));
		await expect(getJob('x')).resolves.toMatchObject({ id: 'x', status: 'done', progress: 100 });
	});
});

describe('enqueuePing', () => {
	it('melempar ApiError bad_response untuk body non-JSON', async () => {
		mockFetch(502, '<html>Bad Gateway</html>', 'text/html');
		const err = await enqueuePing().catch((e) => e);
		expect(err).toBeInstanceOf(ApiError);
		expect(err.status).toBe(502);
		expect(err.code).toBe('bad_response');
	});

	it('mengirim POST dan mengembalikan id', async () => {
		mockFetch(202, JSON.stringify({ id: 'abc' }));
		await expect(enqueuePing()).resolves.toEqual({ id: 'abc' });
		expect(fetch).toHaveBeenCalledWith('/api/jobs/ping', expect.objectContaining({ method: 'POST' }));
	});
});

describe('getMe', () => {
	it('mengembalikan pengguna pada 200', async () => {
		mockFetch(200, JSON.stringify({ id: 'u1', email: 'a@x.com', name: 'Ani' }));
		await expect(getMe()).resolves.toEqual({ id: 'u1', email: 'a@x.com', name: 'Ani' });
	});

	it('mengembalikan null pada 401 (belum masuk)', async () => {
		mockFetch(401, JSON.stringify({ error: { code: 'unauthenticated', message: 'belum masuk' } }));
		await expect(getMe()).resolves.toBeNull();
	});

	it('melempar ApiError pada galat lain', async () => {
		mockFetch(500, JSON.stringify({ error: { code: 'session_unavailable', message: 'x' } }));
		const err = await getMe().catch((e) => e);
		expect(err).toBeInstanceOf(ApiError);
		expect(err.status).toBe(500);
	});
});

describe('logout', () => {
	it('selesai pada 204 tanpa body, memakai POST', async () => {
		const fetchMock = vi.fn(async () => new Response(null, { status: 204 }));
		vi.stubGlobal('fetch', fetchMock);
		await expect(logout()).resolves.toBeUndefined();
		expect(fetchMock).toHaveBeenCalledWith('/api/auth/logout', { method: 'POST' });
	});
});

describe('auth email + sandi', () => {
	function stub(status: number, body: unknown) {
		const fetchMock = vi.fn(
			async () =>
				new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
		);
		vi.stubGlobal('fetch', fetchMock);
		return fetchMock;
	}
	const json = { method: 'POST', headers: { 'Content-Type': 'application/json' } };
	const user = { id: 'u1', email: 'ani@x.com', name: 'Ani' };

	it('signup: POST body JSON, 202 selesai', async () => {
		const f = stub(202, {});
		const body = { name: 'Ani', email: 'ani@x.com', company: '', password: 'rahasia123' };
		await expect(signup(body)).resolves.toBeUndefined();
		expect(f).toHaveBeenCalledWith('/api/auth/signup', { ...json, body: JSON.stringify(body) });
	});

	it('signup: galat isian membawa fields', async () => {
		stub(400, { error: { code: 'invalid_input', message: 'x', fields: { email: 'Isi email Anda.' } } });
		const err = await signup({ name: 'A', email: '', company: '', password: 'x' }).catch((e) => e);
		expect(err).toBeInstanceOf(ApiError);
		expect(err.code).toBe('invalid_input');
		expect(err.fields).toEqual({ email: 'Isi email Anda.' });
	});

	it('login: POST email + sandi, mengembalikan pengguna', async () => {
		const f = stub(200, user);
		await expect(login('ani@x.com', 'rahasia123')).resolves.toEqual(user);
		expect(f).toHaveBeenCalledWith('/api/auth/login', {
			...json,
			body: JSON.stringify({ email: 'ani@x.com', password: 'rahasia123' })
		});
	});

	it('login: 401 melempar ApiError invalid_credentials tanpa fields', async () => {
		stub(401, { error: { code: 'invalid_credentials', message: 'x' } });
		const err = await login('ani@x.com', 'salah').catch((e) => e);
		expect(err.code).toBe('invalid_credentials');
		expect(err.fields).toBeUndefined();
	});

	it('resendVerification dan forgotPassword: POST {email}, 202', async () => {
		const f = stub(202, {});
		await expect(resendVerification('ani@x.com')).resolves.toBeUndefined();
		await expect(forgotPassword('ani@x.com')).resolves.toBeUndefined();
		const body = JSON.stringify({ email: 'ani@x.com' });
		expect(f).toHaveBeenNthCalledWith(1, '/api/auth/verify/resend', { ...json, body });
		expect(f).toHaveBeenNthCalledWith(2, '/api/auth/password/forgot', { ...json, body });
	});

	it('resetPassword: POST token + sandi, mengembalikan pengguna', async () => {
		const f = stub(200, user);
		await expect(resetPassword('tok', 'sandi-baru-1')).resolves.toEqual(user);
		expect(f).toHaveBeenCalledWith('/api/auth/password/reset', {
			...json,
			body: JSON.stringify({ token: 'tok', password: 'sandi-baru-1' })
		});
	});
});

describe('model Hugging Face', () => {
	it('listHfModels: GET daftar', async () => {
		mockFetch(200, JSON.stringify([{ id: 'm1', repo: 'a/b' }]));
		await expect(listHfModels()).resolves.toEqual([{ id: 'm1', repo: 'a/b' }]);
		expect(fetch).toHaveBeenCalledWith('/api/hf-models', undefined);
	});

	it('addHfModel: POST JSON berisi link', async () => {
		mockFetch(201, JSON.stringify({ id: 'm1', status: 'downloading' }));
		await expect(addHfModel('x')).resolves.toMatchObject({ id: 'm1' });
		expect(fetch).toHaveBeenCalledWith('/api/hf-models', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ link: 'x' })
		});
	});

	it('addHfModel: galat 422 menjadi ApiError dengan code', async () => {
		mockFetch(422, JSON.stringify({ error: { code: 'hf_gated', message: 'x' } }));
		const err = await addHfModel('a/b').catch((e) => e);
		expect(err).toBeInstanceOf(ApiError);
		expect(err.code).toBe('hf_gated');
	});

	it('retryHfModel: POST ke /retry', async () => {
		mockFetch(202, JSON.stringify({ id: '1', status: 'downloading' }));
		await retryHfModel('1');
		expect(fetch).toHaveBeenCalledWith('/api/hf-models/1/retry', { method: 'POST' });
	});

	it('deleteHfModel: DELETE dengan id ter-escape, selesai pada 204', async () => {
		const fetchMock = vi.fn(async () => new Response(null, { status: 204 }));
		vi.stubGlobal('fetch', fetchMock);
		await expect(deleteHfModel('a b')).resolves.toBeUndefined();
		expect(fetchMock).toHaveBeenCalledWith('/api/hf-models/a%20b', { method: 'DELETE' });
	});
});

describe('dataset', () => {
	it('listDatasets: GET daftar', async () => {
		mockFetch(200, JSON.stringify([{ id: 'd1', file_name: 'a.csv' }]));
		await expect(listDatasets()).resolves.toEqual([{ id: 'd1', file_name: 'a.csv' }]);
		expect(fetch).toHaveBeenCalledWith('/api/datasets', undefined);
	});

	it('uploadDataset: POST FormData berisi file + angka pemeriksaan, tanpa Content-Type manual', async () => {
		mockFetch(201, JSON.stringify({ id: 'd1' }));
		const file = new File(['teks\nhalo\n'], 'ulasan.csv', { type: 'text/csv' });
		await expect(
			uploadDataset(file, { rows: 120, skipped: 3, has_region: true, has_source: false, has_date: true })
		).resolves.toMatchObject({ id: 'd1' });
		const [url, init] = vi.mocked(fetch).mock.calls[0] as [string, RequestInit];
		expect(url).toBe('/api/datasets');
		expect(init.method).toBe('POST');
		expect(init.headers).toBeUndefined();
		const form = init.body as FormData;
		expect((form.get('file') as File).name).toBe('ulasan.csv');
		expect(Object.fromEntries([...form.entries()].filter(([k]) => k !== 'file'))).toEqual({
			rows: '120',
			skipped: '3',
			has_region: 'true',
			has_source: 'false',
			has_date: 'true'
		});
	});

	it('deleteDataset: DELETE dengan id ter-escape, selesai pada 204', async () => {
		const fetchMock = vi.fn(async () => new Response(null, { status: 204 }));
		vi.stubGlobal('fetch', fetchMock);
		await expect(deleteDataset('a/b')).resolves.toBeUndefined();
		expect(fetchMock).toHaveBeenCalledWith('/api/datasets/a%2Fb', { method: 'DELETE' });
	});
});

describe('anotasi', () => {
	function capture(status = 200, body = '{}') {
		const fn = vi.fn(async () => new Response(body, { status, headers: { 'Content-Type': 'application/json' } }));
		vi.stubGlobal('fetch', fn);
		return fn;
	}

	it('listAnnotations mengirim dataset_id', async () => {
		const fn = capture(200, '[]');
		await listAnnotations('d 1');
		expect(fn).toHaveBeenCalledWith('/api/annotations?dataset_id=d%201', undefined);
	});

	it('startAnnotation mengirim JSON', async () => {
		const fn = capture(202, '{"id":"r1"}');
		await expect(startAnnotation({ dataset_id: 'd', model_id: 'm', label_map: { A: 'pos' } })).resolves.toEqual({
			id: 'r1'
		});
		expect(fn).toHaveBeenCalledWith('/api/annotations', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: '{"dataset_id":"d","model_id":"m","label_map":{"A":"pos"}}'
		});
	});

	it('startAnnotation melempar busy', async () => {
		capture(409, JSON.stringify({ error: { code: 'busy', message: 'Sedang ada anotasi lain' } }));
		const err = await startAnnotation({ dataset_id: 'd', model_id: 'm', label_map: {} }).catch((e) => e);
		expect(err).toBeInstanceOf(ApiError);
		expect(err.code).toBe('busy');
	});

	it('annotationTexts mengirim filter yang terisi saja', async () => {
		const fn = capture(200, '{"total":0,"counts":{},"items":[]}');
		await annotationTexts('r1', { kind: 'ignored', q: '50% DP', limit: 100 });
		expect(fn).toHaveBeenCalledWith('/api/annotations/r1/texts?kind=ignored&q=50%25%20DP&limit=100', undefined);
		await annotationTexts('r1', { q: '  ', offset: 0 });
		expect(fn).toHaveBeenLastCalledWith('/api/annotations/r1/texts?offset=0', undefined);
	});
});

describe('training', () => {
	function capture(status = 200, body = '{}') {
		const fn = vi.fn(async () =>
			status === 204
				? new Response(null, { status })
				: new Response(body, { status, headers: { 'Content-Type': 'application/json' } })
		);
		vi.stubGlobal('fetch', fn);
		return fn;
	}
	const pre = { caseFolding: true, cleanSymbols: true, stopwords: true, lemmatize: false };

	it('GET options, sources, list', async () => {
		const fn = capture(200, '[]');
		await getTrainingOptions();
		expect(fn).toHaveBeenLastCalledWith('/api/trainings/options', undefined);
		await listTrainingSources();
		expect(fn).toHaveBeenLastCalledWith('/api/trainings/sources', undefined);
		await listTrainings();
		expect(fn).toHaveBeenLastCalledWith('/api/trainings', undefined);
	});

	it('startTraining: POST JSON', async () => {
		const fn = capture(202, '{"id":"t1"}');
		const body = { annotation_run_id: 'r1', algorithm: 'svm', library: 'sastrawi', preprocess: pre };
		await expect(startTraining(body)).resolves.toEqual({ id: 't1' });
		expect(fn).toHaveBeenCalledWith('/api/trainings', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(body)
		});
	});

	it('startTraining melempar busy', async () => {
		capture(409, JSON.stringify({ error: { code: 'busy', message: 'Sedang ada training lain' } }));
		const err = await startTraining({
			annotation_run_id: 'r1',
			algorithm: 'svm',
			library: 'sastrawi',
			preprocess: pre
		}).catch((e) => e);
		expect(err).toBeInstanceOf(ApiError);
		expect(err.code).toBe('busy');
	});

	it('cancelTraining: POST, selesai pada 204', async () => {
		const fn = capture(204);
		await expect(cancelTraining('a/b')).resolves.toBeUndefined();
		expect(fn).toHaveBeenCalledWith('/api/trainings/a%2Fb/cancel', { method: 'POST' });
	});

	it('activateTraining: POST ke versi itu, 202 selama menebak', async () => {
		const fn = capture(202, '{"id":"a/b","activation":"running"}');
		await expect(activateTraining('a/b')).resolves.toMatchObject({ activation: 'running' });
		expect(fn).toHaveBeenCalledWith('/api/trainings/a%2Fb/activate', { method: 'POST' });
	});

	it('getPipeline: GET posisi alur', async () => {
		const fn = capture(200, '{"datasets":1,"active":null}');
		await expect(getPipeline()).resolves.toMatchObject({ datasets: 1, active: null });
		expect(fn).toHaveBeenCalledWith('/api/pipeline', undefined);
	});

	it('previewTraining: POST JSON dengan row_nos opsional', async () => {
		const fn = capture(200, '{"items":[]}');
		const body = { annotation_run_id: 'r1', library: 'sastrawi', preprocess: pre, row_nos: [3, 9] };
		await expect(previewTraining(body)).resolves.toEqual({ items: [] });
		expect(fn).toHaveBeenCalledWith('/api/trainings/preview', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(body)
		});
	});
});

describe('getSummaryRegions', () => {
	it('GET /api/summary/regions dengan periode, page dan daerah yang terisi saja', async () => {
		mockFetch(200, '{"items":[]}');
		await expect(getSummaryRegions('30')).resolves.toEqual({ items: [] });
		expect(fetch).toHaveBeenLastCalledWith('/api/summary/regions?periode=30', undefined);
		await getSummaryRegions('90', { page: 2 });
		expect(fetch).toHaveBeenLastCalledWith('/api/summary/regions?periode=90&page=2', undefined);
		await getSummaryRegions('semua', { daerah: '35 78' });
		expect(fetch).toHaveBeenLastCalledWith('/api/summary/regions?periode=semua&daerah=35%2078', undefined);
		await getSummaryRegions('365', { page: 1, daerah: '' });
		expect(fetch).toHaveBeenLastCalledWith('/api/summary/regions?periode=365&page=1', undefined);
	});
});

describe('getRegionMap', () => {
	it('GET /api/map?periode= dan mengembalikan body', async () => {
		mockFetch(200, '{"area":"Jawa Timur"}');
		await expect(getRegionMap('semua')).resolves.toEqual({ area: 'Jawa Timur' });
		expect(fetch).toHaveBeenCalledWith('/api/map?periode=semua', undefined);
	});
});

describe('getSummary', () => {
	it('GET /api/summary?periode= dan mengembalikan body', async () => {
		mockFetch(200, '{"area":"Jawa Timur"}');
		await expect(getSummary('30')).resolves.toEqual({ area: 'Jawa Timur' });
		expect(fetch).toHaveBeenCalledWith('/api/summary?periode=30', undefined);
	});

	it('periode 90 dan semua diteruskan ke query', async () => {
		mockFetch(200, '{}');
		await getSummary('90');
		expect(fetch).toHaveBeenLastCalledWith('/api/summary?periode=90', undefined);
		await getSummary('semua');
		expect(fetch).toHaveBeenLastCalledWith('/api/summary?periode=semua', undefined);
	});

	it('401 → ApiError', async () => {
		mockFetch(401, JSON.stringify({ error: { code: 'unauthorized', message: 'Belum masuk' } }));
		await expect(getSummary('30')).rejects.toBeInstanceOf(ApiError);
	});
});
