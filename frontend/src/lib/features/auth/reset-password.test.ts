import { describe, expect, it } from 'vitest';
import { validateResetPassword } from './reset-password';

describe('validateResetPassword', () => {
	it('sandi wajib, 8–128 karakter', () => {
		expect(validateResetPassword({ password: '' }).password).toBe('Isi kata sandi.');
		expect(validateResetPassword({ password: '1234567' }).password).toBe('Kata sandi minimal 8 karakter.');
		expect(validateResetPassword({ password: '😀'.repeat(129) }).password).toBe(
			'Kata sandi maksimal 128 karakter.'
		);
	});

	it('lolos untuk sandi sah, juga 8 emoji', () => {
		expect(validateResetPassword({ password: 'sandi-baru-1' })).toEqual({});
		expect(validateResetPassword({ password: '😀'.repeat(8) })).toEqual({});
	});
});
