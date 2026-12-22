import { describe, expect, it } from 'vitest';
import { pinRealIp } from '#lib/dev-proxy.js';

describe('pinRealIp', () => {
	it('menimpa X-Real-IP kiriman klien dengan alamat soket', () => {
		const req = { headers: { 'x-real-ip': '6.6.6.6' }, socket: { remoteAddress: '203.0.113.9' } };
		pinRealIp(req);
		expect(req.headers['x-real-ip']).toBe('203.0.113.9');
	});

	it('menghapus X-Real-IP kiriman klien bila alamat soket tidak diketahui', () => {
		const req: { headers: Record<string, string>; socket: { remoteAddress?: string } } = {
			headers: { 'x-real-ip': '6.6.6.6' },
			socket: {}
		};
		pinRealIp(req);
		expect('x-real-ip' in req.headers).toBe(false);
	});
});
