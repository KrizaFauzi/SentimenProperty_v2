<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { formatNumber, mapKind, MIN_TEXTS, total } from '#lib/sentiment.js';
	import Button from '#lib/ui/Button.svelte';
	import CardEmpty from '#lib/features/dashboard/CardEmpty.svelte';
	import DashboardShell from '#lib/features/dashboard/DashboardShell.svelte';
	import {
		emptyPeriodText,
		mapReady,
		parsePeriod,
		periodSearch,
		shapesBounds,
		type SummaryPeriod
	} from '#lib/features/dashboard/dashboard.js';
	import { changedRef, RELOAD_ERROR_TEXT } from '#lib/features/dashboard/data.js';
	import SentimentMap, { type MapArea } from '#lib/features/dashboard/SentimentMap.svelte';
	import { untrack } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import AspectMatrix from './AspectMatrix.svelte';
	import FilterGroup from '#lib/features/dashboard/FilterGroup.svelte';
	import { aspectChoices, highlightChoices, legend, levelChoices } from './options';
	import RegionMapMobile from './RegionMapMobile.svelte';
	import { isEmptyPeriod, keepRegion, showLevels, type RegionMapData } from './data';
	import RegionDetail from './RegionDetail.svelte';
	import {
		areaCounts,
		cellValue,
		isDimmed,
		mainShapes,
		mapTitle,
		regionCounts,
		scored,
		type Highlight,
		type Level
	} from './region-map';

	// Isi halaman Peta Daerah saat ada data (lihat data.ts). Filter: periode, tingkat, sorot,
	// aspek; pilihan daerah dari peta atau tabel. Tingkat dan aspek hanya tampil bila datanya ada.
	// Ganti periode: data sungguhan lewat URL (RegionMapPage memuat ulang), data contoh di browser.
	let {
		data,
		period,
		busy,
		failed,
		onretry,
		source = '',
		pending = ''
	}: {
		data: RegionMapData;
		/** Sumber label, mis. "Ditebak model v1 · F1 makro 0,72" (dashboard/pipeline.ts). */
		source?: string;
		/** Dataset yang belum ikut terhitung / model yang sedang menggantikan; '' = lengkap. */
		pending?: string;
		/** Periode terpilih di URL; selama memuat ulang bisa berbeda dari `data.period`. */
		period: SummaryPeriod;
		busy: boolean;
		failed: boolean;
		onretry: () => void;
	} = $props();
	const { area, periods, aspects, levels, mapView } = $derived(data);

	// HP (≤ 600px) punya susunan sendiri (RegionMapMobile); hanya satu yang dirender, jadi hanya
	// satu peta Leaflet. Batas = breakpoint `nav` di layout.css. State filter tetap di sini.
	const wide = new MediaQuery('min-width: 37.5625rem');

	let samplePeriod = $state<string>();
	let level = $state<Level>('wilayah');
	let highlight = $state<Highlight>();
	let aspect = $state<number>();
	let regionId = $state<string>();

	/** Periode yang angkanya sedang tampil. */
	const shown = $derived(data.sample ? (samplePeriod ?? data.period) : data.period);
	/** Tombol periode yang aktif: langsung berpindah walau data barunya masih dimuat. */
	const chosen = $derived(data.sample ? shown : period);

	/** Terisi = periode yang tampil tanpa teks: isi halaman diganti kalimat ini. */
	const emptyText = $derived(
		isEmptyPeriod(data) ? (emptyPeriodText(parsePeriod(data.period)) ?? '') : undefined
	);
	const withLevels = $derived(showLevels(data));
	const withAspects = $derived(aspects.length > 0 && emptyText === undefined);
	const current = $derived(levels[level]);
	const table = $derived(current.cells[shown] ?? {});
	/** Baris tabel daerah × aspek: hanya daerah yang punya teks di periode ini. */
	const matrixRegions = $derived(current.regions.filter((r) => total(regionCounts(table, r.id)) > 0));
	const unmatched = $derived(total(data.unmatched));
	const subtitle = $derived(
		[
			data.sample ? 'Data contoh' : '',
			data.periodLabels[shown] ?? '',
			`${formatNumber(total(areaCounts(table)))} teks`,
			unmatched ? `${formatNumber(unmatched)} teks tanpa daerah dikenali` : '',
			source
		]
			.filter(Boolean)
			.join(' · ')
	);
	const regionNames = $derived(
		Object.fromEntries(Object.values(levels).flatMap((l) => l.regions.map((r) => [r.id, r.name])))
	);

	const allBox = $derived(shapesBounds(mainShapes(current.regions)));
	const mapBox = $derived(mapView ?? allBox);
	const hasMap = $derived(mapReady(current.regions) && !!mapBox);

	// Isi peta hanya berubah saat periode/tingkat/aspek berubah; sorot & pilihan tidak menggambar ulang.
	const areas: MapArea[] = $derived(
		current.regions.map((r) => {
			const s = scored(regionCounts(table, r.id, aspect));
			return { ...r, kind: mapKind(s.counts), value: cellValue(s) };
		})
	);
	const dimmed = $derived(areas.filter((a) => isDimmed(a.kind, highlight)).map((a) => a.id));

	const selected = $derived(current.regions.find((r) => r.id === regionId));
	const detailStats = $derived(
		scored(regionId ? regionCounts(table, regionId, aspect) : areaCounts(table, aspect))
	);
	// Tanpa data di tingkat ini, contoh teks ikut kosong agar rincian tidak bertentangan.
	const detailTexts = $derived(
		current.regions.length
			? data.texts({ period: shown, regionId, aspect: aspect === undefined ? undefined : aspects[aspect] })
			: []
	);
	// Daftar "Pilih daerah" (HP): hanya daerah yang punya teks; nilai mengikuti aspek aktif.
	const regionRows = $derived(
		current.regions
			.filter((r) => total(regionCounts(table, r.id)) > 0)
			.map((r) => ({ id: r.id, name: r.name, s: scored(regionCounts(table, r.id, aspect)) }))
	);

	// Data baru (ganti periode): lepas daerah yang tidak lagi punya teks. Efek juga terpicu saat
	// RegionMapPage hanya mengganti `failed` (objek data sama), jadi dijaga `changedRef`.
	const dataChanged = changedRef<RegionMapData>();
	$effect(() => {
		if (!dataChanged(data)) return;
		regionId = keepRegion(data, untrack(() => regionId));
	});

	function choosePeriod(key: string) {
		if (data.sample) samplePeriod = key;
		else if (key !== period)
			void goto(`${page.url.pathname}${periodSearch(page.url.search, key as SummaryPeriod)}`, {
				replace: true,
				reset: false
			});
	}

	function chooseLevel(id: Level) {
		level = id;
		regionId = undefined;
	}

	function reset() {
		choosePeriod(data.sample ? data.period : '30');
		level = 'wilayah';
		highlight = undefined;
		aspect = undefined;
		regionId = undefined;
	}

	const card = 'rounded-xl border border-border bg-surface p-4';
