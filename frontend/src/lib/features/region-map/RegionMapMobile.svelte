<script lang="ts">
	import { formatNumber, formatScore, type Counts } from '#lib/sentiment.js';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import CardEmpty from '#lib/features/dashboard/CardEmpty.svelte';
	import { formatShortDate } from '#lib/features/dashboard/dashboard.js';
	import SentimentMap, { type MapArea } from '#lib/features/dashboard/SentimentMap.svelte';
	import type { Snippet } from 'svelte';
	import type { MapText, RegionMapData } from './data';
	import FilterGroup from '#lib/features/dashboard/FilterGroup.svelte';
	import FilterMobile from '#lib/features/dashboard/FilterMobile.svelte';
	import { aspectChoices, highlightChoices, legend, levelChoices } from './options';
	import { ASPECT_NOTE, cellValue, mapTitle, type Highlight, type Level, type Scored } from './region-map';

	// Peta Daerah versi HP (≤ 600px), sesuai mockup "HP — Peta Daerah": periode (segmen) + tombol
	// Filter (lembar bawah: tingkat, sorot, aspek), peta, rincian, lalu daftar "Pilih daerah".
	// Tabel daerah × aspek hanya di desktop. State filter dipegang induk (bind) agar sama dengan desktop.
	let {
		data,
		subtitle,
		pending,
		busy,
		reloadError,
		emptyText,
		withLevels,
		areas,
		dimmed,
		mapBox,
		regionName,
		stats,
		texts,
		rows,
		regionNames,
		period,
		onperiod,
		level,
		onlevel,
		highlight = $bindable(),
		aspect = $bindable(),
		regionId = $bindable(),
		onreset
	}: {
		data: RegionMapData;
		subtitle: string;
		pending: string;
		busy: boolean;
		/** Catatan "Gagal memuat pilihan ini." + Coba lagi. */
		reloadError: Snippet;
		/** Terisi = periode terpilih tanpa teks: isi diganti satu kalimat ini. */
		emptyText?: string;
		/** Tampilkan pilihan Tingkat. */
		withLevels: boolean;
		areas: MapArea[];
		dimmed: string[];
		/** undefined = peta tidak bisa ditampilkan (kartu kosong). */
		mapBox?: [[number, number], [number, number]];
		regionName: string;
		stats: Scored;
		texts: MapText[];
		rows: { id: string; name: string; s: Scored }[];
		regionNames: Record<string, string>;
		/** Kunci periode terpilih. */
		period: string;
		onperiod: (key: string) => void;
		level: Level;
		onlevel: (id: Level) => void;
		highlight?: Highlight;
		aspect?: number;
		regionId?: string;
		onreset: () => void;
	} = $props();

	const { area, periods, aspects } = $derived(data);

	/** Jumlah filter lembar bawah yang tidak bawaan; tampil di tombol Filter. */
	const active = $derived(
		Number(level !== 'wilayah') + Number(highlight !== undefined) + Number(aspect !== undefined)
	);

	let detailEl = $state<HTMLElement>();

	// Daftar ada di bawah rincian: setelah memilih, gulir ke rincian agar perubahannya terlihat.
	function pick(id: string) {
		regionId = regionId === id ? undefined : id;
		detailEl?.scrollIntoView({ block: 'start' });
	}

	const shownTexts = $derived(texts.slice(0, 3));
	const counts = $derived(
		(['neg', 'neu', 'pos'] as const).map((k) => ({ kind: k, n: stats.counts[k as keyof Counts] }))
	);
	const inkOf = { neg: 'text-neg-ink', neu: 'text-ink-muted', pos: 'text-pos-ink', nodata: 'text-ink-muted' };

	const card = 'rounded-2xl border border-border bg-surface';
</script>

