<script lang="ts">
	import { formatNumber } from '#lib/sentiment.js';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import { CLASSES } from '#lib/features/training/training.js';

	// Matriks konfusi: baris = label asli, kolom = tebakan model; diagonal (tebakan benar) = kotak tebal.
	// `table` = tabel kartu desktop; `grid` = kotak-kotak 44px versi HP.
	let {
		confusion,
		layout = 'table',
		caption
	}: { confusion: number[][]; layout?: 'table' | 'grid'; caption: string } = $props();

	const th = 'bg-surface-sunken px-3 py-2 text-xs leading-[18px] font-semibold text-ink-muted';
	const hit = 'bg-surface-sunken font-semibold shadow-[inset_0_0_0_2px_var(--color-ink)]';
</script>

{#if layout === 'table'}
	<div class="overflow-x-auto">
		<table class="w-full text-sm leading-[22px]">
			<caption class="sr-only">{caption}</caption>
			<thead>
				<tr>
					<th scope="col" class="{th} text-left">Label asli</th>
					{#each CLASSES as c (c)}
						<th scope="col" class="{th} text-right">
							Ditebak <span aria-hidden="true" class="text-[10px]">{SENTIMENT_LABEL[c].symbol}</span>
							{SENTIMENT_LABEL[c].text.toLowerCase()}
						</th>
					{/each}
				</tr>
			</thead>
			<tbody>
				{#each CLASSES as c, i (c)}
					<tr class="border-b border-border">
						<th scope="row" class="h-11 px-3 text-left font-semibold">
							<span aria-hidden="true" class="text-[10px]">{SENTIMENT_LABEL[c].symbol}</span>
							{SENTIMENT_LABEL[c].text}
						</th>
						{#each confusion[i] as n, j (j)}
							<td class="h-11 px-3 text-right font-mono text-[13px] tabular-nums {i === j ? hit : ''}">
								{formatNumber(n)}<span class="sr-only">{i === j ? ' (benar)' : ''}</span>
							</td>
						{/each}
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{:else}
	<table class="w-full border-separate border-spacing-1 text-sm leading-[22px]">
		<caption class="sr-only">{caption}</caption>
		<thead>
			<tr>
				<th scope="col" class="w-[30%] text-left text-[11px] leading-4 font-medium text-ink-muted">
					Asli ↓ / Tebak →
				</th>
				{#each CLASSES as c (c)}
					<th scope="col" class="text-xs leading-[18px] font-semibold text-ink-muted">
						<span aria-hidden="true">{SENTIMENT_LABEL[c].symbol}</span>
						<span class="sr-only">Ditebak {SENTIMENT_LABEL[c].text.toLowerCase()}</span>
					</th>
				{/each}
			</tr>
		</thead>
		<tbody>
			{#each CLASSES as c, i (c)}
				<tr>
					<th scope="row" class="text-left text-sm leading-5 font-semibold">
						<span aria-hidden="true" class="text-[10px]">{SENTIMENT_LABEL[c].symbol}</span>
						{SENTIMENT_LABEL[c].text}
					</th>
					{#each confusion[i] as n, j (j)}
						<td
							class="h-11 rounded-lg text-center font-mono text-[13px] font-semibold tabular-nums {i === j
								? 'border-2 border-ink bg-surface-sunken'
								: 'border border-border'}"
						>
							{formatNumber(n)}<span class="sr-only">{i === j ? ' (benar)' : ''}</span>
						</td>
					{/each}
				</tr>
			{/each}
		</tbody>
	</table>
{/if}
