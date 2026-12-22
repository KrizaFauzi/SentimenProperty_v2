<script lang="ts">
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import {
		filterTexts,
		formatShortDate,
		kindCounts,
		textRegion,
		textsReady,
		textsSubtitle,
		type TextFilter
	} from './dashboard';
	import type { SummaryText } from './data';
	import CardEmpty from './CardEmpty.svelte';
	import ScoreBadge from './ScoreBadge.svelte';

	type Kind = SummaryText['kind'];

	// Daftar teks. Daerah tidak dikenali / tanpa daerah ditulis dengan keterangannya (bukan hanya
	// warna). Chip aspek dan baris lemma hanya tampil bila ada isinya. Tab sentimen dan kotak cari
	// milik kartu ini, tapi nilainya dipegang induk (bind) agar "Hapus semua filter" bisa mengosongkannya.
	let {
		texts,
		regionNames,
		lemmatized,
		regionId,
		word,
		totalTexts,
		kind = $bindable(),
		query = $bindable(''),
		onclearregion,
		onclearword,
		class: cls = ''
	}: {
		texts: SummaryText[];
		regionNames: Record<string, string>;
		/** false = tanpa lematisasi: baris "lemma" tidak ditampilkan. */
		lemmatized: boolean;
		regionId?: string;
		word?: string;
		/** Seluruh teks periode; lebih besar dari texts.length = daftar terpotong. Kosong = tidak terpotong. */
		totalTexts?: number;
		kind?: Kind;
		query?: string;
		onclearregion: () => void;
		onclearword: () => void;
		class?: string;
	} = $props();

	// Tidak ada teks sama sekali (bukan karena filter) → kerangka pucat, tanpa cari & tab.
	const ready = $derived(textsReady(texts));
	const filter: TextFilter = $derived({ regionId, word, kind, query });
	const shown = $derived(filterTexts(texts, filter));
	const counts = $derived(kindCounts(texts, filter));

	const tabs: { kind?: Kind; label: string }[] = [
		{ label: 'Semua' },
		{ kind: 'pos', label: `${SENTIMENT_LABEL.pos.symbol} Positif` },
		{ kind: 'neg', label: `${SENTIMENT_LABEL.neg.symbol} Negatif` },
		{ kind: 'neu', label: `${SENTIMENT_LABEL.neu.symbol} Netral` }
	];
	const countOf = (k?: Kind) => (k ? counts[k] : counts.all);
</script>

<section
	class="flex flex-col rounded-xl border border-border bg-surface p-4 {cls}"
	aria-labelledby="texts-title"
>
	<div class="flex flex-wrap items-start justify-between gap-3">
		<div>
			<h2 id="texts-title" class="text-base leading-6 font-bold">Daftar sentimen</h2>
			<p class="text-xs leading-[18px] text-ink-muted">
				{regionId ? regionNames[regionId] : 'Semua daerah'} · {textsSubtitle(counts.all, texts.length, totalTexts ?? texts.length)}
			</p>
		</div>
		{#if ready}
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
		{/if}
	</div>

	{#if !ready}
		<CardEmpty shape="texts" class="mt-2 flex-1" />
	{:else}
	<div class="mt-4 flex flex-wrap gap-2" role="group" aria-label="Saring sentimen">
		{#each tabs as t (t.label)}
			<Button pressed={kind === t.kind} onclick={() => (kind = t.kind)}>
				{t.label} ({countOf(t.kind)})
			</Button>
		{/each}
	</div>

	{#if regionId || word}
		<div class="mt-3 flex flex-wrap items-center gap-2 text-xs leading-[18px]">
			<span class="text-ink-muted">Disaring:</span>
			{#if regionId}
				<button
					type="button"
					onclick={onclearregion}
					class="inline-flex min-h-11 nav:min-h-8 items-center gap-1 rounded-full border border-border-strong px-3 font-semibold hover:bg-surface-sunken"
					aria-label="Lepas filter daerah {regionNames[regionId]}"
				>
					{regionNames[regionId]} <Icon name="x" size={12} />
				</button>
			{/if}
			{#if word}
				<button
					type="button"
					onclick={onclearword}
					class="inline-flex min-h-11 nav:min-h-8 items-center gap-1 rounded-full border border-border-strong px-3 font-semibold hover:bg-surface-sunken"
					aria-label="Lepas filter kata {word}"
				>
					kata “{word}” <Icon name="x" size={12} />
				</button>
			{/if}
		</div>
	{/if}

	<ul
		class="relative mt-4 max-h-[536px] min-h-0 flex-1 overflow-y-auto border-t border-border lg:max-h-none" aria-live="polite">
		{#each shown as t (t.id)}
			{@const region = textRegion(t, regionNames)}
			<li class="border-b border-border px-1 py-3">
				<div class="flex items-start justify-between gap-3">
					<p class="text-xs leading-[18px] text-ink-muted">
						{#if region.note}
							<span class="font-semibold text-brand-ink"
								>{region.name ? `${region.name} (${region.note})` : region.note}</span
							>
						{:else}
							{region.name}
						{/if}
						{#if t.source}· {t.source}{/if} · {formatShortDate(t.date)}
					</p>
					<ScoreBadge kind={t.kind} class="h-6">{SENTIMENT_LABEL[t.kind].text}</ScoreBadge>
				</div>
				<p class="mt-1 text-sm leading-[22px]">{t.text}</p>
				{#if t.aspects.length || lemmatized}
					<div class="mt-2 flex flex-wrap items-center gap-2">
						{#each t.aspects as a (a)}
							<span
								class="rounded-full border border-brand-ink px-2 text-xs leading-[18px] font-semibold text-brand-ink"
								>{a}</span
							>
						{/each}
						{#if lemmatized}
							<span class="font-mono text-xs leading-[18px] text-ink-muted">
								{#if t.lemmaPairs.length}
									{t.lemmaPairs.map(([a, b]) => `${a} → ${b}`).join(' · ')}
								{:else}
									tanpa perubahan lemma
								{/if}
							</span>
						{/if}
					</div>
				{/if}
			</li>
		{:else}
			<li class="px-1 py-8 text-center text-sm leading-[22px] text-ink-muted">
				Tidak ada teks yang cocok dengan filter ini.
			</li>
		{/each}
	</ul>
	{/if}
</section>
