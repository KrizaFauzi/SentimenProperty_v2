// Posisi alur untuk Ringkasan dan Peta Daerah: dimuat sekali, lalu ditanyakan lagi selama ada tebakan yang berjalan.
// `onchange` dipanggil saat isi dashboard sudah berbeda (model berganti / dataset selesai ditebak). Dipanggil saat
// komponen dibuat (memakai onDestroy).
import { onDestroy } from 'svelte';
import { getPipeline, type Pipeline } from '#lib/api.js';
import { createPoller } from '#lib/features/models/poller.js';
import { inProgress, sameData } from './pipeline';

const POLL_MS = 3000;

export function watchPipeline(sample: boolean, onchange: () => void) {
	let value = $state.raw<Pipeline | null>(null);
	let settled = $state(sample);

	const poller = createPoller({
		fetch: getPipeline,
		apply: (next) => {
			const changed = settled && !sameData(value, next);
			value = next;
			settled = true;
			if (changed) onchange();
		},
		fail: (err) => {
			console.error('Posisi alur gagal dimuat', err);
			settled = true;
		},
		shouldPoll: () => inProgress(value),
		interval: POLL_MS
	});
	onDestroy(() => poller.stop());
	if (!sample) void poller.load();

	return {
		/** `null` = belum/gagal dimuat, atau data contoh. */
		get value() {
			return value;
		},
		/** Sudah dicoba dimuat (berhasil atau gagal). */
		get settled() {
			return settled;
		}
	};
}
