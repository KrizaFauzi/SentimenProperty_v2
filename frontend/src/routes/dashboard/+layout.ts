// Penjaga dashboard: semua halaman /dashboard/* butuh login. Belum masuk → /login.
import { redirect } from '@sveltejs/kit';
import { getMe } from '#lib/api.js';
import { links } from '#lib/links.js';
import type { LayoutLoad } from './$types';

export const load: LayoutLoad = async () => {
	const user = await getMe();
	if (!user) redirect(307, links.login);
	return { user };
};
