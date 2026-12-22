<script lang="ts" module>
	import type { Sentiment } from '#lib/sentiment.js';

	// Warna sentimen selalu disertai simbol dan kata.
	export const SENTIMENT_LABEL: Record<Sentiment, { symbol: string; text: string }> = {
		pos: { symbol: '▲', text: 'Positif' },
		neu: { symbol: '●', text: 'Netral' },
		neg: { symbol: '▼', text: 'Negatif' },
		nodata: { symbol: '▨', text: 'Data kurang' }
	};
</script>

<script lang="ts">
	let { kind }: { kind: Sentiment } = $props();
	const styles: Record<Sentiment, string> = {
		pos: 'bg-pos-tint text-ink',
		neu: 'border border-border-strong text-ink',
		neg: 'bg-neg-tint text-ink',
		nodata: 'border border-border text-ink'
	};
	const symbolColor: Record<Sentiment, string> = {
		pos: 'text-pos',
		neu: 'text-ink-muted',
		neg: 'text-neg',
		nodata: 'text-ink-muted'
	};
</script>

<span
	class="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] leading-4 font-semibold {styles[
		kind
	]}"
>
	<span class={symbolColor[kind]} aria-hidden="true">{SENTIMENT_LABEL[kind].symbol}</span>
	{SENTIMENT_LABEL[kind].text}
</span>
