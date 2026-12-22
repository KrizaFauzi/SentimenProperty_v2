<script lang="ts">
	import { pct, total, type Counts } from '#lib/sentiment.js';

	// Batang komposisi negatif | netral | positif (SYSTEM DESIGN.md §6), plus persentase
	// bersimbol di bawahnya agar tidak bergantung pada warna saja.
	let {
		counts,
		legend = true,
		class: cls = ''
	}: { counts: Counts; legend?: boolean; class?: string } = $props();

	const t = $derived(total(counts));
	const parts = $derived([
		{ key: 'neg', n: counts.neg, bar: 'bg-neg', text: 'text-neg-ink', symbol: '▼', word: 'negatif' },
		{ key: 'neu', n: counts.neu, bar: 'bg-neu', text: 'text-ink-muted', symbol: '●', word: 'netral' },
		{ key: 'pos', n: counts.pos, bar: 'bg-pos', text: 'text-pos-ink', symbol: '▲', word: 'positif' }
	]);
	const summary = $derived(parts.map((p) => `${pct(p.n, t)} ${p.word}`).join(', '));
</script>

<div class={cls}>
	<div
		role="img"
		aria-label="Komposisi: {summary}"
		class="flex h-2.5 overflow-hidden rounded-full border border-border-strong"
	>
		{#each parts as p (p.key)}
			{#if p.n > 0}
				<span class="{p.bar} h-full" style:width="{(p.n / t) * 100}%"></span>
			{/if}
		{/each}
	</div>
	{#if legend}
		<p class="mt-2 flex gap-3 text-xs leading-[18px] font-semibold" aria-hidden="true">
			{#each parts as p (p.key)}
				<span class={p.text}><span class="text-[10px]">{p.symbol}</span> {pct(p.n, t)}</span>
			{/each}
		</p>
	{/if}
</div>
