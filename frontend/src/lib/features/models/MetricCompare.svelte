<script lang="ts">
	import { formatMetric } from '#lib/features/training/training.js';
	import { METRICS, formatDelta, type Comparison, type Metrics } from './models';

	// Daftar metrik versi terpilih. Bila data ujinya sama dengan model aktif, tampil dua kolom + selisih;
	// bila berbeda, hanya angka milik versi terpilih (tidak sebanding, SYSTEM DESIGN.md §8).
	let {
		metrics,
		comparison,
		version,
		activeVersion,
		size = 'md'
	}: {
		metrics: Metrics;
		comparison: Comparison;
		version: number;
		activeVersion?: number;
		size?: 'md' | 'sm';
	} = $props();

	const label = $derived(size === 'md' ? 'text-sm leading-[22px] font-medium' : 'text-sm leading-5 font-bold');
	const num = 'text-right font-mono text-[13px] tabular-nums';
</script>

{#if comparison.kind === 'same'}
	{@const active = comparison.active}
	<table class="w-full">
		<caption class="sr-only">Metrik v{version} dibanding v{activeVersion} (aktif) pada data uji yang sama</caption>
		<thead>
			<tr class="border-b border-border text-xs leading-[18px] font-semibold text-ink-muted">
				<th scope="col" class="py-2 text-left font-semibold"><span class="sr-only">Metrik</span></th>
				<th scope="col" class="py-2 text-right font-semibold">v{version}</th>
				<th scope="col" class="py-2 text-right font-semibold">v{activeVersion} aktif</th>
				<th scope="col" class="py-2 text-right font-semibold">Selisih</th>
			</tr>
		</thead>
		<tbody>
			{#each METRICS as m (m.id)}
				<tr class="border-b border-border">
					<th scope="row" class="h-11 text-left {label}">{m.label}</th>
					<td class={num}>{formatMetric(metrics[m.id])}</td>
					<td class="{num} text-ink-muted">{formatMetric(active[m.id])}</td>
					<td class="{num} font-semibold">{formatDelta(metrics[m.id] - active[m.id])}</td>
				</tr>
			{/each}
		</tbody>
	</table>
{:else}
	<dl>
		{#each METRICS as m (m.id)}
			<div class="flex min-h-11 items-center justify-between gap-4 border-b border-border py-2">
				<dt class={label}>{m.label}</dt>
				<dd class={num}>{formatMetric(metrics[m.id])}</dd>
			</div>
		{/each}
	</dl>
{/if}
