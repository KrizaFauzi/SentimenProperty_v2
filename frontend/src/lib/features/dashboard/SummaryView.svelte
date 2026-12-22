<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onDestroy, untrack } from 'svelte';
	import { classify, formatNumber, formatScore, mapKind, score, total, type MapKind } from '#lib/sentiment.js';
	import Button from '#lib/ui/Button.svelte';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import AspectCard from './AspectCard.svelte';
	import CompositionBar from './CompositionBar.svelte';
	import DashboardShell from './DashboardShell.svelte';
	import {
		aspectSearch,
		emptyFilterText,
		keepFilters,
		needsAttention,
		overallCounts,
		periodSearch,
		periodSpanLabel,
		rankRegions,
		reportCsv,
		SUMMARY_PERIODS,
		trendInsight,
		trendTitle,
		withData,
		type SummaryPeriod
	} from './dashboard';
	import RegionRanking from './RegionRanking.svelte';
	import {
		changedRef,
		isEmptyPeriod,
		latestOnly,
		loadRegionPage,
		needsFocusLoad,
		nextRankView,
		RELOAD_ERROR_TEXT,
		startRankLoad,
		type RankView,
		type SummaryData
	} from './data';
	import type { SampleText } from './sample-data';
	import ScoreBadge from './ScoreBadge.svelte';
	import SentimentMap, { type MapArea } from './SentimentMap.svelte';
	import TextList from './TextList.svelte';
	import TrendCard from './TrendCard.svelte';
	import WordCloud from './WordCloud.svelte';
	import SummaryMobile from './SummaryMobile.svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import CardEmpty from './CardEmpty.svelte';
	import FilterGroup from './FilterGroup.svelte';
	import { mapReady, regionsReady, shapesBounds } from './dashboard';
	import { highlightChoices } from '#lib/features/region-map/options.js';
	import { ASPECT_NOTE, isDimmed, type Highlight } from '#lib/features/region-map/region-map.js';

	// Isi dashboard Ringkasan saat ada data (lihat data.ts). Kartu filter sama dengan Peta Daerah:
	// periode dan aspek (URL, dihitung backend untuk semua kartu) serta sorot (peta saja). Selain itu:
	// daerah (peta/peringkat), kata (word cloud), tab sentimen dan pencarian (daftar teks). Filter
	// daerah & kata hanya menyaring daftar teks dan tetap terpasang saat periode/aspek diganti. `data`
	// berganti saat itu (SummaryPage memuat ulang), jadi semua turunan di bawah reaktif.
	let {
		data,
		period,
		aspect,
		busy = false,
		failed = false,
		onretry,
		source = '',
		pending = ''
	}: {
		data: SummaryData;
		/** Sumber label, mis. "Ditebak model v1 · F1 makro 0,72" (pipeline.ts). */
		source?: string;
		/** Dataset yang belum ikut terhitung / model yang sedang menggantikan; '' = lengkap. */
		pending?: string;
		/** Periode terpilih di URL (`?periode=`); bisa mendahului `data.period` selama memuat ulang. */
		period: SummaryPeriod;
		/** Aspek di URL (`?aspek=`), '' = semua; bisa mendahului `data.aspect` atau tidak dikenal. */
		aspect: string;
		/** Sedang memuat ulang periode lain: tampilan lama diredupkan. */
		busy?: boolean;
		/** Muat ulang terakhir gagal: `data` masih periode sebelumnya, catatan kecil tampil. */
		failed?: boolean;
		/** "Coba lagi" pada catatan gagal: muat ulang URL saat ini. */
		onretry?: () => void;
	} = $props();
	const { area, periodLabel, periodDays, sourcesLabel, mapView, regions, aspects, trend, cloudWords } =
		$derived(data);
	const { texts, unmatched, lemmatized, sample } = $derived(data);

	// HP (≤ 600px) punya susunan sendiri (SummaryMobile); hanya satu yang dirender, jadi peta
	// Leaflet desktop tidak ikut dimuat di HP. Batas = breakpoint `nav` di layout.css.
	const wide = new MediaQuery('min-width: 37.5625rem');

	/** Pilihan aspek yang tampil aktif; nama tak dikenal di URL = semua aspek (sama dengan data.ts). */
	const chosenAspect = $derived(data.aspectNames.includes(aspect) ? aspect : '');
	const aspectOptions = $derived([
		{ value: '', label: 'Semua aspek' },
		...data.aspectNames.map((a) => ({ value: a, label: a }))
	]);

	// Ganti periode/aspek: tulis `?periode=` / `?aspek=` (bawaan tanpa query), SummaryPage memuat ulang.
	function choose(key: SummaryPeriod, name: string) {
		const search = aspectSearch(periodSearch(page.url.search, key), name);
		if (search === page.url.search) return;
		// SvelteKit 3: `replace` = replaceState, `reset: false` = fokus & posisi gulir tetap
		// (pengganti keepFocus + noScroll).
		void goto(`${page.url.pathname}${search}`, { replace: true, reset: false });
	}
	const choosePeriod = (key: SummaryPeriod) => choose(key, chosenAspect);
	const chooseAspect = (name: string) => choose(period, name);

	// Periode/aspek terpilih tanpa teks (ada teks di pilihan lain): kepala + filter + satu kalimat.
	const emptyPeriod = $derived(isEmptyPeriod(data));
	const emptyText = $derived(emptyFilterText(data.period, data.aspect));
	const subtitle = $derived(
		[sample ? 'Data contoh' : '', periodLabel, data.aspect ? `Aspek ${data.aspect.toLowerCase()}` : '', sourcesLabel, source]
			.filter(Boolean)
			.join(' · ')
	);
	// `aspects` tidak ikut tersaring: saat satu aspek dipilih, kalimat tren tidak menyebut aspek lain.
	const insightAspects = $derived(data.aspect ? [] : aspects);

	// Peta memakai semua daerah (0 teks = "Belum ada data"); peringkat, "Perlu perhatian" dan
	// jumlah daerah hanya daerah yang punya teks. Angka keseluruhan ikut menghitung teks yang
	// daerahnya tidak dikenali (tidak ada di peta).
	const withRegions = $derived(withData(regions));
	const ranked = $derived(rankRegions(withRegions));
	const overall = $derived(overallCounts(regions, unmatched));
	const overallTotal = $derived(total(overall));
	const overallScore = $derived(score(overall));
	const overallKind = $derived(classify(overall));
	const attention = $derived(needsAttention(withRegions));
	const insight = $derived(trendInsight(trend, insightAspects));
	const hasTotal = $derived(overallTotal > 0);
	const mapBox = $derived(mapView ?? shapesBounds(regions));
	const hasMap = $derived(mapReady(regions) && !!mapBox);
	const regionNames = $derived(Object.fromEntries(regions.map((r) => [r.id, r.name])));

	const areas: MapArea[] = $derived(
		regions.map((r) => {
			const kind = mapKind(r.counts);
			return {
				id: r.id,
				name: r.name,
				short: r.short,
				shape: r.shape,
				kind,
				value:
					kind === 'empty'
						? 'Belum ada data'
						: kind === 'nodata'
							? `n = ${total(r.counts)}`
							: formatScore(score(r.counts)),
				labelAt: r.labelAt
			};
		})
	);

	let highlight = $state<Highlight>();
	const dimmed = $derived(areas.filter((a) => isDimmed(a.kind, highlight)).map((a) => a.id));

	let regionId = $state<string>();
	let word = $state<string>();
	let kind = $state<SampleText['kind']>();
	let query = $state('');

	// Data baru (ganti periode): lepas filter daerah/kata yang tidak ada lagi di data itu.
	// Filter dipegang di sini, jadi berlaku juga untuk SummaryMobile (bind).
	$effect(() => {
		const kept = keepFilters(untrack(() => ({ regionId, word })), data);
		regionId = kept.regionId;
		word = kept.word;
	});

	// Peringkat daerah berhalaman (10 baris), dibagi desktop & HP. Dideklarasikan SETELAH efek keepFilters
	// di atas (urutan efek = urutan deklarasi), jadi `regionId` sudah dibersihkan saat data berganti.
	const hasRegions = $derived(regionsReady(withRegions));
	let rank = $state<RankView>({ status: 'loading' });
	const rankLoader = latestOnly(loadRegionPage);
	let lastRank: [page: number, focus: string | undefined] = [1, undefined];
	onDestroy(() => rankLoader.cancel());

	function loadRank(page: number, focus?: string) {
		lastRank = [page, focus];
		rank = startRankLoad(rank);
		void rankLoader.run(data, page, focus).then(({ current, value }) => {
			if (current) rank = nextRankView(rank, value);
		});
	}
	const retryRank = () => loadRank(...lastRank);

	// Data baru (muat pertama / ganti periode): halaman 1, atau halaman daerah yang masih terpilih.
	// Membaca `data` langsung (bukan `hasRegions`): boolean yang tetap true tidak memicu ulang efek.
	// `dataChanged`: efek juga terpicu saat SummaryPage hanya mengganti `failed` (objek data sama).
	const dataChanged = changedRef<SummaryData>();
	$effect(() => {
		if (!dataChanged(data)) return;
		if (!regionsReady(withData(data.regions))) return;
		untrack(() => loadRank(1, regionId));
	});
	// Daerah dipilih di peta tetapi ada di halaman lain → pindah ke halaman daerah itu. Daerah tanpa
	// teks tidak ada di peringkat, jadi tidak perlu request.
	$effect(() => {
		const id = regionId;
		untrack(() => {
			if (rank.status !== 'ready' || !needsFocusLoad(rank, id)) return;
			if (withRegions.some((r) => r.id === id)) loadRank(rank.page.page, id);
		});
	});

	const selectedRegion = $derived(ranked.find((r) => r.id === regionId));

	function clearFilters() {
		regionId = undefined;
		word = undefined;
		kind = undefined;
		query = '';
		highlight = undefined;
		if (!sample) choose('30', '');
	}

	function downloadReport() {
		// Filter aspek aktif: daerah sudah tersaring, jadi baris aspek juga hanya aspek itu.
		const { aspect: only } = data;
		const csv = reportCsv(withRegions, only ? aspects.filter((a) => a.name === only) : aspects, {
			area,
			period: only ? `${periodLabel}, aspek ${only.toLowerCase()}` : periodLabel,
			sample
		});
		// BOM agar Excel membaca UTF-8 (tanda − dan –) dengan benar.
		const url = URL.createObjectURL(new Blob(['﻿', csv], { type: 'text/csv;charset=utf-8' }));
		const a = Object.assign(document.createElement('a'), {
			href: url,
			download: `laporan-sentimen-${area.toLowerCase().replaceAll(/[^a-z0-9]+/g, '-')}.csv`
		});
		a.click();
		URL.revokeObjectURL(url);
	}

	const card = 'rounded-xl border border-border bg-surface p-4';
	const statLabel = 'text-xs leading-[18px] font-semibold text-ink-muted';
	const statNumber = 'mt-1 font-mono text-[28px] leading-[34px] font-semibold tracking-[-0.02em]';

	// SENTIMENT_LABEL tidak punya 'empty', jadi teks "Belum ada data" ditulis di sini.
	// Data contoh tidak punya daerah 0 teks: legendanya tetap seperti sebelumnya.
	const legend: { kind: MapKind; swatch: string; text: string }[] = $derived([
		{ kind: 'neg', swatch: 'bg-neg', text: `${SENTIMENT_LABEL.neg.symbol} ${SENTIMENT_LABEL.neg.text}` },
		{ kind: 'neu', swatch: 'bg-neu', text: `${SENTIMENT_LABEL.neu.symbol} ${SENTIMENT_LABEL.neu.text}` },
		{ kind: 'pos', swatch: 'bg-pos', text: `${SENTIMENT_LABEL.pos.symbol} ${SENTIMENT_LABEL.pos.text}` },
		{ kind: 'nodata', swatch: 'sp-hatch-swatch', text: SENTIMENT_LABEL.nodata.text },
		...(sample ? [] : [{ kind: 'empty' as const, swatch: 'bg-empty', text: 'Belum ada data' }])
	]);
