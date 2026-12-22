<script lang="ts">
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import ScoreBadge from '#lib/features/dashboard/ScoreBadge.svelte';
	import type { Kind, ListCounts, ListItem } from './annotation';

	// Daftar anotasi, meniru kartu "Daftar sentimen" Ringkasan (dashboard/TextList.svelte): cari + tab
	// sentimen; tiap baris: daerah · sumber · tanggal, teks, sentimen + keyakinan model. Penyaringan dilakukan
	// pemilik state (mode contoh: di browser; sungguhan: di server), komponen ini hanya menampilkan.
	let {
		items,
		counts,
		subtitle,
		kind = $bindable(),
		query = $bindable(''),
		more = false,
		loading = false,
		error = '',
		onmore,
		class: cls = ''
	}: {
		items: ListItem[];
		counts: ListCounts;
		/** Mis. "#2 · indonesian-roberta-base-sentiment-classifier". */
		subtitle: string;
		kind?: Kind | 'ignored';
		query?: string;
		/** Masih ada baris yang belum dimuat. */
		more?: boolean;
		loading?: boolean;
		error?: string;
		onmore?: () => void;
		class?: string;
	} = $props();

	const tabs = $derived<{ kind?: Kind | 'ignored'; label: string }[]>([
		{ label: 'Semua' },
		{ kind: 'pos', label: `${SENTIMENT_LABEL.pos.symbol} Positif` },
		{ kind: 'neg', label: `${SENTIMENT_LABEL.neg.symbol} Negatif` },
		{ kind: 'neu', label: `${SENTIMENT_LABEL.neu.symbol} Netral` },
		...(counts.ignored > 0 || kind === 'ignored' ? [{ kind: 'ignored' as const, label: 'Diabaikan' }] : [])
	]);
	const countOf = (k?: Kind | 'ignored') => (k ? counts[k] : counts.all);
	const percent = (score: number) => `${Math.round(score * 100)}%`;
</script>

<section class="flex flex-col rounded-xl border border-border bg-surface p-4 {cls}" aria-labelledby="ann-list-title">
	<div class="flex flex-wrap items-start justify-between gap-3">
		<div>
			<h2 id="ann-list-title" class="text-base leading-6 font-bold">Daftar anotasi</h2>
			<p class="text-xs leading-[18px] break-all text-ink-muted">{subtitle} · {counts.all} teks</p>
		</div>
		<label class="relative w-full sm:w-60">
			<span class="sr-only">Cari teks</span>
			<Icon
				name="search"
				class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-ink-muted"
			/>
			<input
				type="search"
				placeholder="Cari teks…"
				bind:value={query}
				class="h-11 w-full rounded-lg border border-border-strong bg-surface pr-3 pl-9 text-sm leading-[22px] text-ink placeholder:text-ink-muted"
			/>
		</label>
	</div>

	<div class="mt-4 flex flex-wrap gap-2" role="group" aria-label="Saring sentimen">
		{#each tabs as t (t.label)}
			<Button pressed={kind === t.kind} onclick={() => (kind = t.kind)}>
				{t.label} ({countOf(t.kind)})
			</Button>
		{/each}
	</div>

	<ul class="relative mt-4 max-h-[536px] overflow-y-auto border-t border-border" aria-live="polite">
		{#each items as r (r.key)}
			<li class="border-b border-border px-1 py-3">
				<div class="flex items-start justify-between gap-3">
					<p class="text-xs leading-[18px] text-ink-muted">{r.meta}</p>
					<span class="flex shrink-0 items-center gap-2">
						<span class="text-xs leading-[18px] text-ink-muted tabular-nums" title="Keyakinan model"
							>{percent(r.score)}</span
						>
						{#if r.kind}
							<ScoreBadge kind={r.kind} class="h-6">{SENTIMENT_LABEL[r.kind].text}</ScoreBadge>
						{:else}
							<ScoreBadge kind="nodata" class="h-6">Diabaikan</ScoreBadge>
						{/if}
					</span>
				</div>
				<p class="mt-1 text-sm leading-[22px]">{r.text}</p>
			</li>
		{:else}
			<li class="px-1 py-8 text-center text-sm leading-[22px] text-ink-muted">
				{error || (loading ? 'Memuat teks…' : 'Tidak ada teks yang cocok dengan filter ini.')}
			</li>
		{/each}
		{#if more && onmore}
			<li class="flex justify-center px-1 py-3">
				<Button onclick={onmore} disabled={loading}>{loading ? 'Memuat…' : 'Tampilkan lebih banyak'}</Button>
			</li>
		{/if}
	</ul>
	{#if error && items.length}
		<p class="mt-2 text-xs leading-[18px] font-medium text-ink-muted" role="status">{error}</p>
	{/if}
</section>
