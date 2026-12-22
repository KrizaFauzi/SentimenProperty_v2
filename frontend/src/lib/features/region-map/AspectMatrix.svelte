<script lang="ts">
	import { formatNumber, MIN_TEXTS, type Sentiment } from '#lib/sentiment.js';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import CardEmpty from '#lib/features/dashboard/CardEmpty.svelte';
	import { ASPECT_NOTE, cellValue, regionCounts, scored, tableReady, type CellTable } from './region-map';

	// Tabel daerah × aspek untuk periode aktif. Tiap kotak = tombol: pilih daerah + aspek
	// (peta dan rincian ikut), klik lagi = lepas. Warna selalu disertai simbol atau "n = …".
	let {
		regions,
		aspects,
		noAspect,
		texts,
		table,
		regionId,
		aspect,
		onselect
	}: {
		regions: { id: string; name: string }[];
		aspects: string[];
		/** Teks tanpa aspek dan seluruh teks di peta, untuk keterangan di bawah judul. */
		noAspect: number;
		texts: number;
		table: CellTable | undefined;
		regionId?: string;
		aspect?: number;
		onselect: (regionId: string | undefined, aspect: number | undefined) => void;
	} = $props();

	const ready = $derived(regions.length > 0 && tableReady(table));

	const look: Record<Sentiment, string> = {
		neg: 'border-neg bg-neg text-on-neg',
		neu: 'border-border-strong bg-neu text-on-neu',
		pos: 'border-pos bg-pos text-on-pos',
		nodata: 'sp-hatch border-border-strong text-ink'
	};
</script>

<section class="rounded-xl border border-border bg-surface p-4" aria-labelledby="matrix-title">
	<h2 id="matrix-title" class="text-base leading-6 font-bold">Daerah × aspek</h2>
	<p class="text-xs leading-[18px] text-ink-muted">
		Cari titik masalah dengan cepat. Klik kotak untuk menyorot daerah dan aspeknya di peta. Kotak berarsir =
		data kurang (di bawah {MIN_TEXTS} teks), n = jumlah teksnya.
	</p>
	<p class="text-xs leading-[18px] text-ink-muted">
		{ASPECT_NOTE} Satu teks bisa masuk beberapa aspek{noAspect
			? `; ${formatNumber(noAspect)} dari ${formatNumber(texts)} teks tidak menyebut aspek apa pun`
			: ''}.
	</p>

	{#if !ready}
		<CardEmpty shape="rows" class="mt-3" />
	{:else}
		<div class="relative mt-4 overflow-x-auto">
			<table class="w-full min-w-[760px] table-fixed border-separate border-spacing-1">
				<thead>
					<tr class="text-xs leading-[18px] font-medium text-ink-muted">
						<th scope="col" class="w-40 px-1 text-left font-medium">Daerah</th>
						{#each aspects as a (a)}
							<th scope="col" class="px-1 text-center font-medium">{a}</th>
						{/each}
					</tr>
				</thead>
				<tbody>
					{#each regions as r (r.id)}
						{@const rowOn = r.id === regionId}
						<tr>
							<th
								scope="row"
								class="px-1 text-left text-sm leading-[22px] {rowOn ? 'font-bold' : 'font-medium'}"
								>{r.name}</th
							>
							{#each aspects as a, i (a)}
								{@const s = scored(regionCounts(table!, r.id, i))}
								{@const on = rowOn && aspect === i}
								<td class="p-0">
									<button
										type="button"
										aria-pressed={on}
										aria-label="{r.name}, {a}: {SENTIMENT_LABEL[s.kind].text}{s.kind === 'nodata'
											? ''
											: ` ${cellValue(s)}`}, {formatNumber(s.total)} teks"
										onclick={() => (on ? onselect(undefined, undefined) : onselect(r.id, i))}
										class="flex h-11 w-full items-center justify-center gap-1.5 rounded border font-mono text-xs leading-[18px] font-medium transition-[filter] hover:brightness-95 dark:hover:brightness-110 {look[
											s.kind
										]} {on ? 'outline-2 outline-offset-2 outline-ink' : ''}"
									>
										{#if s.kind !== 'nodata'}
											<span aria-hidden="true" class="text-[10px]">{SENTIMENT_LABEL[s.kind].symbol}</span>
										{/if}
										<!-- Teks di atas arsiran diberi alas agar tetap terbaca. -->
										<span class={s.kind === 'nodata' ? 'rounded-sm bg-surface px-1' : ''}>{cellValue(s)}</span>
									</button>
								</td>
							{/each}
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
</section>

<style>
	/* "Data kurang": arsir seperti di peta (warna dari token). */
	.sp-hatch {
		background: repeating-linear-gradient(
			135deg,
			var(--sp-nodata) 0 2px,
			var(--sp-surface) 2px 7px
		);
	}
</style>
