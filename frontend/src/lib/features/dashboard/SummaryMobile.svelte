<script lang="ts">
	import { links } from '#lib/links.js';
	import { classify, formatNumber, formatScore, pct, score, total } from '#lib/sentiment.js';
	import Icon from '#lib/ui/Icon.svelte';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import AspectCard from './AspectCard.svelte';
	import {
		attentionList,
		complaintInsight,
		emptyFilterText,
		filterTexts,
		formatShortDate,
		kindCounts,
		overallCounts,
		rangeLabel,
		regionsReady,
		SUMMARY_PERIODS,
		textRegion,
		textsReady,
		textsSubtitle,
		trendInsight,
		trendTitle,
		withData,
		type SummaryPeriod
	} from './dashboard';
	import { isEmptyPeriod, RELOAD_ERROR_TEXT, type RankView, type SummaryData } from './data';
	import { ASPECT_NOTE } from '#lib/features/region-map/region-map.js';
	import FilterGroup from './FilterGroup.svelte';
	import FilterMobile from './FilterMobile.svelte';
	import RankPager from './RankPager.svelte';
	import type { SampleText } from './sample-data';
	import TrendCard from './TrendCard.svelte';
	import CardEmpty from './CardEmpty.svelte';
	import WordCloud from './WordCloud.svelte';

	// Ringkasan versi HP (≤ 600px), sesuai mockup "HP — Ringkasan": kartu sentimen keseluruhan,
	// kartu geser "Perlu perhatian", tab Daerah/Kata/Tren/Aspek, lalu contoh teks.
	// Tanpa peta (ada di tab bar Peta), jadi lembar Filter hanya berisi Aspek, tanpa sorot. Filter,
	// periode, dan aspek dipegang induk (bind / `onperiod` / `onaspect`) agar sama dengan desktop;
	// `data` berganti saat periode/aspek diganti, jadi turunan di bawah reaktif.
	type Kind = SampleText['kind'];
	let {
		data,
		source = '',
		pending = '',
		period,
		busy = false,
		failed = false,
		onretry,
		onperiod,
		aspect,
		aspectOptions,
		onaspect,
		onreset,
		rank,
		onrankpage,
		onrankretry,
		regionId = $bindable(),
		word = $bindable(),
		kind = $bindable(),
		query = $bindable('')
	}: {
		data: SummaryData;
		/** Sumber label dan catatan data belum lengkap (pipeline.ts); '' = tidak tampil. */
		source?: string;
		pending?: string;
		period: SummaryPeriod;
		busy?: boolean;
		/** Muat ulang terakhir gagal: data masih periode sebelumnya. */
		failed?: boolean;
		onretry?: () => void;
		onperiod: (key: SummaryPeriod) => void;
		/** Aspek terpilih; '' = semua. */
		aspect: string;
		aspectOptions: { value: string; label: string }[];
		onaspect: (name: string) => void;
		onreset: () => void;
		/** Peringkat daerah berhalaman; state dan muat dipegang SummaryView (sama dengan desktop). */
		rank: RankView;
		onrankpage: (n: number) => void;
		onrankretry: () => void;
		regionId?: string;
		word?: string;
		kind?: Kind;
		query?: string;
	} = $props();

	const { area, periodLabel, regions, aspects, trend, cloudWords, texts, unmatched, lemmatized } =
		$derived(data);
	// Sama dengan desktop: angka termasuk teks yang daerahnya tidak dikenali; peringkat dan
	// "Perlu perhatian" hanya daerah yang punya teks.
	const withRegions = $derived(withData(regions));
	const overall = $derived(overallCounts(regions, unmatched));
	const overallTotal = $derived(total(overall));
	const overallKind = $derived(classify(overall));
	// `aspects` tidak ikut tersaring: saat satu aspek dipilih, kalimat tren tidak menyebut aspek lain.
	const insightAspects = $derived(data.aspect ? [] : aspects);
	const attention = $derived(attentionList(withRegions));
	const insight = $derived(complaintInsight(trend, insightAspects));
	const hasTotal = $derived(overallTotal > 0);
	const hasRegions = $derived(regionsReady(withRegions));
	const hasTexts = $derived(textsReady(texts));
	const regionNames = $derived(Object.fromEntries(regions.map((r) => [r.id, r.name])));
	// Periode terpilih tanpa teks (ada teks di periode lain): kepala + pemilih + satu kalimat.
	const emptyPeriod = $derived(isEmptyPeriod(data));

	// Tab (pola ARIA tabs: panah kiri/kanan berpindah tab).
	const tabs = [
		{ id: 'daerah', label: 'Daerah' },
		{ id: 'kata', label: 'Kata' },
		{ id: 'tren', label: 'Tren' },
		{ id: 'aspek', label: 'Aspek' }
	] as const;
	type Tab = (typeof tabs)[number]['id'];
	let tab = $state<Tab>('daerah');
	let tabEls: HTMLButtonElement[] = $state([]);

	function onTabKey(e: KeyboardEvent, i: number) {
		const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
		if (!step) return;
		e.preventDefault();
		const next = (i + step + tabs.length) % tabs.length;
		tab = tabs[next].id;
		tabEls[next]?.focus();
	}

	// Contoh teks: 5 dulu, "Lihat semua" membuka sisanya.
	const PREVIEW = 5;
	let expanded = $state(false);
	const filter = $derived({ regionId, word, kind, query });
	const shown = $derived(filterTexts(texts, filter));
	const counts = $derived(kindCounts(texts, filter));
	const visible = $derived(expanded ? shown : shown.slice(0, PREVIEW));

	const chips: { kind?: Kind; label: string }[] = [
		{ label: 'Semua' },
		{ kind: 'pos', label: `${SENTIMENT_LABEL.pos.symbol} Positif` },
		{ kind: 'neg', label: `${SENTIMENT_LABEL.neg.symbol} Negatif` },
		{ kind: 'neu', label: `${SENTIMENT_LABEL.neu.symbol} Netral` }
	];
	const countOf = (k?: Kind) => (k ? counts[k] : counts.all);

	const parts = [
		{ key: 'neg', text: 'text-neg-ink' },
		{ key: 'neu', text: 'text-ink-muted' },
		{ key: 'pos', text: 'text-pos-ink' }
	] as const;
	const symbolOf = (k: keyof typeof SENTIMENT_LABEL) => SENTIMENT_LABEL[k].symbol;
	const card = 'rounded-2xl border border-border bg-surface';
	const sectionTitle = 'text-base leading-6 font-bold';
