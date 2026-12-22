<script lang="ts">
	import { tick } from 'svelte';
	import type { Dataset } from '#lib/api.js';
	import { formatNumber } from '#lib/sentiment.js';
	import NextStep from '#lib/features/dashboard/NextStep.svelte';
	import { links } from '#lib/links.js';
	import { formatMetric } from '#lib/features/training/training.js';
	import ConfusionMatrix from './ConfusionMatrix.svelte';
	import DatasetList from './DatasetList.svelte';
	import HfModels from './HfModels.svelte';
	import MetricCompare from './MetricCompare.svelte';
	import UploadDataset from './UploadDataset.svelte';
	import type { Activation } from './live';
	import { AS_OF } from './sample-data';
	import {
		compareNote,
		datasetSummary,
		formatDate,
		type Comparison,
		type DatasetItem,
		type Metrics,
		type ModelVersion
	} from './models';

	// Model & Dataset versi HP (mockup "HP — Model & Dataset"): kartu model aktif, segmen Versi model /
	// Dataset, daftar versi (ketuk = rincian), lalu Rincian: matriks konfusi + metrik. State milik ModelsView, yang
	// hanya merender komponen ini bila sudah ada dataset.
	let {
		models,
		datasets,
		metrics,
		summary,
		active,
		selected,
		comparison,
		sample,
		activating,
		activation,
		activateError,
		armed,
		warnings,
		ondisarm,
		onrepredict,
		tab = $bindable(),
		upload = $bindable(),
		onselect,
		onactivate,
		onuploaded,
		onremove
	}: {
		models: ModelVersion[];
		datasets: DatasetItem[];
		metrics: Map<number, Metrics>;
		summary: ReturnType<typeof datasetSummary>;
		active?: ModelVersion;
		selected?: ModelVersion;
		comparison?: Comparison;
		/** Data yang tampil adalah data contoh (dev `?contoh`): sebutkan di subjudul. */
		sample: boolean;
		/** Versi yang sedang diaktifkan (semua tombol Aktifkan nonaktif). */
		activating?: number;
		/** Versi yang sedang menebak semua dataset sebelum menjadi aktif. */
		activation?: Activation;
		activateError: string;
		/** Versi yang peringatannya sedang tampil: tombolnya menunggu ketukan kedua. */
		armed?: number;
		/** Versi → peringatan label yang kurang dikenali; '' = tidak ada. */
		warnings: Map<number, string>;
		ondisarm: () => void;
		onrepredict?: () => void;
		tab: 'versi' | 'dataset';
		upload?: UploadDataset;
		onselect: (version: number) => void;
		onactivate: (version: number) => void;
		onuploaded: (d: Dataset) => void;
		onremove?: (id: string) => Promise<void>;
	} = $props();

	const tabs = [
		{ id: 'versi', label: 'Versi model' },
		{ id: 'dataset', label: 'Dataset' }
	] as const;
	const tabEls: HTMLButtonElement[] = [];
	function onTabKey(e: KeyboardEvent, i: number) {
		const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
		if (!step) return;
		e.preventDefault();
		const next = (i + step + tabs.length) % tabs.length;
		tab = tabs[next].id;
		tabEls[next]?.focus();
	}

	let detailEl = $state<HTMLElement>();
	async function select(version: number) {
		onselect(version);
		await tick();
		// Rincian ada di bawah daftar: gulir ke sana tanpa animasi (aturan Motion).
		detailEl?.scrollIntoView({ block: 'start' });
	}

	const card = 'rounded-2xl border border-border bg-surface p-4';
	const bigNumber = 'font-mono text-[28px] leading-[34px] font-semibold tracking-[-0.02em]';
	const small = 'text-xs leading-[18px] text-ink-muted';
</script>

