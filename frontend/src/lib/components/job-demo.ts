import { ApiError } from '#lib/api.js';

/** Pesan galat demo job (/health_info). Rute job wajib masuk, jadi 401 diberi petunjuk sendiri. */
export function jobErrorMessage(e: unknown): string {
	if (e instanceof ApiError && e.status === 401) return 'Masuk dulu untuk mencoba job.';
	return e instanceof Error ? e.message : String(e);
}