</script>

<div>
	<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em]">Ringkasan</h1>
	<p class="mt-1 text-sm leading-[22px] text-ink-muted">
		{area} · {periodLabel}{data.aspect ? ` · Aspek ${data.aspect.toLowerCase()}` : ''}{data.sample ? ' · data contoh' : ''}{source ? ` · ${source}` : ''}
	</p>
	{#if pending}<p class="mt-1 text-sm leading-[22px] font-semibold">{pending}</p>{/if}
	<!-- Data contoh selalu 30 hari dan semua aspek: tanpa filter. -->
	{#if !data.sample}
		<FilterMobile
			periods={SUMMARY_PERIODS}
			{period}
			onperiod={(key) => onperiod(key as SummaryPeriod)}
			active={Number(aspect !== '')}
			withSheet={data.aspectNames.length > 0 && (!emptyPeriod || !!data.aspect)}
			{onreset}
		>
			<FilterGroup
				id="mf-aspect"
				label="Aspek"
				options={aspectOptions}
				value={aspect}
				onchange={onaspect}
				class="mt-2"
			/>
			<p class="mt-3 text-xs leading-[18px] text-ink-muted">{ASPECT_NOTE}</p>
		</FilterMobile>
		{#if failed}
			<p class="mt-2 text-xs leading-[18px] font-semibold text-neg-ink">
				<span aria-hidden="true">{RELOAD_ERROR_TEXT}</span>
				<button type="button" class="ml-1 cursor-pointer font-semibold text-brand-ink underline" onclick={onretry}>
					Coba lagi
				</button>
			</p>
		{/if}
	{/if}

	<p class="sr-only" role="status">{busy ? 'Memuat ringkasan…' : failed ? RELOAD_ERROR_TEXT : ''}</p>
	<div aria-busy={busy} class="transition-opacity {busy ? 'opacity-60' : ''}">
	{#if emptyPeriod}
		<!-- Periode terpilih tanpa teks: kepala + pemilih tetap, isi = satu kalimat. -->
		<section class="{card} mt-4 p-4" aria-label="Ringkasan periode ini">
			<CardEmpty shape="bars" text={emptyFilterText(data.period, data.aspect)} />
		</section>
	{:else}
	<!-- Sentimen keseluruhan -->
	<section class="{card} mt-4 p-4" aria-labelledby="m-overall">
		<h2 id="m-overall" class="text-sm leading-[22px] text-ink-muted">Sentimen keseluruhan</h2>
		{#if !hasTotal}
			<CardEmpty shape="stat" />
		{:else}
		<div class="mt-1 flex items-baseline justify-between gap-3">
			<p class="text-[26px] leading-[30px] font-bold tracking-[-0.02em]">
				<span aria-hidden="true" class="text-xl">{symbolOf(overallKind)}</span>
				{SENTIMENT_LABEL[overallKind].text}
			</p>
			<p class="font-mono text-[28px] leading-[34px] font-semibold">
				<span class="sr-only">Skor</span>{formatScore(score(overall))}
			</p>
		</div>
		<div class="mt-3 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-xs leading-[18px]">
			<p class="flex gap-3 font-semibold">
				{#each parts as p (p.key)}
					<span class={p.text}
						><span aria-hidden="true" class="text-[10px]">{symbolOf(p.key)}</span>
						<span class="sr-only">{SENTIMENT_LABEL[p.key].text}</span>
						{pct(overall[p.key], overallTotal)}</span
					>
				{/each}
			</p>
			<p class="text-ink-muted">{formatNumber(overallTotal)} teks · {withRegions.length} daerah</p>
		</div>
		{#if insight}
			<p
				class="mt-4 flex gap-2 rounded-xl bg-neg-tint px-3 py-2.5 text-sm leading-[22px] font-semibold text-neg-ink"
			>
				<span aria-hidden="true" class="text-[11px] leading-[22px]">{symbolOf('neg')}</span>
				{insight}
			</p>
		{/if}
		{/if}
	</section>

	<!-- Perlu perhatian: kartu geser (bagian tetap ada walau tidak ada daerah negatif) -->
		<section class="mt-6" aria-labelledby="m-attention">
			<div class="flex items-baseline justify-between gap-3">
				<h2 id="m-attention" class={sectionTitle}>Perlu perhatian</h2>
				{#if attention.length > 1}
					<p class="text-sm leading-[22px] text-ink-muted">Geser untuk melihat</p>
				{/if}
			</div>
			{#if !attention.length}
				<CardEmpty shape="cards" class="mt-3" />
			{:else}
			<ul
				class="sp-no-scrollbar relative -mx-4 mt-3 flex snap-x snap-mandatory gap-3 overflow-x-auto scroll-px-4 px-4 pb-1"
			>
				{#each attention as r (r.id)}
					{@const on = r.id === regionId}
					<li class="w-[72%] max-w-72 shrink-0 snap-start">
						<button
							type="button"
							aria-pressed={on}
							onclick={() => (regionId = on ? undefined : r.id)}
							class="{card} w-full p-4 text-left transition-colors {on
								? 'border-ink'
								: 'hover:bg-surface-sunken'}"
						>
							<span class="block font-mono text-base leading-6 font-semibold text-neg-ink">
								<span aria-hidden="true" class="text-xs">{symbolOf('neg')}</span>
								<span class="sr-only">Negatif</span>
								{formatScore(r.score)}
							</span>
							<span class="mt-1 block text-lg leading-7 font-bold">{r.name}</span>
							<span class="mt-1 block text-xs leading-[18px] text-ink-muted"
								>{r.mainAspect ? `${r.mainAspect} · ` : ''}{formatNumber(r.total)} teks</span
							>
						</button>
					</li>
				{/each}
			</ul>
			{/if}
		</section>

	<!-- Tab Daerah / Kata / Tren / Aspek -->
	<div
		role="tablist"
		aria-label="Rincian ringkasan"
		class="mt-6 grid grid-cols-4 gap-1 rounded-2xl border border-border bg-surface-sunken p-1"
	>
		{#each tabs as t, i (t.id)}
			{@const on = tab === t.id}
			<button
				bind:this={tabEls[i]}
				type="button"
				role="tab"
				id="m-tab-{t.id}"
				aria-selected={on}
				aria-controls="m-panel-{t.id}"
				tabindex={on ? 0 : -1}
				onclick={() => (tab = t.id)}
				onkeydown={(e) => onTabKey(e, i)}
				class="h-11 rounded-xl text-sm leading-[22px] font-semibold transition-colors {on
					? 'bg-surface text-ink shadow-soft'
					: 'text-ink-muted hover:text-ink'}">{t.label}</button
			>
		{/each}
	</div>

	<div class="mt-3" role="tabpanel" id="m-panel-{tab}" aria-labelledby="m-tab-{tab}">
		{#if tab === 'daerah'}
			<div class="{card} px-4 pt-1 pb-3">
				{#if !hasRegions}
					<CardEmpty shape="rows" class="pt-2" />
				{:else if rank.status === 'loading'}
					<CardEmpty shape="rows" class="pt-2" text="Memuat peringkat…" />
				{:else if rank.status === 'error'}
					<CardEmpty shape="rows" class="pt-2" text="Peringkat gagal dimuat." />
					<button
						type="button"
						class="mt-1 inline-flex min-h-11 cursor-pointer items-center text-[15px] font-bold text-brand-ink hover:underline"
						onclick={onrankretry}>Coba lagi</button
					>
				{:else}
				{@const p = rank.page}
				{#if rank.failed}
					<p class="pt-2 text-xs leading-[18px] font-semibold text-neg-ink">
						Halaman gagal dimuat.
						<button type="button" class="ml-1 cursor-pointer font-semibold text-brand-ink underline" onclick={onrankretry}>
							Coba lagi
						</button>
					</p>
				{/if}
				<ul
					class="transition-opacity {rank.busy ? 'opacity-60' : ''} {p.totalPages > 1 ? 'min-h-[650px]' : ''}"
					aria-busy={rank.busy}
				>
					{#each p.items as r (r.id)}
						{@const on = r.id === regionId}
						<li class="border-b border-border">
							<button
								type="button"
								aria-pressed={on}
								onclick={() => (regionId = on ? undefined : r.id)}
								class="-mx-2 flex min-h-16 w-[calc(100%+16px)] items-center justify-between gap-3 rounded-lg px-2 text-left {on
									? 'bg-brand-tint'
									: ''}"
							>
								<span class="w-6 shrink-0 font-mono text-xs leading-[18px] text-ink-muted">{r.rank}</span>
								<span class="flex-1">
									<span class="block text-[15px] leading-6 {on ? 'font-semibold' : 'font-medium'}"
										>{r.name}</span
									>
									<span class="block text-xs leading-[18px] text-ink-muted"
										>{formatNumber(r.total)} teks</span
									>
								</span>
								<span class="shrink-0 font-mono text-[15px] leading-6 font-medium whitespace-nowrap">
									{#if r.kind === 'nodata'}
										<span class="sr-only">Data kurang,</span> n = {r.total}
									{:else}
										<span aria-hidden="true" class="text-xs">{symbolOf(r.kind)}</span>
										<span class="sr-only">{SENTIMENT_LABEL[r.kind].text}</span>
										{formatScore(r.score)}
									{/if}
								</span>
							</button>
						</li>
					{/each}
				</ul>
				<RankPager page={p.page} totalPages={p.totalPages} label={rangeLabel(p)} busy={rank.busy} onpage={onrankpage} />
				{/if}
				<a
					href={links.regionMap}
					class="mt-2 inline-flex min-h-11 items-center gap-1 text-[15px] font-bold text-brand-ink hover:underline"
				>
					Buka peta daerah <Icon name="arrow-right" size={14} />
				</a>
			</div>
		{:else if tab === 'kata'}
			<WordCloud words={cloudWords} {lemmatized} selected={word} onselect={(w) => (word = w)} />
		{:else if tab === 'tren'}
			<TrendCard
				periods={trend}
				insight={trendInsight(trend, insightAspects)}
				title={trendTitle(data.period, data.periodDays)}
			/>
		{:else}
			<AspectCard {aspects} texts={data.aspectTexts} />
		{/if}
	</div>

	<!-- Contoh teks -->
	<section class="mt-8" aria-labelledby="m-texts">
		<div class="flex flex-wrap items-baseline justify-between gap-x-3">
			<h2 id="m-texts" class={sectionTitle}>Contoh teks</h2>
			<p class="text-sm leading-[22px] text-ink-muted">
				{regionId ? regionNames[regionId] : 'Semua daerah'} · {textsSubtitle(counts.all, texts.length, texts.length < overallTotal && !data.sample ? overallTotal : texts.length)}
			</p>
		</div>

		{#if !hasTexts}
			<div class="{card} mt-3 px-4 pb-4"><CardEmpty shape="texts" /></div>
		{:else}
		<label class="relative mt-3 block">
			<span class="sr-only">Cari teks</span>
			<Icon
				name="search"
				class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-ink-muted"
			/>
			<input
				type="search"
				placeholder="Cari teks…"
				bind:value={query}
				class="h-11 w-full rounded-lg border border-border-strong bg-surface pr-3 pl-9 text-[15px] leading-6 text-ink placeholder:text-ink-muted"
			/>
		</label>

		<div
			class="sp-no-scrollbar relative -mx-4 mt-3 flex gap-2 overflow-x-auto px-4"
			role="group"
			aria-label="Saring sentimen"
		>
			{#each chips as c (c.label)}
				{@const on = kind === c.kind}
				<button
					type="button"
					aria-pressed={on}
					onclick={() => (kind = c.kind)}
					class="h-11 shrink-0 rounded-full border px-4 text-sm leading-[22px] font-semibold whitespace-nowrap transition-colors {on
						? 'border-brand bg-brand text-on-brand'
						: 'border-border-strong bg-surface text-ink hover:bg-surface-sunken'}"
					>{c.label} ({countOf(c.kind)})</button
				>
			{/each}
		</div>

		{#if regionId || word}
			<div class="mt-3 flex flex-wrap items-center gap-2 text-xs leading-[18px]">
				<span class="text-ink-muted">Disaring:</span>
				{#if regionId}
					<button
						type="button"
						onclick={() => (regionId = undefined)}
						class="inline-flex min-h-11 items-center gap-1 rounded-full border border-border-strong px-3 font-semibold"
						aria-label="Lepas filter daerah {regionNames[regionId]}"
					>
						{regionNames[regionId]} <Icon name="x" size={12} />
					</button>
				{/if}
				{#if word}
					<button
						type="button"
						onclick={() => (word = undefined)}
						class="inline-flex min-h-11 items-center gap-1 rounded-full border border-border-strong px-3 font-semibold"
						aria-label="Lepas filter kata {word}"
					>
						kata “{word}” <Icon name="x" size={12} />
					</button>
				{/if}
			</div>
		{/if}

		<ul class="{card} mt-3 px-4" aria-live="polite">
			{#each visible as t (t.id)}
				{@const region = textRegion(t, regionNames)}
				<li class="border-b border-border py-3 last:border-b-0">
					<div class="flex items-start justify-between gap-3 text-xs leading-[18px]">
						<p class="text-ink-muted">
							{#if region.note}
								<span class="font-semibold text-brand-ink"
									>{region.name ? `${region.name} (${region.note})` : region.note}</span
								>
							{:else}
								{region.name}
							{/if}
							{#if t.source}· {t.source}{/if} · {formatShortDate(t.date)}
						</p>
						<p class="shrink-0 font-semibold whitespace-nowrap {parts.find((p) => p.key === t.kind)?.text}">
							<span aria-hidden="true" class="text-[10px]">{symbolOf(t.kind)}</span>
							{SENTIMENT_LABEL[t.kind].text}
						</p>
					</div>
					<p class="mt-1 text-[15px] leading-6">{t.text}</p>
					{#if t.aspects.length}
						<p class="mt-1 text-xs leading-[18px] font-semibold text-ink-muted">{t.aspects.join(' · ')}</p>
					{/if}
				</li>
			{:else}
				<li class="py-8 text-center text-sm leading-[22px] text-ink-muted">
					Tidak ada teks yang cocok dengan filter ini.
				</li>
			{/each}
		</ul>

		{#if shown.length > PREVIEW}
			<button
				type="button"
				onclick={() => (expanded = !expanded)}
				aria-expanded={expanded}
				class="{card} mt-3 h-12 w-full text-sm leading-[22px] font-semibold hover:bg-surface-sunken"
			>
				{expanded ? 'Tampilkan lebih sedikit' : `Lihat semua (${shown.length})`}
			</button>
		{/if}
		{/if}
	</section>
	{/if}
	</div>
</div>

<style>
	.sp-no-scrollbar {
		scrollbar-width: none;
	}
	.sp-no-scrollbar::-webkit-scrollbar {
		display: none;
	}
</style>
