<script lang="ts">
	import { formatNumber, formatScore } from '#lib/sentiment.js';
	import Button from '#lib/ui/Button.svelte';
	import CardEmpty from './CardEmpty.svelte';
	import { rangeLabel } from './dashboard';
	import type { RankView } from './data';
	import RankPager from './RankPager.svelte';
	import ScoreBadge from './ScoreBadge.svelte';

	// Peringkat daerah: skor terendah di atas, 10 baris per halaman (GET /api/summary/regions; data contoh
	// dipotong di browser). Tiap baris = tombol yang memilih daerah (sama dengan klik di peta), jadi
	// pemilihan juga bisa lewat keyboard. State halaman dipegang SummaryView (dibagi dengan HP).
	let {
		hasRegions,
		rank,
		selected,
		onselect,
		onpage,
		onretry
	}: {
		/** Ada daerah yang punya teks dalam periode (tanpa itu: kartu kosong, tanpa request). */
		hasRegions: boolean;
		rank: RankView;
		selected?: string;
		onselect: (id: string | undefined) => void;
		onpage: (n: number) => void;
		/** "Coba lagi": ulangi muat halaman terakhir. */
		onretry: () => void;
	} = $props();
</script>

<section class="rounded-xl border border-border bg-surface p-4" aria-labelledby="rank-title">
	<h2 id="rank-title" class="text-base leading-6 font-bold">Peringkat daerah</h2>
	{#if !hasRegions}
		<CardEmpty shape="rows" class="mt-3" />
	{:else if rank.status === 'loading'}
		<CardEmpty shape="rows" class="mt-3" text="Memuat peringkat…" />
	{:else if rank.status === 'error'}
		<CardEmpty shape="rows" class="mt-3" text="Peringkat gagal dimuat." />
		<Button variant="ghost" class="mt-2 -ml-4" onclick={onretry}>Coba lagi</Button>
	{:else}
		{@const p = rank.page}
		{#if rank.failed}
			<p class="mt-2 text-xs leading-[18px] font-semibold text-neg-ink">
				Halaman gagal dimuat.
				<button type="button" class="ml-1 cursor-pointer font-semibold text-brand-ink underline" onclick={onretry}>
					Coba lagi
				</button>
			</p>
		{/if}
		<ul
			class="mt-3 transition-opacity {rank.busy ? 'opacity-60' : ''} {p.totalPages > 1 ? 'min-h-[450px]' : ''}"
			aria-busy={rank.busy}
		>
			{#each p.items as r (r.id)}
				{@const on = r.id === selected}
				<li class="border-b border-border">
					<button
						type="button"
						aria-pressed={on}
						onclick={() => onselect(on ? undefined : r.id)}
						class="-mx-2 grid min-h-11 w-[calc(100%+16px)] grid-cols-[1.5rem_1fr_auto_5.25rem] items-center gap-2 rounded-lg px-2 py-1 text-left transition-colors hover:bg-surface-sunken {on
							? 'bg-brand-tint hover:bg-brand-tint'
							: ''}"
					>
						<span class="font-mono text-xs leading-[18px] text-ink-muted">{r.rank}</span>
						<span class="text-sm leading-[18px] {on ? 'font-semibold' : ''}">{r.name}</span>
						<span class="font-mono text-xs leading-[18px] text-ink">{formatNumber(r.total)} teks</span>
						<ScoreBadge kind={r.kind} class="h-6 w-full font-mono">
							{r.kind === 'nodata' ? `n = ${r.total}` : formatScore(r.score)}
						</ScoreBadge>
					</button>
				</li>
			{/each}
		</ul>
		<RankPager page={p.page} totalPages={p.totalPages} label={rangeLabel(p)} busy={rank.busy} {onpage} />
	{/if}
</section>
