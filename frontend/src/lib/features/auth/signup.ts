// Aturan form daftar (logika murni, ada unit test). Komponen hanya menampilkan hasilnya.

// Sama dengan PasswordMin/PasswordMax backend (internal/auth/validate.go); dihitung per karakter, bukan
// unit UTF-16, agar emoji dihitung satu seperti di Go.
export const PASSWORD_MIN = 8;
export const PASSWORD_MAX = 128;

const charCount = (s: string) => [...s].length;

/** Pesan galat kata sandi baru (daftar, atur ulang), atau '' bila sah. */
export function passwordError(password: string): string {
	if (!password) return 'Isi kata sandi.';
	const n = charCount(password);
	if (n < PASSWORD_MIN) return `Kata sandi minimal ${PASSWORD_MIN} karakter.`;
	if (n > PASSWORD_MAX) return `Kata sandi maksimal ${PASSWORD_MAX} karakter.`;
	return '';
}

/** Jeda tombol "Kirim ulang" setelah email verifikasi dikirim. */
export const RESEND_COOLDOWN_S = 60;

/** Detik tersisa sebelum boleh kirim ulang (sentAt, now dalam milidetik). */
export function resendWait(sentAt: number, now: number): number {
	return Math.max(0, Math.ceil(RESEND_COOLDOWN_S - (now - sentAt) / 1000));
}

export type SignupInput = {
	name: string;
	email: string;
	/** Opsional. */
	company: string;
	password: string;
};

export type SignupField = 'name' | 'email' | 'company' | 'password';
export type SignupErrors = Partial<Record<SignupField, string>>;

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function validateSignup(input: SignupInput): SignupErrors {
	const errors: SignupErrors = {};
	if (!input.name.trim()) errors.name = 'Isi nama lengkap Anda.';
	const email = input.email.trim();
	if (!email) errors.email = 'Isi email Anda.';
	else if (!EMAIL_RE.test(email)) errors.email = 'Format email belum benar, contoh nama@gmail.com.';
	const password = passwordError(input.password);
	if (password) errors.password = password;
	return errors;
}

const SIGNUP_FIELDS: SignupField[] = ['name', 'email', 'company', 'password'];

/**
 * Galat per kolom dari server (`ApiError.fields`) yang masih berlaku: hanya kolom yang nilainya belum
 * diubah sejak dikirim (`sent`) yang tetap ditandai.
 */
export function liveServerErrors(
	fields: Record<string, string> | undefined,
	sent: SignupInput,
	now: SignupInput
): SignupErrors {
	const errors: SignupErrors = {};
	if (!fields) return errors;
	for (const f of SIGNUP_FIELDS) {
		if (Object.hasOwn(fields, f) && sent[f] === now[f]) errors[f] = fields[f];
	}
	return errors;
}

export type StrengthLevel = 0 | 1 | 2 | 3;
export const STRENGTH_LABEL: Record<StrengthLevel, string> = {
	0: 'belum diisi',
	1: 'lemah',
	2: 'sedang',
	3: 'kuat'
};

/**
 * 0 = kosong. Di bawah minimal panjang selalu lemah. Selebihnya dihitung dari
 * huruf besar + kecil, angka, dan simbol: satu jenis = lemah, dua = sedang, tiga = kuat.
 */
export function passwordStrength(password: string): StrengthLevel {
	if (!password) return 0;
	if (charCount(password) < PASSWORD_MIN) return 1;
	const kinds = [
		/[a-z]/.test(password) && /[A-Z]/.test(password),
		/\d/.test(password),
		/[^A-Za-z0-9]/.test(password)
	].filter(Boolean).length;
	return kinds >= 3 ? 3 : kinds === 2 ? 2 : 1;
}
