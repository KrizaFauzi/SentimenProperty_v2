<script lang="ts">
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import type { Sentiment } from '#lib/sentiment.js';
	import type { Snippet } from 'svelte';

	// Pil kecil sentimen: simbol + isi (skor, kata, atau keterangan). Warna selalu disertai simbol.
	let {
		kind,
		class: cls = '',
		children
	}: { kind: Sentiment; class?: string; children: Snippet } = $props();

	const styles: Record<Sentiment, string> = {
		pos: 'border-transparent bg-pos-tint text-pos-ink',
		neu: 'border-border-strong text-ink-muted',
		neg: 'border-transparent bg-neg-tint text-neg-ink',
		nodata: 'border-border-strong text-ink-muted'
	};
</script>

<span
	class="inline-flex items-center justify-center gap-1 rounded-full border px-2 text-xs leading-[18px] font-semibold whitespace-nowrap {styles[
		kind
	]} {cls}"
>
	{#if kind !== 'nodata'}<span aria-hidden="true" class="text-[10px]"
			>{SENTIMENT_LABEL[kind].symbol}</span
		>{/if}
	<span class="sr-only">{SENTIMENT_LABEL[kind].text}</span>
	{@render children()}
</span>
