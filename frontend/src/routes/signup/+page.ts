import { redirect } from '@sveltejs/kit';
import { signedInRedirect } from '#lib/features/auth/guard.js';
import type { PageLoad } from './$types';

// Sudah masuk → langsung ke dashboard.
export const load: PageLoad = async () => {
	const to = await signedInRedirect();
	if (to) redirect(307, to);
};
