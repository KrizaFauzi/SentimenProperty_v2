// Pesan halaman akun (logika murni, ada unit test): pemberitahuan di /login dari query, dan teks galat API.
import { ApiError } from '#lib/api.js';

// /login?error=… (dari alur Google atau tautan verifikasi).
const ERROR_NOTICES: Record<string, string> = {
	google: 'Masuk dengan Google gagal. Silakan coba lagi.',
	google_unconfigured: 'Masuk dengan Google belum diatur di server.',
	verify_invalid: 'Tautan verifikasi sudah tidak berlaku. Masuk untuk meminta tautan baru.'
};

// /login?notice=…
const INFO_NOTICES: Record<string, string> = {
	verified: 'Email sudah terverifikasi. Silakan masuk.'
};

const pick = (table: Record<string, string>, key: string | null) =>
	key && Object.hasOwn(table, key) ? table[key] : '';

export function loginNotice(error: string | null, notice: string | null): string {
	return pick(ERROR_NOTICES, error) || pick(INFO_NOTICES, notice);
}

const API_ERRORS: Record<string, string> = {
	invalid_credentials: 'Email atau kata sandi salah.',
	email_unverified: 'Email belum diverifikasi. Cek kotak masuk Anda atau kirim ulang tautannya.',
	too_many_attempts: 'Terlalu banyak percobaan. Coba lagi dalam 15 menit.',
	too_many_requests: 'Terlalu banyak permintaan email. Coba lagi dalam 1 jam.',
	email_unconfigured: 'Pengiriman email belum diatur di server.',
	invalid_token: 'Tautan sudah tidak berlaku. Minta tautan baru.'
};

export function authErrorMessage(err: unknown): string {
	return (
		(err instanceof ApiError && pick(API_ERRORS, err.code)) || 'Tidak dapat terhubung ke server. Coba lagi.'
	);
}