</script>

{#snippet menuItems(close: () => void)}
	<button
		type="button"
		class="flex h-11 w-full items-center rounded-[10px] px-3 text-left text-sm font-medium hover:bg-surface-sunken"
		onclick={() => {
			reset();
			close();
		}}>Atur ulang filter</button
	>
{/snippet}

{#snippet reloadError()}
	{#if failed}
		<p class="mt-2 text-xs leading-[18px] font-semibold text-neg-ink">
			<span aria-hidden="true">{RELOAD_ERROR_TEXT}</span>
			<button type="button" class="ml-1 cursor-pointer font-semibold text-brand-ink underline" onclick={onretry}>
				Coba lagi
			</button>
		</p>
	{/if}
{/snippet}

<DashboardShell active="map" menu={menuItems}>
	<p class="sr-only" role="status">{busy ? 'Memuat peta daerah…' : failed ? RELOAD_ERROR_TEXT : ''}</p>
	{#if !wide.current}
		<RegionMapMobile
			{data}
			{subtitle}
			{pending}
			{busy}
			{reloadError}
			{emptyText}
			{withLevels}
			{areas}
			{dimmed}
			mapBox={hasMap ? allBox : undefined}
			regionName={selected?.name ?? area}
			stats={detailStats}
			texts={detailTexts}
			rows={regionRows}
			{regionNames}
			period={chosen}
			onperiod={choosePeriod}
			{level}
			onlevel={chooseLevel}
			bind:highlight
			bind:aspect
			bind:regionId
			onreset={reset}
		/>
	{:else}
	<div class="flex flex-wrap items-start justify-between gap-4">
		<div>
			<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em] nav:text-[34px] nav:leading-10">
				Peta Daerah
			</h1>
			<p class="mt-1 text-xs leading-[18px] text-ink-muted">{subtitle}</p>
			{#if pending}<p class="mt-1 text-xs leading-[18px] font-semibold">{pending}</p>{/if}
		</div>
		<Button class="hidden nav:inline-flex" onclick={reset}>Atur ulang filter</Button>
	</div>

	<!-- Filter -->
	<section class="{card} mt-6" aria-label="Filter peta">
		<div class="flex flex-wrap gap-x-8 gap-y-4">
			<FilterGroup
				id="f-period"
				label="Periode"
				options={periods.map((p) => ({ value: p.key, label: p.label }))}
				value={chosen}
				onchange={choosePeriod}
			/>
			{#if withLevels}
				<FilterGroup id="f-level" label="Tingkat" options={levelChoices} value={level} onchange={chooseLevel} />
			{/if}
			{#if emptyText === undefined}
				<FilterGroup
					id="f-highlight"
					label="Sorot di peta"
					options={highlightChoices}
					value={highlight}
					onchange={(h) => (highlight = h)}
				/>
			{/if}
		</div>
		{#if withAspects}
			<FilterGroup
				id="f-aspect"
				label="Aspek"
				options={aspectChoices(aspects)}
				value={aspect}
				onchange={(a) => (aspect = a)}
				class="mt-4"
			/>
		{/if}
		{@render reloadError()}
	</section>

	<div aria-busy={busy} class="transition-opacity {busy ? 'opacity-60' : ''}">
	{#if emptyText !== undefined}
		<!-- Periode terpilih tanpa teks: kepala + filter periode tetap, isi = satu kalimat. -->
		<section class="{card} mt-6" aria-label="Peta periode ini">
			<CardEmpty shape="map" text={emptyText} />
		</section>
	{:else}
	<div class="mt-6 grid gap-6 lg:grid-cols-[minmax(0,1fr)_320px] lg:items-start">
		<!-- Peta -->
		<section class="{card} flex flex-col" aria-labelledby="map-title">
			<div class="flex flex-wrap items-center justify-between gap-3">
				<h2 id="map-title" class="text-base leading-6 font-bold">{mapTitle(aspects, aspect)}</h2>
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
			<div class="mt-4 flex h-[520px] flex-col">
				{#if !hasMap}
					<CardEmpty shape="map" class="flex-1" />
				{:else}
					<SentimentMap
						{areas}
						view={mapBox!}
						selected={regionId}
						{dimmed}
						minZoom={data.sample ? 10 : 7}
						onselect={(id) => (regionId = id)}
						label="Peta sentimen daerah {area}"
					/>
				{/if}
			</div>
			{#if hasMap}
				<p class="mt-3 text-xs leading-[18px] text-ink-muted">
					{data.sample
						? 'Batas wilayah BPS; Surabaya dibagi 5 wilayah kota.'
						: `Batas wilayah BPS, kabupaten/kota ${area}.`}
					Skor = (positif − negatif) / total. Di bawah {MIN_TEXTS} teks: data kurang. Klik daerah untuk
					rinciannya, klik lagi untuk melepas.
				</p>
			{/if}
		</section>

		<RegionDetail
			name={selected?.name ?? area}
			aspect={aspect === undefined ? undefined : aspects[aspect]}
			stats={detailStats}
			texts={detailTexts}
			{regionNames}
		/>
	</div>

	{#if withAspects}
		<div class="mt-6">
			<AspectMatrix
				regions={matrixRegions}
				{aspects}
				noAspect={data.noAspect}
				texts={total(areaCounts(table))}
				{table}
				{regionId}
				{aspect}
				onselect={(r, a) => {
					regionId = r;
					aspect = a;
				}}
			/>
		</div>
	{/if}
	{/if}
	</div>
	{/if}
</DashboardShell>

<style>
	.sp-hatch-swatch {
		background: repeating-linear-gradient(45deg, var(--sp-nodata) 0 2px, var(--sp-surface) 2px 5px);
	}
</style>
