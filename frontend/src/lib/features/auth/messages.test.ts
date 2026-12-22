import { describe, expect, it } from 'vitest';
import { ApiError } from '#lib/api.js';
import { authErrorMessage, loginNotice } from './messages';

describe('loginNotice', () => {
	it('pesan untuk masuk Google', () => {
		expect(loginNotice('google', null)).toBe('Masuk dengan Google gagal. Silakan coba lagi.');
		expect(loginNotice('google_unconfigured', null)).toBe('Masuk dengan Google belum diatur di server.');
	});

	it('pesan tautan verifikasi', () => {
		expect(loginNotice('verify_invalid', null)).toBe(
			'Tautan verifikasi sudah tidak berlaku. Masuk untuk meminta tautan baru.'
		);
		expect(loginNotice(null, 'verified')).toBe('Email sudah terverifikasi. Silakan masuk.');
	});

	it('kosong tanpa kode, kode tak dikenal, atau properti bawaan Object', () => {
		expect(loginNotice(null, null)).toBe('');
		expect(loginNotice('lain', 'lain')).toBe('');
		expect(loginNotice('constructor', 'toString')).toBe('');
	});
});

describe('authErrorMessage', () => {
	const err = (code: string) => new ApiError(400, code, 'x');

	it.each([
		['invalid_credentials', 'Email atau kata sandi salah.'],
		['email_unverified', 'Email belum diverifikasi. Cek kotak masuk Anda atau kirim ulang tautannya.'],
		['too_many_attempts', 'Terlalu banyak percobaan. Coba lagi dalam 15 menit.'],
		['too_many_requests', 'Terlalu banyak permintaan email. Coba lagi dalam 1 jam.'],
		['email_unconfigured', 'Pengiriman email belum diatur di server.'],
		['invalid_token', 'Tautan sudah tidak berlaku. Minta tautan baru.']
	])('%s', (code, text) => {
		expect(authErrorMessage(err(code))).toBe(text);
	});

	it('galat lain atau bukan ApiError → pesan umum', () => {
		expect(authErrorMessage(err('constructor'))).toBe('Tidak dapat terhubung ke server. Coba lagi.');
		expect(authErrorMessage(new TypeError('fetch failed'))).toBe('Tidak dapat terhubung ke server. Coba lagi.');
	});
});
