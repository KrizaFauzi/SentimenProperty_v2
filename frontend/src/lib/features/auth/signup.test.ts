import { describe, expect, it } from 'vitest';
import { liveServerErrors, passwordStrength, resendWait, validateSignup } from './signup';

const valid = { name: 'Rina Wijaya', email: 'rina@gmail.com', company: '', password: 'Rahasia123!' };

describe('validateSignup', () => {
	it('lolos tanpa perusahaan (opsional)', () => {
		expect(validateSignup(valid)).toEqual({});
	});

	it('nama, email, kata sandi wajib', () => {
		const e = validateSignup({ name: '  ', email: '', company: '', password: '' });
		expect(Object.keys(e).sort()).toEqual(['email', 'name', 'password']);
	});

	it('format email dan panjang kata sandi', () => {
		const e = validateSignup({ ...valid, email: 'rina@gmail', password: 'pendek' });
		expect(e.email).toMatch(/Format email/);
		expect(e.password).toMatch(/minimal 8/);
	});

	it('email boleh ada spasi di tepi', () => {
		expect(validateSignup({ ...valid, email: ' rina@gmail.com ' })).toEqual({});
	});

	it('panjang sandi dihitung per karakter, sama dengan backend', () => {
		expect(validateSignup({ ...valid, password: '😀'.repeat(7) }).password).toBe('Kata sandi minimal 8 karakter.');
		expect(validateSignup({ ...valid, password: '😀'.repeat(8) })).toEqual({});
		expect(validateSignup({ ...valid, password: '😀'.repeat(128) })).toEqual({});
		expect(validateSignup({ ...valid, password: '😀'.repeat(129) }).password).toBe(
			'Kata sandi maksimal 128 karakter.'
		);
	});
});

describe('liveServerErrors', () => {
	const sent = { ...valid, company: 'X'.repeat(101) };
	const fields = { company: 'Nama perusahaan maksimal 100 karakter.', lain: 'abaikan' };

	it('galat server tampil selama kolomnya belum diubah', () => {
		expect(liveServerErrors(fields, sent, sent)).toEqual({ company: fields.company });
	});

	it('galat hilang setelah kolomnya diubah; kunci asing dan undefined diabaikan', () => {
		expect(liveServerErrors(fields, sent, { ...sent, company: 'PT A' })).toEqual({});
		expect(liveServerErrors(undefined, sent, sent)).toEqual({});
	});
});

describe('resendWait', () => {
	it('detik tersisa dari jeda 60 detik, tidak negatif', () => {
		expect(resendWait(0, 0)).toBe(60);
		expect(resendWait(0, 59_000)).toBe(1);
		expect(resendWait(0, 59_500)).toBe(1);
		expect(resendWait(0, 60_000)).toBe(0);
		expect(resendWait(0, 61_000)).toBe(0);
	});
});

describe('passwordStrength', () => {
	it('kosong = 0, pendek selalu lemah', () => {
		expect(passwordStrength('')).toBe(0);
		expect(passwordStrength('Ab1!')).toBe(1);
	});

	it('dihitung dari jenis karakter', () => {
		expect(passwordStrength('abcdefgh')).toBe(1);
		expect(passwordStrength('abcdefg1')).toBe(1);
		expect(passwordStrength('Abcdefg1')).toBe(2);
		expect(passwordStrength('abcdef1!')).toBe(2);
		expect(passwordStrength('Abcdef1!')).toBe(3);
	});
});
