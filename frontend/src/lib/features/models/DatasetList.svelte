<script lang="ts">
	import { onMount } from 'svelte';
	import { links } from '#lib/links.js';
	import { formatNumber } from '#lib/sentiment.js';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import CompositionBar from '#lib/features/dashboard/CompositionBar.svelte';
	import ScoreBadge from '#lib/features/dashboard/ScoreBadge.svelte';
	import { createConfirm } from './confirm';
	import { datasetErrorMessage } from './datasets';
	import { formatBytes } from './hf';
	import { deleteWarning, formatDate, type DatasetItem, type ModelVersion } from './models';

	// Isi kartu Dataset: nama file, jumlah baris, ukuran, tanggal unggah, komposisi label tebakan model aktif, kolom
	// daerah, dan tombol Hapus (dua langkah, menyebut model yang ikut terhapus).
	let {
		datasets,
		models,
		activeVersion,
		onremove,
		onrepredict
	}: {
		/** Ulangi tebakan yang gagal; tanpa ini tombolnya tidak tampil. */
		onrepredict?: () => void;
		datasets: DatasetItem[];
		models: ModelVersion[];
		activeVersion?: number;
		/** Menolak (reject) bila gagal. Tanpa ini (mode contoh) tombol Hapus tidak tampil. */
		onremove?: (id: string) => Promise<void>;
	} = $props();

	/** Lama menunggu klik kedua; lebih lama dari kartu Model HF karena ada peringatan yang perlu dibaca. */
	const CONFIRM_MS = 8000;

	/** Dataset yang sedang dihapus (tombolnya nonaktif). */
	let busy = $state<string | null>(null);
	let rowError = $state<{ id: string; text: string } | null>(null);
	let announce = $state('');
	/** Dataset yang tombol Hapus-nya sedang menunggu klik kedua. */
	let armed = $state<string | null>(null);
	const confirmDelete = createConfirm({ timeout: CONFIRM_MS, onChange: (id) => (armed = id) });
	onMount(() => () => confirmDelete.cancel());

	/** Klik pertama hanya meminta konfirmasi; klik kedua dalam CONFIRM_MS baru menghapus. */
	async function press(d: DatasetItem) {
		if (!onremove) return;
		rowError = null;
		if (!confirmDelete.press(d.id)) {
			announce = `${deleteWarning(d.id, models, activeVersion)} Tekan Hapus sekali lagi untuk menghapus ${d.file}.`;
			return;
		}
		busy = d.id;
		try {
			await onremove(d.id);
			announce = `${d.file} dihapus.`;
		} catch (err) {
			rowError = { id: d.id, text: datasetErrorMessage(err, 'Dataset gagal dihapus. Coba lagi.') };
			announce = `${d.file} gagal dihapus. ${rowError.text}`;
		} finally {
			busy = null;
		}
	}
</script>

<p class="sr-only" role="status">{announce}</p>
<ul>
	{#each datasets as d (d.id)}
		{@const labelled = d.counts ? d.counts.neg + d.counts.neu + d.counts.pos : 0}
		<li class="border-t border-border py-4 last:border-b">
			<div class="flex items-start gap-3">
				<div class="min-w-0 flex-1">
					<p class="font-mono text-[13px] leading-5 font-semibold break-all">{d.file}</p>
					<p class="mt-1 text-xs leading-[18px] text-ink-muted">
						{formatNumber(d.rows)} baris{d.sizeBytes === undefined ? '' : ` · ${formatBytes(d.sizeBytes)}`} · diunggah
						{formatDate(d.uploaded)}
					</p>
				</div>
				{#if onremove}
					<!-- Satu tombol yang berganti rupa, supaya fokus keyboard tetap di tempat. -->
					<Button
						variant={armed === d.id ? 'primary' : 'ghost'}
						aria-label={armed === d.id ? `Yakin hapus ${d.file}? Tekan lagi untuk menghapus` : `Hapus ${d.file}`}
						disabled={busy === d.id}
						onclick={() => press(d)}
						onblur={() => armed === d.id && confirmDelete.cancel()}
						onkeydown={(e) => e.key === 'Escape' && armed === d.id && confirmDelete.cancel()}
					>
						{#if armed === d.id}Hapus?{:else}<Icon name="x" />{/if}
					</Button>
				{/if}
			</div>
			{#if armed === d.id}
				<p class="mt-2 text-xs leading-[18px] font-semibold text-neg-ink">
					{deleteWarning(d.id, models, activeVersion)}
				</p>
			{:else if rowError?.id === d.id}
				<p class="mt-2 text-xs leading-[18px] font-semibold text-neg-ink">{rowError.text}</p>
			{/if}

			{#if d.counts && labelled > 0}
				{#if activeVersion !== undefined}
					<p class="mt-3 text-xs leading-[18px] text-ink-muted">Sentimen tebakan model v{activeVersion}</p>
				{/if}
				<CompositionBar counts={d.counts} legend={false} class="mt-3" />
				<ul class="mt-3 flex flex-wrap gap-2" aria-label="Jumlah baris per label">
					<li><ScoreBadge kind="neg" class="h-6">{formatNumber(d.counts.neg)}</ScoreBadge></li>
					<li><ScoreBadge kind="neu" class="h-6">{formatNumber(d.counts.neu)}</ScoreBadge></li>
					<li><ScoreBadge kind="pos" class="h-6">{formatNumber(d.counts.pos)}</ScoreBadge></li>
				</ul>
			{:else if d.labels === 'running'}
				<p class="mt-3 text-sm leading-[22px] text-ink-muted">Sedang ditebak model v{activeVersion}…</p>
			{:else if d.labels === 'failed'}
				<p class="mt-3 text-sm leading-[22px] font-semibold text-neg-ink">Gagal ditebak. {d.labelsError}</p>
				{#if onrepredict}<Button class="mt-2" onclick={onrepredict}>Tebak ulang</Button>{/if}
			{:else if d.labels === 'done'}
				<p class="mt-3 text-sm leading-[22px] text-ink-muted">Tidak ada teks yang bisa ditebak.</p>
			{:else if models.length}
				<p class="mt-3 text-sm leading-[22px] text-ink-muted">Belum ditebak: belum ada model aktif.</p>
			{:else}
				<p class="mt-3 text-sm leading-[22px] text-ink-muted">
					Belum ditebak. Anotasi dataset, lalu latih model pertama.
					<a href={links.annotation} class="font-semibold text-brand-ink underline underline-offset-2">Ke Anotasi</a>
				</p>
			{/if}
			<p class="mt-3 text-xs leading-[18px] font-medium text-ink-muted">
				{#if d.hasRegion}
					<span aria-hidden="true">✓</span> Ada kolom daerah, bisa dipetakan
				{:else}
					<span aria-hidden="true">✕</span> Tanpa kolom daerah, tidak muncul di peta
				{/if}
			</p>
		</li>
	{/each}
</ul>
