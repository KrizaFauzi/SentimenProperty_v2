// Tujuan tombol aksi. Aturan bisnis: sudah login → langsung unggah dataset,
// belum login → halaman daftar. Tujuan yang halamannya belum ada memakai TODO_HREF.
// Isi di satu tempat ini saja.
/** Penanda tujuan yang belum ada halamannya. Cari pemakaiannya saat halaman dibuat. */
export const TODO_HREF = '#';

export const links = {
	signup: '/signup',
	login: '/login',
	/** Kartu Unggah dataset di Model & Dataset (HP: tab Dataset). */
	uploadDataset: '/dashboard/models#unggah',
	/** Kartu Model Hugging Face di Model & Dataset (HP: tab Dataset). */
	hfModels: '/dashboard/models#model-hf',
	forgotPassword: '/forgot-password',
	/** Halaman sandi baru dari tautan email (?token=). */
	resetPassword: '/reset-password',
	/** Mulai masuk/daftar dengan Google (backend mengalihkan ke Google). */
	googleAuth: '/api/auth/google/start',
	dashboard: '/dashboard',
	regionMap: '/dashboard/map',
	annotation: '/dashboard/annotation',
	training: '/dashboard/training',
	models: '/dashboard/models'
} as const;

export const legalLinks = [
	{ label: 'Kebijakan privasi', href: TODO_HREF },
	{ label: 'Syarat penggunaan', href: TODO_HREF }
] as const;
