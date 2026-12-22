// Halaman akun (/login, /signup) tidak untuk pengguna yang sudah masuk: arahkan ke dashboard.
import { getMe } from '#lib/api.js';
import { links } from '#lib/links.js';

/** Tujuan pengalihan bila sudah masuk; `null` bila belum masuk atau backend gagal (halaman tetap tampil). */
export async function signedInRedirect(): Promise<string | null> {
	try {
		return (await getMe()) ? links.dashboard : null;
	} catch {
		return null;
	}
}
