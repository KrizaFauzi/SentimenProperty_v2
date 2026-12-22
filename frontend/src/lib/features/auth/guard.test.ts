import { afterEach, describe, expect, it, vi } from 'vitest';
import { signedInRedirect } from './guard';

function mockFetch(status: number, body: string) {
	vi.stubGlobal('fetch', vi.fn(async () => new Response(body, { status })));
}

afterEach(() => vi.unstubAllGlobals());

describe('signedInRedirect', () => {
	it('mengarah ke dashboard bila sudah masuk', async () => {
		mockFetch(200, JSON.stringify({ id: 'u1', email: 'a@x.com', name: 'Ani' }));
		await expect(signedInRedirect()).resolves.toBe('/dashboard');
	});

	it('null bila belum masuk (401)', async () => {
		mockFetch(401, JSON.stringify({ error: { code: 'unauthenticated', message: 'belum masuk' } }));
		await expect(signedInRedirect()).resolves.toBeNull();
	});

	it('null bila backend gagal, agar halaman masuk tetap bisa dibuka', async () => {
		vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('network'); }));
		await expect(signedInRedirect()).resolves.toBeNull();
	});
});