</script>

{#snippet menuItems(close: () => void)}
	<button
		type="button"
		class="flex h-11 w-full items-center rounded-[10px] px-3 text-left text-sm font-medium hover:bg-surface-sunken"
		onclick={() => {
			downloadReport();
			close();
		}}>Unduh laporan</button
	>
	<button
		type="button"
		class="flex h-11 w-full items-center rounded-[10px] px-3 text-left text-sm font-medium hover:bg-surface-sunken"
		onclick={() => {
			clearFilters();
			close();
		}}>Hapus semua filter</button
	>
{/snippet}

<DashboardShell active="summary" menu={emptyPeriod ? undefined : menuItems}>
	{#if !wide.current}
		<SummaryMobile
			{data}
			{source}
			{pending}
			{period}
			{busy}
			{failed}
			{onretry}
			onperiod={choosePeriod}
			aspect={chosenAspect}
			{aspectOptions}
			onaspect={chooseAspect}
			onreset={clearFilters}
			{rank}
			onrankpage={(n) => loadRank(n)}
			onrankretry={retryRank}
			bind:regionId
			bind:word
			bind:kind
			bind:query
		/>
	{:else}
	<div class="flex flex-wrap items-start justify-between gap-4">
		<div>
			<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em] nav:text-[34px] nav:leading-10">
				Ringkasan sentimen {area}
			</h1>
			<p class="mt-1 text-xs leading-[18px] text-ink-muted">{subtitle}</p>
			{#if pending}<p class="mt-1 text-xs leading-[18px] font-semibold">{pending}</p>{/if}
		</div>
		<div class="hidden gap-3 nav:flex">
			<Button onclick={clearFilters}>Hapus semua filter</Button>
			{#if !emptyPeriod}
				<Button variant="primary" onclick={downloadReport}>Unduh laporan</Button>
			{/if}
		</div>
	</div>

	<!-- Filter, susunan sama dengan Peta Daerah. Data contoh selalu 30 hari dan semua aspek: hanya sorot. -->
	<section class="{card} mt-6" aria-label="Filter ringkasan">
		<div class="flex flex-wrap gap-x-8 gap-y-4">
			{#if !sample}
				<FilterGroup
					id="f-period"
					label="Periode"
					options={SUMMARY_PERIODS.map((p) => ({ value: p.key, label: p.label }))}
					value={period}
					onchange={choosePeriod}
				/>
			{/if}
			{#if !emptyPeriod}
				<FilterGroup
					id="f-highlight"
					label="Sorot di peta"
					options={highlightChoices}
					value={highlight}
					onchange={(h) => (highlight = h)}
				/>
			{/if}
		</div>
		{#if data.aspectNames.length && (!emptyPeriod || data.aspect)}
			<FilterGroup
				id="f-aspect"
				label="Aspek"
				options={aspectOptions}
				value={chosenAspect}
				onchange={chooseAspect}
				class="mt-4"
			/>
		{/if}
		{#if failed}
			<p class="mt-2 text-xs leading-[18px] font-semibold text-neg-ink">
				<span aria-hidden="true">{RELOAD_ERROR_TEXT}</span>
				<button type="button" class="ml-1 cursor-pointer font-semibold text-brand-ink underline" onclick={onretry}>
					Coba lagi
				</button>
			</p>
		{/if}
		{#if data.aspect && !emptyPeriod}
			<p class="mt-3 text-xs leading-[18px] text-ink-muted">
				Hanya menghitung teks yang menyebut {data.aspect.toLowerCase()}, kecuali kartu Sentimen per aspek.
				{ASPECT_NOTE}
			</p>
		{/if}
	</section>

	<p class="sr-only" role="status">{busy ? 'Memuat ringkasan…' : failed ? RELOAD_ERROR_TEXT : ''}</p>
	<div aria-busy={busy} class="transition-opacity {busy ? 'opacity-60' : ''}">
	{#if emptyPeriod}
		<!-- Pilihan tanpa teks: kepala + filter tetap, isi = satu kalimat. -->
		<section class="{card} mt-6 p-6" aria-label="Ringkasan periode ini">
			<CardEmpty shape="bars" text={emptyText} />
		</section>
	{:else}
	<div class="mt-6 grid grid-cols-12 gap-4 xl:gap-6">
		<!-- Kartu angka -->
		<section class="{card} col-span-12 sm:col-span-6 xl:col-span-3" aria-label="Teks dianalisis">
			<h2 class={statLabel}>Teks dianalisis</h2>
			{#if hasTotal}
				<p class={statNumber}>{formatNumber(overallTotal)}</p>
				<p class="mt-1 text-xs leading-[18px] text-ink-muted">
					{withRegions.length} daerah · {periodSpanLabel(data.period, periodDays)}
				</p>
			{:else}
				<CardEmpty shape="stat" />
			{/if}
		</section>
		<section class="{card} col-span-12 sm:col-span-6 xl:col-span-3" aria-label="Perkiraan skor sentimen">
			<h2 class={statLabel}>Perkiraan skor sentimen</h2>
			{#if hasTotal}
				<p class={statNumber}>{formatScore(overallScore)}</p>
				<ScoreBadge kind={overallKind} class="mt-1"
					>{SENTIMENT_LABEL[overallKind].text} · dari {formatNumber(overallTotal)} teks</ScoreBadge
				>
			{:else}
				<CardEmpty shape="stat" />
			{/if}
		</section>
		<section class="{card} col-span-12 sm:col-span-6 xl:col-span-3" aria-label="Distribusi sentimen">
			<h2 class={statLabel}>Distribusi sentimen</h2>
			{#if hasTotal}
				<CompositionBar counts={overall} class="mt-3" />
			{:else}
				<CardEmpty shape="bar" />
			{/if}
		</section>
		<!-- Kartu tetap di tempat walau tidak ada daerah negatif (kerangka pucat). -->
		<section class="{card} col-span-12 sm:col-span-6 xl:col-span-3" aria-label="Perlu perhatian">
			<h2 class={statLabel}>Perlu perhatian</h2>
			{#if attention}
				<p class={statNumber}>{formatScore(attention.score)}</p>
				<ScoreBadge kind="neg" class="mt-1"
					>{attention.name} · {formatNumber(attention.total)} teks</ScoreBadge
				>
			{:else}
				<CardEmpty shape="stat" />
			{/if}
		</section>

		<!-- Peta + peringkat -->
		<section
			class="{card} col-span-12 flex min-h-[460px] flex-col nav:min-h-[620px] xl:col-span-9"
			aria-labelledby="map-title"
		>
			<div class="flex flex-wrap items-center justify-between gap-3">
				<h2 id="map-title" class="text-base leading-6 font-bold">
					Peta sentimen daerah{data.aspect ? ` · ${data.aspect}` : ''}
				</h2>
				{#if hasMap}
				<ul class="flex flex-wrap gap-x-4 gap-y-1 text-xs leading-[18px] font-medium">
					{#each legend as l (l.kind)}
						<li class="flex items-center gap-1.5">
							<span class="size-3.5 rounded-[3px] border border-border-strong {l.swatch}"></span>
							{l.text}
						</li>
					{/each}
				</ul>
				{/if}
			</div>
			<div class="mt-4 flex flex-1 flex-col">
				{#if !hasMap}
					<CardEmpty shape="map" class="flex-1" />
				{:else}
				<SentimentMap
					{areas}
					view={mapBox!}
					selected={regionId}
					{dimmed}
					onselect={(id) => (regionId = id)}
					label="Peta sentimen daerah {area}"
					minZoom={data.sample ? 10 : 7}
				/>
				{/if}
			</div>
			<div class="mt-3 min-h-[18px] text-xs leading-[18px] text-ink-muted" aria-live="polite">
				{#if !hasMap}
					<!-- Peta kosong: tidak ada yang bisa diklik. -->
				{:else if selectedRegion}
					<span class="font-semibold text-ink">{selectedRegion.name}</span>
					· {formatNumber(selectedRegion.total)} teks ·
					{SENTIMENT_LABEL[selectedRegion.kind].text}
					{selectedRegion.kind === 'nodata' ? '' : `(${formatScore(selectedRegion.score)})`}
					· daftar teks disaring ke daerah ini. Klik lagi untuk melepas.
				{:else if data.sample}
					Batas wilayah BPS; Surabaya dibagi 5 wilayah kota. Klik daerah untuk melihat rincian dan
					menyaring daftar teks.
				{:else}
					Batas wilayah BPS, kabupaten/kota {area}. Klik daerah untuk melihat rincian dan menyaring
					daftar teks.
				{/if}
			</div>
		</section>
		<div class="col-span-12 xl:col-span-3">
			<RegionRanking
				{hasRegions}
				{rank}
				selected={regionId}
				onselect={(id) => (regionId = id)}
				onpage={(n) => loadRank(n)}
				onretry={retryRank}
			/>
		</div>

		<!-- Word cloud + tren -->
		<div class="col-span-12 grid lg:col-span-7">
			<WordCloud words={cloudWords} {lemmatized} selected={word} onselect={(w) => (word = w)} />
		</div>
		<div class="col-span-12 grid lg:col-span-5">
			<TrendCard periods={trend} {insight} title={trendTitle(data.period, periodDays)} />
		</div>

		<!-- Daftar teks + aspek -->
		<!-- Layar lebar: tinggi baris mengikuti kartu aspek; daftar teks mengisi tinggi itu
		     (absolute) dan menggulir di dalam, agar tidak ada ruang kosong di bawah kartu aspek. -->
		<div class="col-span-12 lg:relative lg:col-span-7">
			<TextList
				class="lg:absolute lg:inset-0"
				{texts}
				{regionNames}
				{lemmatized}
				{regionId}
				{word}
				totalTexts={sample ? undefined : overallTotal}
				bind:kind
				bind:query
				onclearregion={() => (regionId = undefined)}
				onclearword={() => (word = undefined)}
			/>
		</div>
		<div class="col-span-12 lg:col-span-5">
			<AspectCard {aspects} texts={data.aspectTexts} />
		</div>
	</div>
	{/if}
	</div>
	{/if}
</DashboardShell>

<style>
	.sp-hatch-swatch {
		background: repeating-linear-gradient(
			45deg,
			var(--sp-nodata) 0 2px,
			var(--sp-surface) 2px 5px
		);
	}
</style>
