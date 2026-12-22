<script lang="ts">
	import { total, type Counts } from '#lib/sentiment.js';
	import CardEmpty from './CardEmpty.svelte';
	import { trendReady } from './dashboard';

	// Tren 6 batang (panjang batang mengikuti periode; judul dari `trendTitle`): batang bertumpuk
	// (positif di atas, netral, negatif di bawah), angka negatif di atas batang, lalu kalimat ringkasan.
	let {
		periods,
		insight,
		title = 'Tren per 5 hari'
	}: { periods: { label: string; counts: Counts }[]; insight: string; title?: string } = $props();

	const ready = $derived(trendReady(periods));
	const max = $derived(Math.max(1, ...periods.map((p) => total(p.counts))));
</script>

<section class="flex flex-col rounded-xl border border-border bg-surface p-4" aria-labelledby="trend-title">
	<h2 id="trend-title" class="text-base leading-6 font-bold">{title}</h2>
	<p class="text-xs leading-[18px] text-ink-muted">Semua daerah · jumlah teks</p>

	{#if !ready}
		<CardEmpty shape="bars" class="flex-1" />
	{:else}
	<ol class="mt-6 grid flex-1 grid-cols-[repeat(auto-fit,minmax(0,1fr))] gap-3">
		{#each periods as p (p.label)}
			{@const t = total(p.counts)}
			<li class="flex min-h-48 flex-col items-stretch">
				<div class="flex flex-1 flex-col justify-end">
					<p class="text-center font-mono text-[11px] leading-4 font-semibold text-neg-ink">
						<span aria-hidden="true">▼</span>{p.counts.neg}
					</p>
					<div
						role="img"
						aria-label="{p.label}: {p.counts.pos} positif, {p.counts.neu} netral, {p.counts.neg} negatif"
						class="mt-1 flex flex-col overflow-hidden rounded-[4px] border border-border-strong"
						style:height="{(t / max) * 160}px"
					>
						<span class="bg-pos" style:flex-grow={p.counts.pos}></span>
						<span class="bg-neu" style:flex-grow={p.counts.neu}></span>
						<span class="bg-neg" style:flex-grow={p.counts.neg}></span>
					</div>
				</div>
				<p class="mt-2 min-h-[28px] text-center text-[11px] leading-[14px] text-balance nav:min-h-0 text-ink-muted nav:text-xs nav:leading-[18px]">{p.label}</p>
			</li>
		{/each}
	</ol>

	{#if insight}
		<p class="mt-4 rounded-lg bg-neg-tint px-3 py-2 text-sm leading-[22px] font-medium text-neg-ink">
			{insight}
		</p>
	{/if}
	{/if}
</section>
