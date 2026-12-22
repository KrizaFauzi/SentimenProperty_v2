// Alur menuju dashboard: unggah → anotasi → training → model aktif. Logika murni untuk arahan saat Ringkasan / Peta
// Daerah kosong (`nextStep`) dan sumber label saat terisi (`sourceText`, `pendingText`).
// Aturan: prompt/complex-problem/LABEL_DARI_MODEL_AKTIF.md.
import type { Pipeline } from '#lib/api.js';
import { metricsOf } from '#lib/features/models/models.js';
import { formatMetric } from '#lib/features/training/training.js';
import { links } from '#lib/links.js';
import type { IconName } from '#lib/ui/Icon.svelte';

export type PipelineStep = {
	icon: IconName;
	title: string;
	text: string;
	href: string;
	action: string;
	actionIcon: IconName;
};

const UPLOAD: PipelineStep = {
	icon: 'database',
	title: 'Belum ada data untuk ditampilkan',
	text: 'Mulai dengan mengunggah CSV teks warga. Setelah itu: anotasi, latih model, lalu aktifkan modelnya.',
	href: links.uploadDataset,
	action: 'Unggah dataset',
	actionIcon: 'upload'
};

const toModels = { href: links.models, action: 'Ke Model & Dataset', actionIcon: 'arrow-right' } as const;

/** Langkah berikutnya saat dashboard kosong. Posisi tidak diketahui (gagal dimuat) → arahan unggah. */
export function nextStep(p: Pipeline | null): PipelineStep {
	if (!p || p.datasets === 0) return UPLOAD;
	if (p.active) {
		const v = `v${p.active.version}`;
		if (p.pending > 0)
			return {
				icon: 'chart',
				title: `Model ${v} sedang menebak sentimen`,
				text: 'Hasilnya muncul di sini setelah selesai. Halaman ini boleh ditutup.',
				...toModels
			};
		if (p.failed > 0)
			return {
				icon: 'database',
				title: 'Dataset gagal ditebak',
				text: `Model ${v} tidak bisa menebak dataset Anda. Lihat penyebabnya dan coba lagi di Model & Dataset.`,
				...toModels
			};
		return {
			icon: 'database',
			title: 'Tidak ada teks untuk ditampilkan',
			text: `Model ${v} aktif, tetapi tidak ada teks yang bisa ditampilkan. Muat ulang halaman, atau periksa kolom tanggal dataset Anda.`,
			...toModels
		};
	}
	if (p.activating_version !== null)
		return {
			icon: 'chart',
			title: `Model v${p.activating_version} sedang menebak sentimen`,
			text: 'Setelah semua dataset selesai, modelnya aktif dan hasilnya muncul di sini. Halaman ini boleh ditutup.',
			...toModels
		};
	if (p.models > 0)
		return {
			icon: 'sliders',
			title: 'Belum ada model aktif',
			text: 'Anda sudah punya model terlatih. Aktifkan salah satunya agar sentimen dataset Anda tampil di sini.',
			...toModels
		};
	if (p.annotations > 0)
		return {
			icon: 'sliders',
			title: 'Belum ada model terlatih',
			text: 'Dataset Anda sudah dianotasi. Latih model dari hasilnya, lalu aktifkan di Model & Dataset.',
			href: links.training,
			action: 'Ke Training',
			actionIcon: 'arrow-right'
		};
	return {
		icon: 'tag',
		title: 'Dataset belum dianotasi',
		text: 'Beri label sentimen dengan model Hugging Face. Hasilnya dipakai untuk melatih model Anda sendiri.',
		href: links.annotation,
		action: 'Ke Anotasi',
		actionIcon: 'arrow-right'
	};
}

/** "Ditebak model v1 · F1 makro 0,72"; '' bila tidak diketahui. */
export function sourceText(p: Pipeline | null): string {
	if (!p?.active) return '';
	return `Ditebak model v${p.active.version} · F1 makro ${formatMetric(metricsOf(p.active.confusion).f1)}`;
}

/** Dataset yang belum ikut terhitung dan model yang sedang menggantikan; '' bila semuanya lengkap. */
export function pendingText(p: Pipeline | null): string {
	if (!p?.active) return '';
	const out: string[] = [];
	if (p.pending > 0) out.push(`${p.pending} dataset sedang ditebak dan belum ikut terhitung.`);
	if (p.failed > 0) out.push(`${p.failed} dataset gagal ditebak dan tidak ikut terhitung.`);
	if (p.activating_version !== null)
		out.push(`Model v${p.activating_version} sedang disiapkan; angka di sini masih dari v${p.active.version}.`);
	return out.join(' ');
}

/** Tebakan masih berjalan: posisinya perlu ditanyakan lagi. */
export const inProgress = (p: Pipeline | null): boolean =>
	p !== null && (p.activating_version !== null || (p.active !== null && p.pending > 0));

/** Isi dashboard berubah bila model aktif berganti atau jumlah dataset yang selesai ditebak berubah. */
export function sameData(a: Pipeline | null, b: Pipeline | null): boolean {
	const key = (p: Pipeline | null) => (p?.active ? `${p.active.version}:${p.datasets - p.pending - p.failed}` : '');
	return key(a) === key(b);
}
