import { describe, expect, it } from 'vitest';
import { validateLogin } from './login';

const valid = { email: 'rina@gmail.com', password: 'Rahasia123!' };

describe('validateLogin', () => {
	it('lolos dengan email dan kata sandi terisi', () => {
		expect(validateLogin(valid)).toEqual({});
	});

	it('email dan kata sandi wajib diisi', () => {
		const e = validateLogin({ email: '  ', password: '' });
		expect(Object.keys(e).sort()).toEqual(['email', 'password']);
	});

	it('format email diperiksa', () => {
		expect(validateLogin({ ...valid, email: 'rina@gmail' }).email).toMatch(/Format email/);
	});

	it('email boleh ada spasi di tepi', () => {
		expect(validateLogin({ ...valid, email: ' rina@gmail.com ' })).toEqual({});
	});

	it('kata sandi pendek tetap diterima (diperiksa backend)', () => {
		expect(validateLogin({ ...valid, password: 'abc' })).toEqual({});
	});
});

