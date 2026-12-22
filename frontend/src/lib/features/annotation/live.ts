// Penerjemah data API anotasi ke tampilan kartu (mode sungguhan halaman Anotasi).
import type { AnnotationRunJSON, AnnotationTextJSON } from '#lib/api.js';
import { formatNumber } from '#lib/sentiment.js';
import { formatDate } from '#lib/features/models/models.js';
import type { ListItem, RunSummary } from './annotation';

/** "daerah · sumber · tanggal"; bagian kosong dilewati. Tanggal lengkap dengan tahun (ulasan lintas tahun). */
export function metaLine(daerah: string, sumber: string, tanggal: string | null): string {
	return [daerah.trim(), sumber.trim(), tanggal ? formatDate(tanggal) : '']
		.filter((p) => p !== '')
		.join(' · ');
}

export function summaryFromApi(r: AnnotationRunJSON): RunSummary {
	return {
		id: r.id,
		number: r.number,
		created: r.created_at.slice(0, 10),
		repo: r.model_repo,
		counts: { ...r.counts },
		skipped: r.skipped,
		status: r.status,
		error: r.error
	};
}

export function itemFromApi(t: AnnotationTextJSON): ListItem {
	return {
		key: String(t.row_no),
		meta: metaLine(t.daerah, t.sumber, t.tanggal),
		text: t.teks,
		kind: t.kind,
		score: t.score
	};
}

const PROGRESS = /^(\d+)\/(\d+)$/;

/** Teks status kartu "Dataset dan model" untuk hasil terbaru. */
export function liveStatusText(r: AnnotationRunJSON | undefined): string {
	if (!r) return 'Siap dijalankan.';
	if (r.status === 'failed') return `Gagal: ${r.error}`;
	if (r.status === 'done') return `Selesai. Hasil #${r.number} ditambahkan ke riwayat.`;
	if (!r.message) return 'Mengantre…';
	const m = PROGRESS.exec(r.message);
	if (m)
		return `Berjalan · ${r.progress}% · ${formatNumber(Number(m[1]))}/${formatNumber(Number(m[2]))} teks`;
	return `Berjalan · ${r.message}`;
}