<div>
	<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em]">Peta Daerah</h1>
	<p class="mt-1 text-sm leading-[22px] text-ink-muted">{subtitle}</p>
	{#if pending}<p class="mt-1 text-sm leading-[22px] font-semibold">{pending}</p>{/if}

	<FilterMobile {periods} {period} {onperiod} {active} withSheet={emptyText === undefined} {onreset}>
		{#if withLevels}
			<FilterGroup
				id="mf-level"
				label="Tingkat"
				options={levelChoices}
				value={level}
				onchange={onlevel}
				class="mt-2"
			/>
		{/if}
		<FilterGroup
			id="mf-highlight"
			label="Sorot di peta"
			options={highlightChoices}
			value={highlight}
			onchange={(h) => (highlight = h)}
			class="mt-4"
		/>
		{#if aspects.length}
			<FilterGroup
				id="mf-aspect"
				label="Aspek"
				options={aspectChoices(aspects)}
				value={aspect}
				onchange={(a) => (aspect = a)}
				class="mt-4"
			/>
		{/if}
	</FilterMobile>
	{@render reloadError()}

	<div aria-busy={busy} class="transition-opacity {busy ? 'opacity-60' : ''}">
	{#if emptyText !== undefined}
		<section class="{card} mt-4 p-4" aria-label="Peta periode ini">
			<CardEmpty shape="map" text={emptyText} />
		</section>
	{:else}
	<!-- Peta -->
	<section class="{card} mt-4 p-4" aria-labelledby="m-map-title">
		<h2 id="m-map-title" class="text-base leading-6 font-bold">{mapTitle(aspects, aspect)}</h2>
		{#if !mapBox}
			<CardEmpty shape="map" class="mt-3 h-80" />
		{:else}
			<div class="mt-3 h-80">
				<SentimentMap
					{areas}
					view={mapBox}
					selected={regionId}
					{dimmed}
					tools={false}
					minZoom={data.sample ? 8 : 7}
					onselect={(id) => (regionId = id)}
					label="Peta sentimen daerah {area}"
				/>
			</div>
			<ul class="mt-3 flex flex-wrap gap-x-3 gap-y-1 text-xs leading-[18px] font-semibold">
				{#each legend as l (l.kind)}
					<li class="flex items-center gap-1.5">
						<span class="size-3 rounded-[3px] border border-border-strong {l.swatch}"></span>
						{l.text}
					</li>
				{/each}
			</ul>
			<p class="mt-2 text-xs leading-[18px] text-ink-muted">
				Batas wilayah BPS. Ketuk daerah untuk rinciannya; garis tebal = daerah yang dipilih.
			</p>
		{/if}
	</section>

	<!-- Rincian -->
	<section
		bind:this={detailEl}
		class="{card} mt-4 scroll-mt-[72px] p-4"
		aria-labelledby="m-detail-title"
		aria-live="polite"
	>
		<p class="text-sm leading-[22px] text-ink-muted">
			Rincian{aspect === undefined ? '' : ` · ${aspects[aspect]}`}
		</p>
		<h2 id="m-detail-title" class="text-lg leading-7 font-bold">{regionName}</h2>
		{#if stats.total === 0 && texts.length === 0}
			<CardEmpty shape="texts" class="mt-2" />
		{:else}
			{#if stats.total > 0}
				<div class="mt-3 flex items-baseline justify-between gap-3">
					<p class="text-[15px] leading-6 font-semibold">
						<span aria-hidden="true" class="text-xs {inkOf[stats.kind]}"
							>{stats.kind === 'nodata' ? SENTIMENT_LABEL.nodata.symbol : SENTIMENT_LABEL[stats.kind].symbol}</span
						>
						{stats.kind === 'nodata'
							? 'Data kurang'
							: `Perkiraan ${SENTIMENT_LABEL[stats.kind].text.toLowerCase()}`}
					</p>
					<p class="font-mono text-[28px] leading-[34px] font-semibold">
						<span class="sr-only">Skor</span>{formatScore(stats.score)}
					</p>
				</div>
				<div class="mt-3 flex items-center justify-between gap-3 text-xs leading-[18px]">
					<p class="flex gap-3 font-mono font-semibold">
						{#each counts as c (c.kind)}
							<span class={inkOf[c.kind]}
								><span aria-hidden="true" class="text-[10px]">{SENTIMENT_LABEL[c.kind].symbol}</span>
								<span class="sr-only">{SENTIMENT_LABEL[c.kind].text}</span>
								{formatNumber(c.n)}</span
							>
						{/each}
					</p>
					<p class="font-mono text-ink-muted">{formatNumber(stats.total)} teks</p>
				</div>
				{#if aspect !== undefined}
					<p class="mt-2 text-xs leading-[18px] text-ink-muted">{ASPECT_NOTE}</p>
				{/if}
			{:else}
				<p class="mt-3 text-sm leading-[22px] text-ink-muted">Belum ada teks untuk pilihan ini.</p>
			{/if}

			<h3 class="mt-4 text-[15px] leading-6 font-semibold">Contoh teks</h3>
			<ul>
				{#each shownTexts as t (t.id)}
					<li class="border-b border-border py-3 last:border-b-0">
						<p class="text-sm leading-[22px]">{t.text}</p>
						<div class="mt-1 flex items-center justify-between gap-3 text-xs leading-[18px]">
							<span class="text-ink-muted">{regionNames[t.regionId]} · {formatShortDate(t.date)}</span>
							<span class="shrink-0 font-semibold"
								><span aria-hidden="true" class="text-[10px] {inkOf[t.kind]}"
									>{SENTIMENT_LABEL[t.kind].symbol}</span
								>
								{SENTIMENT_LABEL[t.kind].text}</span
							>
						</div>
					</li>
				{:else}
					<li class="py-3 text-sm leading-[22px] text-ink-muted">
						Belum ada contoh teks untuk pilihan ini.
					</li>
				{/each}
			</ul>
		{/if}
	</section>

	<!-- Pilih daerah -->
	<section class="mt-6" aria-labelledby="m-pick-title">
		<div class="flex items-baseline justify-between gap-3">
			<h2 id="m-pick-title" class="text-base leading-6 font-bold">Pilih daerah</h2>
			{#if rows.length}
				<p class="text-sm leading-[22px] text-ink-muted">{rows.length} daerah</p>
			{/if}
		</div>
		<div class="{card} mt-2 px-4 py-1">
			{#if !rows.length}
				<CardEmpty shape="rows" class="py-2" />
			{:else}
				<ul>
					{#each rows as r (r.id)}
						{@const on = r.id === regionId}
						<li class="border-b border-border last:border-b-0">
							<button
								type="button"
								aria-pressed={on}
								onclick={() => pick(r.id)}
								class="-mx-2 flex min-h-14 w-[calc(100%+16px)] items-center justify-between gap-3 rounded-lg px-2 text-left {on
									? 'bg-brand-tint'
									: ''}"
							>
								<span>
									<span class="block text-[15px] leading-6 font-semibold">{r.name}</span>
									<span class="block text-xs leading-[18px] text-ink-muted"
										>{formatNumber(r.s.total)} teks</span
									>
								</span>
								<span class="shrink-0 font-mono text-[15px] leading-6 font-medium whitespace-nowrap">
									{#if r.s.kind === 'nodata'}
										<span class="sr-only">Data kurang,</span>
									{:else}
										<span aria-hidden="true" class="text-xs {inkOf[r.s.kind]}"
											>{SENTIMENT_LABEL[r.s.kind].symbol}</span
										>
										<span class="sr-only">{SENTIMENT_LABEL[r.s.kind].text}</span>
									{/if}
									{cellValue(r.s)}
								</span>
							</button>
						</li>
					{/each}
				</ul>
			{/if}
		</div>
	</section>
	{/if}
	</div>
</div>

<style>
	.sp-hatch-swatch {
		background: repeating-linear-gradient(45deg, var(--sp-nodata) 0 2px, var(--sp-surface) 2px 5px);
	}
</style>
