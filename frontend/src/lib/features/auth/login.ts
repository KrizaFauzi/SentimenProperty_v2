// Aturan form masuk (logika murni, ada unit test). Komponen hanya menampilkan hasilnya.
// Berbeda dari daftar: panjang minimal kata sandi tidak diperiksa, karena aturan
// kekuatannya milik backend saat akun dibuat. Cukup pastikan terisi.

export type LoginInput = {
	email: string;
	password: string;
};

export type LoginField = 'email' | 'password';
export type LoginErrors = Partial<Record<LoginField, string>>;

// Sama dengan aturan email di signup.ts.
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function validateLogin(input: LoginInput): LoginErrors {
	const errors: LoginErrors = {};
	const email = input.email.trim();
	if (!email) errors.email = 'Isi email Anda.';
	else if (!EMAIL_RE.test(email)) errors.email = 'Format email belum benar, contoh nama@gmail.com.';
	if (!input.password) errors.password = 'Isi kata sandi Anda.';
	return errors;
}
