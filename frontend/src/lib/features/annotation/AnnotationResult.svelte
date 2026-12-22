<script lang="ts">
	import { links } from '#lib/links.js';
	import { formatNumber } from '#lib/sentiment.js';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import CompositionBar from '#lib/features/dashboard/CompositionBar.svelte';
	import ScoreBadge from '#lib/features/dashboard/ScoreBadge.svelte';
	import { formatDate } from '#lib/features/models/models.js';
	import type { RunSummary } from './annotation';

	// Kartu "Hasil anotasi": ringkasan hasil terpilih, tautan ke Training, dan riwayat hasil dataset ini. Hasil
	// anotasi hanya bahan Training; hasil mana yang dipakai dipilih di sana. State milik halaman.
	let {
		runs,
		run,
		onselect,
		onretry
	}: {
		/** Hasil dataset terpilih, terbaru dulu. */
		runs: RunSummary[];
		run?: RunSummary;
		onselect: (id: string) => void;
		/** Jalankan ulang hasil gagal; tanpa ini tombol Coba lagi tidak tampil. */
		onretry?: () => void;
	} = $props();

	/** Nama model tanpa pemilik repo, untuk tombol riwayat yang sempit. */
	const shortOf = (repo: string) => repo.split('/').pop() ?? repo;
	const labelled = (r: RunSummary) => r.counts.pos + r.counts.neu + r.counts.neg;
</script>

<section class="flex flex-col rounded-xl border border-border bg-surface p-4" aria-labelledby="result-title">
	<h2 id="result-title" class="text-base leading-6 font-bold">Hasil anotasi</h2>

	{#if !run}
		<p class="mt-1 text-xs leading-[18px] text-ink-muted">Pratinjau label sebelum dipakai untuk training</p>
		<div class="mt-4 flex flex-1 items-center justify-center rounded-lg border border-dashed border-border-strong p-6">
			<p class="text-center text-sm leading-[22px] text-ink-muted">
				Belum ada hasil anotasi untuk dataset ini. Pilih model lalu jalankan anotasi.
			</p>
		</div>
	{:else}
		<p class="mt-1 text-xs leading-[18px] break-all text-ink-muted">
			#{run.number} · <span class="font-mono">{run.repo}</span> · {formatDate(run.created)}
		</p>
		{#if run.status === 'running'}
			<p class="mt-4 text-sm leading-[22px] font-semibold">Sedang dianotasi…</p>
			<p class="mt-1 text-xs leading-[18px] font-medium text-ink-muted">
				Hasil muncul di sini setelah selesai. Halaman boleh ditutup; anotasi tetap berjalan.
			</p>
		{:else if run.status === 'failed'}
			<p class="mt-4 text-sm leading-[22px] font-semibold">Gagal</p>
			<p class="mt-1 text-xs leading-[18px] font-medium text-ink-muted">{run.error}</p>
			{#if onretry}
				<div class="mt-4"><Button variant="primary" onclick={onretry}>Coba lagi</Button></div>
			{/if}
		{:else}
			<p class="mt-4 text-sm leading-[22px] font-semibold">{formatNumber(labelled(run))} teks berlabel</p>
			<CompositionBar counts={run.counts} legend={false} class="mt-3" />
			<ul class="mt-3 flex flex-wrap gap-2" aria-label="Jumlah teks per sentimen">
				<li><ScoreBadge kind="neg" class="h-6">{formatNumber(run.counts.neg)}</ScoreBadge></li>
				<li><ScoreBadge kind="neu" class="h-6">{formatNumber(run.counts.neu)}</ScoreBadge></li>
				<li><ScoreBadge kind="pos" class="h-6">{formatNumber(run.counts.pos)}</ScoreBadge></li>
			</ul>
			{#if run.skipped > 0}
				<p class="mt-2 text-xs leading-[18px] font-medium text-ink-muted">
					{formatNumber(run.skipped)} teks diabaikan (tanpa sentimen).
				</p>
			{/if}

			<p class="mt-4 text-xs leading-[18px] font-medium text-ink-muted">
				Label ini menjadi bahan melatih model. Ringkasan dan Peta Daerah memakai tebakan model yang diaktifkan.
			</p>
			<a
				href={links.training}
				class="mt-3 inline-flex h-11 items-center justify-center gap-2 self-start rounded-lg border border-brand bg-brand px-4 text-sm leading-[22px] font-semibold text-on-brand transition-colors hover:border-brand-hover hover:bg-brand-hover"
			>
				<Icon name="arrow-right" />
				Ke Training
			</a>
		{/if}

		<h3 class="mt-6 text-xs leading-[18px] font-semibold text-ink-muted">Riwayat dataset ini</h3>
		<div class="mt-2 flex flex-wrap gap-2" role="group" aria-label="Pilih hasil anotasi">
			{#each runs as r (r.id)}
				<Button pressed={r.id === run.id} onclick={() => onselect(r.id)} class="max-w-full">
					<span class="min-w-0 truncate">#{r.number} · {shortOf(r.repo)}</span>
					{#if r.status === 'running'}<span class="shrink-0">· berjalan</span>
					{:else if r.status === 'failed'}<span class="shrink-0">· gagal</span>{/if}
				</Button>
			{/each}
		</div>
	{/if}
</section>
