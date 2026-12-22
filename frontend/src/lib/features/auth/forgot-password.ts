// Aturan form lupa kata sandi (logika murni, ada unit test). Komponen hanya menampilkan hasilnya.

export type ForgotPasswordInput = {
	email: string;
};

export type ForgotPasswordField = 'email';
export type ForgotPasswordErrors = Partial<Record<ForgotPasswordField, string>>;

// Sama dengan aturan email di signup.ts dan login.ts.
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function validateForgotPassword(input: ForgotPasswordInput): ForgotPasswordErrors {
	const errors: ForgotPasswordErrors = {};
	const email = input.email.trim();
	if (!email) errors.email = 'Isi email akun Anda.';
	else if (!EMAIL_RE.test(email)) errors.email = 'Format email belum benar, contoh nama@gmail.com.';
	return errors;
}
