import { describe, expect, it } from 'vitest';
import { ApiError } from '#lib/api.js';
import { jobErrorMessage } from './job-demo';

describe('jobErrorMessage', () => {
	it('belum masuk: minta masuk dulu', () => {
		expect(jobErrorMessage(new ApiError(401, 'unauthenticated', 'belum masuk'))).toBe(
			'Masuk dulu untuk mencoba job.'
		);
	});
	it('galat lain: pesannya apa adanya', () => {
		expect(jobErrorMessage(new ApiError(500, 'queue_unavailable', 'antrean job tidak tersedia'))).toBe(
			'antrean job tidak tersedia'
		);
		expect(jobErrorMessage(new Error('x'))).toBe('x');
		expect(jobErrorMessage('putus')).toBe('putus');
	});
});
