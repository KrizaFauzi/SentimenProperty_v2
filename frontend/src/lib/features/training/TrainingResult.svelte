<script lang="ts">
	import { formatNumber } from '#lib/sentiment.js';
	import { links } from '#lib/links.js';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import { CLASSES, formatMetric, type TrainingResult } from './training';

	// Kartu "4. Hasil": kosong sampai training selesai, lalu metrik evaluasi data uji.
	let {
		result,
		description,
		simulated = false
	}: {
		result?: TrainingResult;
		/** Ringkasan konfigurasi hasil ini: dataset · algoritma. */
		description?: string;
		/** Mode contoh: tandai angkanya simulasi. */
		simulated?: boolean;
	} = $props();

	const stats = $derived(
		result
			? [
					{ label: 'Akurasi', value: formatMetric(result.accuracy), note: 'Data uji' },
					{ label: 'F1 makro', value: formatMetric(result.macroF1), note: 'Rata-rata 3 label' },
					{ label: 'Teks uji', value: formatNumber(result.test), note: '20% dataset' },
					{ label: 'Versi', value: `v${result.version}`, note: result.active ? 'Aktif' : 'Belum aktif' }
				]
			: []
	);
	const symbolInk = { neg: 'text-neg-ink', neu: 'text-neu-ink', pos: 'text-pos-ink' };
	const th = 'bg-surface-sunken px-3 py-2 text-xs leading-[18px] font-semibold text-ink-muted';
	const num = 'px-3 py-2 text-right font-mono tabular-nums';
</script>

<section class="rounded-xl border border-border bg-surface p-4" aria-labelledby="result-title" aria-live="polite">
	<h2 id="result-title" class="text-base leading-6 font-bold">4. Hasil</h2>

	{#if !result}
		<p class="mt-6 mb-4 text-sm leading-[22px] text-ink-muted">
			Hasil muncul di sini setelah training selesai.
		</p>
	{:else}
		<p class="mt-1 text-xs leading-[18px] text-ink-muted">{description}{simulated ? ' · angka simulasi' : ''}</p>

		<dl class="mt-4 grid grid-cols-2 gap-4 lg:grid-cols-4">
			{#each stats as s (s.label)}
				<div class="rounded-lg border border-border p-3">
					<dt class="text-xs leading-[18px] font-semibold text-ink-muted">{s.label}</dt>
					<dd class="mt-1 font-mono text-[28px] leading-[34px] font-semibold tracking-[-0.02em]">
						{s.value}
					</dd>
					<dd class="text-xs leading-[18px] text-ink-muted">{s.note}</dd>
				</div>
			{/each}
		</dl>

		<div class="mt-6 grid gap-6 lg:grid-cols-2">
			<div>
				<h3 class="text-sm leading-[22px] font-semibold">Per label</h3>
				<div class="mt-2 overflow-x-auto rounded-lg border border-border">
					<table class="w-full text-sm leading-[22px]">
						<thead>
							<tr>
								<th scope="col" class="{th} text-left">Label</th>
								<th scope="col" class="{th} text-right">Presisi</th>
								<th scope="col" class="{th} text-right">Recall</th>
								<th scope="col" class="{th} text-right">F1</th>
								<th scope="col" class="{th} text-right">Teks uji</th>
							</tr>
						</thead>
						<tbody>
							{#each CLASSES as c (c)}
								{@const m = result.perClass[c]}
								<tr class="border-t border-border">
									<th scope="row" class="px-3 py-2 text-left font-medium">
										<span aria-hidden="true" class="text-[10px] {symbolInk[c]}">{SENTIMENT_LABEL[c].symbol}</span>
										{SENTIMENT_LABEL[c].text}
									</th>
									<td class={num}>{formatMetric(m.precision)}</td>
									<td class={num}>{formatMetric(m.recall)}</td>
									<td class={num}>{formatMetric(m.f1)}</td>
									<td class={num}>{formatNumber(m.support)}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			</div>

			<div>
				<h3 class="text-sm leading-[22px] font-semibold">Matriks konfusi</h3>
				<div class="mt-2 overflow-x-auto rounded-lg border border-border">
					<table class="w-full text-sm leading-[22px]">
						<caption class="sr-only">Baris = label asli, kolom = prediksi model</caption>
						<thead>
							<tr>
								<th scope="col" class="{th} text-left">Asli ↓ · Prediksi →</th>
								{#each CLASSES as c (c)}
									<th scope="col" class="{th} text-right">{SENTIMENT_LABEL[c].text}</th>
								{/each}
							</tr>
						</thead>
						<tbody>
							{#each CLASSES as c, i (c)}
								<tr class="border-t border-border">
									<th scope="row" class="px-3 py-2 text-left font-medium">{SENTIMENT_LABEL[c].text}</th>
									{#each result.confusion[i] as n, j (j)}
										<td class="{num} {i === j ? 'bg-surface-sunken font-semibold' : 'text-ink-muted'}">
											{formatNumber(n)}
										</td>
									{/each}
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			</div>
		</div>

		<p class="mt-4 text-xs leading-[18px] text-ink-muted">
			{#if result.active}
				Model v{result.version} sedang aktif. Bandingkan atau ganti versinya di
			{:else}
				Model v{result.version} disimpan sebagai versi baru dan belum aktif sampai diaktifkan di
			{/if}
			<a href={links.models} class="font-semibold text-brand-ink underline underline-offset-2">Model &amp; Dataset</a>.
		</p>
	{/if}
</section>
