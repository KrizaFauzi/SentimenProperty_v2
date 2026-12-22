<script lang="ts">
	import { formatNumber, total } from '#lib/sentiment.js';
	import CardEmpty from './CardEmpty.svelte';
	import CompositionBar from './CompositionBar.svelte';
	import { ASPECT_NOTE } from '#lib/features/region-map/region-map.js';
	import { aspectsReady } from './dashboard';
	import type { Aspect } from './sample-data';

	// `texts` = teks yang menyebut minimal satu aspek; jumlah per aspek bisa lebih besar.
	let { aspects, texts }: { aspects: Aspect[]; texts: number } = $props();
</script>

<section class="rounded-xl border border-border bg-surface p-4" aria-labelledby="aspect-title">
	<h2 id="aspect-title" class="text-base leading-6 font-bold">Sentimen per aspek</h2>
	<p class="text-xs leading-[18px] text-ink-muted">
		Semua daerah{aspectsReady(aspects)
			? ` · ${formatNumber(texts)} teks menyebut aspek. ${ASPECT_NOTE} Satu teks bisa masuk beberapa aspek.`
			: ''}
	</p>

	{#if !aspectsReady(aspects)}
		<CardEmpty shape="aspects" class="mt-2" />
	{:else}
	<ul class="mt-4">
		{#each aspects as a (a.name)}
			<li class="border-b border-border py-3 first:pt-2">
				<div class="mb-2 flex items-baseline justify-between gap-3">
					<h3 class="text-sm leading-[22px] font-semibold">{a.name}</h3>
					<span class="font-mono text-xs leading-[18px] text-ink">{formatNumber(total(a.counts))} teks</span>
				</div>
				<CompositionBar counts={a.counts} />
			</li>
		{/each}
	</ul>
	{/if}
</section>
