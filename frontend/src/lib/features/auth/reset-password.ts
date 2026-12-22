// Aturan form atur ulang kata sandi (logika murni, ada unit test). Komponen hanya menampilkan hasilnya.
import { passwordError } from './signup.js';

export type ResetPasswordInput = {
	password: string;
};

export type ResetPasswordErrors = Partial<Record<'password', string>>;

export function validateResetPassword(input: ResetPasswordInput): ResetPasswordErrors {
	const message = passwordError(input.password);
	return message ? { password: message } : {};
}
