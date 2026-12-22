<script lang="ts">
	import { MIN_TEXTS, formatNumber, formatScore } from '#lib/sentiment.js';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import CompositionBar from '#lib/features/dashboard/CompositionBar.svelte';
	import ScoreBadge from '#lib/features/dashboard/ScoreBadge.svelte';
	import { formatShortDate } from '#lib/features/dashboard/dashboard.js';
	import CardEmpty from '#lib/features/dashboard/CardEmpty.svelte';
	import type { MapText } from './data';
	import { ASPECT_NOTE, type Scored } from './region-map';

	// Panel rincian: seluruh area (tanpa pilihan) atau daerah terpilih, untuk aspek & periode aktif.
	let {
		name,
		aspect,
		stats,
		texts,
		regionNames
	}: {
		name: string;
		/** Aspek aktif; undefined = semua aspek. */
		aspect?: string;
		stats: Scored;
		/** Contoh teks yang sudah disaring; panel menampilkan 3 teratas. */
		texts: MapText[];
		regionNames: Record<string, string>;
	} = $props();

	const shown = $derived(texts.slice(0, 3));
	const chips = $derived([
		{ kind: 'neg', n: stats.counts.neg },
		{ kind: 'neu', n: stats.counts.neu },
		{ kind: 'pos', n: stats.counts.pos }
	] as const);
</script>

<section class="rounded-xl border border-border bg-surface p-4" aria-labelledby="detail-title" aria-live="polite">
	<p class="text-xs leading-[18px] font-semibold text-ink-muted">
		Rincian{aspect ? ` · ${aspect}` : ''}
	</p>
	<h2 id="detail-title" class="mt-1 text-[26px] leading-[30px] font-bold tracking-[-0.02em]">{name}</h2>

	{#if stats.total === 0 && texts.length === 0}
		<!-- Kosong sama sekali: kartu tetap di tempat, isinya kerangka pucat (SYSTEM DESIGN.md §6). -->
		<CardEmpty shape="texts" class="mt-2" />
	{:else}
	{#if stats.total === 0}
		<p class="mt-3 text-sm leading-[22px] text-ink-muted">Belum ada teks untuk pilihan ini.</p>
	{:else}
		<ScoreBadge kind={stats.kind} class="mt-3 h-6">
			{stats.kind === 'nodata' ? 'Data kurang' : `Perkiraan ${SENTIMENT_LABEL[stats.kind].text.toLowerCase()}`}
		</ScoreBadge>
		<p class="mt-3 font-mono text-[28px] leading-[34px] font-semibold tracking-[-0.02em]">
			{formatScore(stats.score)}
		</p>
		<p class="text-xs leading-[18px] text-ink-muted">
			Perkiraan skor dari {formatNumber(stats.total)} teks{stats.kind === 'nodata'
				? `; di bawah ${MIN_TEXTS} teks, belum bisa dipercaya`
				: ''}{aspect ? `. ${ASPECT_NOTE}` : ''}
		</p>
		<CompositionBar counts={stats.counts} legend={false} class="mt-4" />
		<ul class="mt-3 flex flex-wrap gap-2" aria-label="Jumlah teks per sentimen">
			{#each chips as c (c.kind)}
				<li>
					<ScoreBadge kind={c.kind} class="h-6 font-mono">{formatNumber(c.n)}</ScoreBadge>
				</li>
			{/each}
		</ul>
	{/if}

	<h3 class="mt-5 text-xs leading-[18px] font-semibold text-ink-muted">Contoh teks</h3>
	<ul class="mt-1">
		{#each shown as t (t.id)}
			<li class="border-b border-border py-3">
				<p class="text-sm leading-[22px]">{t.text}</p>
				<div class="mt-2 flex items-center justify-between gap-3">
					<p class="text-xs leading-[18px] text-ink-muted">
						{regionNames[t.regionId]} · {formatShortDate(t.date)}
					</p>
					<ScoreBadge kind={t.kind} class="h-6">{SENTIMENT_LABEL[t.kind].text}</ScoreBadge>
				</div>
			</li>
		{:else}
			<li class="py-3 text-sm leading-[22px] text-ink-muted">Belum ada contoh teks untuk pilihan ini.</li>
		{/each}
	</ul>
	{/if}
</section>
