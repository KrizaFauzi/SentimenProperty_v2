import { describe, expect, it } from 'vitest';
import { validateForgotPassword } from './forgot-password';

describe('validateForgotPassword', () => {
	it('lolos dengan email yang benar', () => {
		expect(validateForgotPassword({ email: 'rina@gmail.com' })).toEqual({});
	});

	it('email wajib diisi', () => {
		expect(validateForgotPassword({ email: '   ' }).email).toMatch(/Isi email/);
	});

	it('format email diperiksa', () => {
		expect(validateForgotPassword({ email: 'rina@gmail' }).email).toMatch(/Format email/);
	});

	it('email boleh ada spasi di tepi', () => {
		expect(validateForgotPassword({ email: ' rina@gmail.com ' })).toEqual({});
	});
});