<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em]">Model &amp; Dataset</h1>
{#if sample}
	<p class="mt-1 text-sm leading-[22px] text-ink-muted">Data contoh · per {formatDate(AS_OF)} · angka ilustrasi</p>
{/if}

<!-- Model aktif + angka dataset -->
<section class="{card} mt-4" aria-label="Model aktif">
	{#if active}
		{@const m = metrics.get(active.version)!}
		<div class="flex items-start justify-between gap-4">
			<div class="min-w-0">
				<h2 class="text-sm leading-[22px] font-medium text-ink-muted">Model aktif</h2>
				<p class={bigNumber}>v{active.version}</p>
				<p class="{small} mt-1 font-semibold">{active.algorithm} · lemma: {active.lemmatize ? 'Ya' : 'Tidak'}</p>
			</div>
			<div class="shrink-0 text-right">
				<p class="text-sm leading-[22px] font-medium text-ink-muted">F1 makro</p>
				<p class={bigNumber}>{formatMetric(m.f1)}</p>
				<p class="{small} mt-1 font-semibold">{formatNumber(m.test)} baris uji</p>
			</div>
		</div>
	{:else}
		<h2 class="text-sm leading-[22px] font-medium text-ink-muted">Model aktif</h2>
		<p class={bigNumber}>–</p>
		<p class="{small} mt-1 font-semibold">{models.length ? 'Belum ada yang diaktifkan' : 'Belum ada model'}</p>
	{/if}
	<dl class="mt-4 grid grid-cols-3 gap-3 border-t border-border pt-3">
		{#each [{ n: summary.count, label: 'dataset' }, { n: summary.mappable, label: 'bisa dipetakan' }, { n: summary.rows, label: 'total baris' }] as s (s.label)}
			<div class="flex flex-col-reverse">
				<dt class={small}>{s.label}</dt>
				<dd class="font-mono text-sm leading-5 font-semibold">{formatNumber(s.n)}</dd>
			</div>
		{/each}
	</dl>
</section>

<!-- Segmen Versi model / Dataset -->
<div
	role="tablist"
	aria-label="Isi halaman"
	class="mt-4 grid grid-cols-2 gap-1 rounded-2xl border border-border bg-surface-sunken p-1"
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
	{#if tab === 'versi'}
		{#if models.length === 0}
			<NextStep
				icon="sliders"
				title="Belum ada model terlatih"
				text="Latih model pertama dari dataset berlabel di Training. Versi model muncul di sini setelahnya."
				href={links.training}
				action="Ke Training"
			/>
		{:else}
			<p class="{small} mb-3">
				Saat diaktifkan, model menebak semua dataset dulu, lalu hasilnya tampil di Ringkasan dan Peta Daerah.
			</p>
			{#if activateError}
				<p class="mb-3 text-xs leading-[18px] font-semibold text-neg-ink">{activateError}</p>
			{/if}
			<ul class="grid gap-3" aria-label="Riwayat versi model">
				{#each models as v (v.version)}
					{@const m = metrics.get(v.version)!}
					{@const isActive = v.version === active?.version}
					{@const isSelected = v.version === selected?.version}
					{@const isArmed = armed === v.version}
					<li
						class="flex flex-wrap items-center gap-2 rounded-2xl bg-surface p-3 {isSelected
							? 'border-2 border-ink'
							: 'border border-border'}"
					>
						<button
							type="button"
							aria-pressed={isSelected}
							onclick={() => select(v.version)}
							class="flex min-h-11 min-w-0 flex-1 items-center gap-3 rounded-lg text-left"
						>
							<span
								class="flex size-11 shrink-0 items-center justify-center rounded-xl bg-surface-sunken font-mono text-sm font-semibold"
								>v{v.version}</span
							>
							<span class="min-w-0 flex-1">
								<span class="block text-sm leading-5 font-bold">{v.algorithm}</span>
								<span class="{small} block">{formatDate(v.trained)} · lemma {v.lemmatize ? 'Ya' : 'Tidak'}</span>
							</span>
							<span class="shrink-0 text-right">
								<span class="block font-mono text-sm leading-5 font-semibold">{formatMetric(m.f1)}</span>
								<span class="block text-[11px] leading-4 text-ink-muted">F1</span>
							</span>
						</button>
						{#if isActive}
							<span class="w-[84px] shrink-0 text-center text-sm leading-5 font-semibold text-brand-ink">Aktif</span>
						{:else if activation?.version === v.version}
							<span class="w-[84px] shrink-0 text-center text-xs leading-[18px] font-semibold"
								>Menebak… {activation.progress}%</span
							>
						{:else}
							<button
								type="button"
								aria-label={isArmed ? `Tetap aktifkan v${v.version}` : `Aktifkan v${v.version}`}
								disabled={activating !== undefined}
								onclick={() => onactivate(v.version)}
								onblur={() => isArmed && ondisarm()}
								onkeydown={(e) => e.key === 'Escape' && isArmed && ondisarm()}
								class="inline-flex h-11 w-[84px] shrink-0 items-center justify-center rounded-full border text-sm leading-5 font-semibold disabled:cursor-not-allowed disabled:border-border disabled:bg-surface-sunken disabled:text-ink-muted {isArmed
									? 'border-brand bg-brand text-on-brand'
									: 'border-border-strong bg-surface text-ink hover:bg-surface-sunken'}"
								>{isArmed ? 'Tetap' : 'Aktifkan'}</button
							>
						{/if}
						{#if isArmed}
							<p class="w-full text-xs leading-[18px] font-semibold text-neg-ink">
								{warnings.get(v.version)} Ketuk Tetap untuk melanjutkan.
							</p>
						{/if}
					</li>
				{/each}
			</ul>

			{#if selected && comparison}
				{@const m = metrics.get(selected.version)!}
				<section
					bind:this={detailEl}
					class="{card} mt-3 scroll-mt-20"
					aria-labelledby="m-detail-title"
					aria-live="polite"
				>
					<div class="flex items-baseline justify-between gap-4">
						<h2 id="m-detail-title" class="text-lg leading-7 font-bold">Rincian v{selected.version}</h2>
						<p class="text-sm leading-[22px] text-ink-muted">{formatNumber(m.test)} baris uji</p>
					</div>
					<p class="{small} mt-1 wrap-anywhere">
						Matriks konfusi · {selected.source} · kotak tebal = tebakan benar
					</p>
					<div class="mt-3">
						<ConfusionMatrix
							layout="grid"
							confusion={selected.confusion}
							caption="Matriks konfusi v{selected.version}: baris = label asli, kolom = tebakan model"
						/>
					</div>
					<p class="mt-4 text-sm leading-[22px]">{compareNote(selected, comparison, active?.version)}</p>
					<div class="mt-1">
						<MetricCompare
							metrics={m}
							{comparison}
							version={selected.version}
							activeVersion={active?.version}
							size="sm"
						/>
					</div>
				</section>
			{/if}
		{/if}
	{:else}
		<div class="grid gap-3">
			<section class={card} aria-labelledby="m-datasets-title">
				<h2 id="m-datasets-title" class="text-base leading-6 font-bold">Dataset</h2>
				<div class="mt-3">
					<DatasetList {datasets} {models} activeVersion={active?.version} {onremove} {onrepredict} />
				</div>
			</section>
			<UploadDataset id="m-unggah" bind:this={upload} {onuploaded} />
			<HfModels id="m-model-hf" />
		</div>
	{/if}
</div>
