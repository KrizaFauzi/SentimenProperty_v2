<script lang="ts">
	import { links } from '#lib/links.js';
	import { formatNumber } from '#lib/sentiment.js';
	import Button from '#lib/ui/Button.svelte';
	import Select from '#lib/ui/Select.svelte';
	import Switch from '#lib/ui/Switch.svelte';
	import CompositionBar from '#lib/features/dashboard/CompositionBar.svelte';
	import ScoreBadge from '#lib/features/dashboard/ScoreBadge.svelte';
	import PreprocessPreview from './PreprocessPreview.svelte';
	import TrainingResult from './TrainingResult.svelte';
	import { PREPROCESS_STEPS } from './training';
	import type { ViewProps } from './view';

	// Susunan desktop halaman Training (4 kartu + pratinjau). State milik TrainingSample / TrainingLive.
	let {
		datasetOptions,
		datasetId = $bindable(),
		runOptions,
		runId = $bindable(),
		libraryOptions,
		libraryId = $bindable(),
		algorithmOptions,
		algorithmId = $bindable(),
		settings = $bindable(),
		locked,
		canStart,
		hasData,
		rows,
		parts,
		counts,
		hasRegion,
		previewItems,
		previewState,
		onmore,
		version,
		steps,
		progress,
		running,
		statusText,
		startLabel,
		onstart,
		oncancel,
		result,
		resultDescription,
		prototype
	}: ViewProps = $props();

	const card = 'rounded-xl border border-border bg-surface p-4';
	const fieldLabel = 'block text-xs leading-[18px] font-medium text-ink-muted';
	const selectClass = 'mt-1 bg-surface aria-disabled:bg-surface-sunken';
	const stepMark = { pending: '○', active: '●', done: '✓' } as const;
	const stepWord = { pending: 'belum', active: 'berjalan', done: 'selesai' } as const;
</script>

<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em] nav:text-[34px] nav:leading-10">
	Training
</h1>
{#if prototype}
	<p class="mt-1 text-xs leading-[18px] font-medium text-ink-muted">
		Prototipe: proses training disimulasikan dan semua angka hanya contoh.
	</p>
{/if}

<div class="mt-6 grid grid-cols-[minmax(0,1fr)] gap-6 lg:grid-cols-2">
	<!-- 1. Data dan algoritma -->
	<section class={card} aria-labelledby="data-title">
		<h2 id="data-title" class="text-base leading-6 font-bold">1. Data dan algoritma</h2>

		<p id="dataset-label" class="{fieldLabel} mt-4">Dataset</p>
		<Select
			id="dataset"
			labelledby="dataset-label"
			options={datasetOptions}
			bind:value={datasetId}
			disabled={locked || !hasData}
			placeholder="Belum ada dataset"
			class={selectClass}
		/>

		{#if runOptions}
			<p id="run-label" class="{fieldLabel} mt-4">Hasil anotasi</p>
			<Select
				id="run"
				labelledby="run-label"
				options={runOptions}
				bind:value={runId}
				disabled={locked || !runOptions.length}
				placeholder="Belum ada hasil anotasi"
				class={selectClass}
			/>
		{/if}

		{#if !hasData}
			<p class="mt-3 text-xs leading-[18px] font-medium text-ink-muted">
				Unggah dataset dulu di
				<a href={links.uploadDataset} class="font-semibold text-brand-ink underline underline-offset-2"
					>Model &amp; Dataset</a
				>.
			</p>
		{:else if counts}
			<p class="mt-3 text-xs leading-[18px] font-medium text-ink-muted">
				{formatNumber(rows)} baris · {formatNumber(parts.train)} latih, {formatNumber(parts.test)} uji (80:20)
			</p>
			<CompositionBar {counts} legend={false} class="mt-3" />
			<ul class="mt-3 flex flex-wrap gap-2" aria-label="Jumlah baris per label">
				<li><ScoreBadge kind="neg" class="h-6">{formatNumber(counts.neg)}</ScoreBadge></li>
				<li><ScoreBadge kind="neu" class="h-6">{formatNumber(counts.neu)}</ScoreBadge></li>
				<li><ScoreBadge kind="pos" class="h-6">{formatNumber(counts.pos)}</ScoreBadge></li>
			</ul>
			<p class="mt-3 text-xs leading-[18px] font-medium">
				{#if hasRegion}
					<span aria-hidden="true">✓</span> Ada kolom daerah, bisa dipetakan
				{:else}
					<span aria-hidden="true">✕</span> Tidak ada kolom daerah, hasilnya tidak bisa dipetakan
				{/if}
			</p>
		{/if}

		<p id="algorithm-label" class="{fieldLabel} mt-4">Algoritma</p>
		<Select
			id="algorithm"
			labelledby="algorithm-label"
			options={algorithmOptions}
			bind:value={algorithmId}
			disabled={locked || !algorithmOptions.length}
			placeholder="Belum ada algoritma"
			class={selectClass}
		/>
	</section>

	<!-- 2. Preprocessing -->
	<section class={card} aria-labelledby="pre-title">
		<h2 id="pre-title" class="text-base leading-6 font-bold">2. Preprocessing</h2>
		{#if libraryOptions}
			<p id="library-label" class="{fieldLabel} mt-4">Pustaka bahasa</p>
			<Select
				id="library"
				labelledby="library-label"
				options={libraryOptions}
				bind:value={libraryId}
				disabled={locked || !libraryOptions.length}
				placeholder="Belum ada pustaka"
				class={selectClass}
			/>
		{/if}
		<p class="mt-3 text-xs leading-[18px] font-medium text-ink-muted">Dijalankan berurutan dari atas ke bawah</p>
		<ol class="mt-2">
			{#each PREPROCESS_STEPS as s (s.id)}
				<li class="flex items-center justify-between gap-4 border-b border-border py-3">
					<div>
						<p id="pre-{s.id}" class="text-sm leading-[22px] font-medium">{s.label}</p>
						<p id="pre-{s.id}-hint" class="text-xs leading-[18px] text-ink-muted">{s.hint}</p>
					</div>
					<Switch
						bind:checked={settings[s.id]}
						disabled={locked}
						labelledby="pre-{s.id}"
						describedby="pre-{s.id}-hint"
					/>
				</li>
			{/each}
		</ol>
	</section>

	<!-- 3. Training -->
	<section class={card} aria-labelledby="train-title">
		<div class="flex items-center justify-between gap-4">
			<h2 id="train-title" class="text-base leading-6 font-bold">3. Training model {version ? `v${version}` : 'baru'}</h2>
			{#if running}
				<Button onclick={oncancel}>Batalkan</Button>
			{:else}
				<Button variant="primary" disabled={!canStart} onclick={onstart}>{startLabel}</Button>
			{/if}
		</div>

		<div
			role="progressbar"
			aria-label="Kemajuan training"
			aria-valuemin={0}
			aria-valuemax={100}
			aria-valuenow={Math.round(progress * 100)}
			class="mt-4 h-2 overflow-hidden rounded-full bg-surface-sunken"
		>
			<div class="h-full rounded-full bg-brand" style:width="{progress * 100}%"></div>
		</div>

		<ol class="mt-4 grid gap-1">
			{#each steps as s (s.label)}
				<li
					class="text-sm leading-[22px] {s.state === 'pending'
						? 'text-ink-muted'
						: s.state === 'active'
							? 'font-semibold text-brand-ink'
							: 'text-ink'}"
				>
					<span aria-hidden="true" class="inline-block w-4">{stepMark[s.state]}</span>{s.label}
					<span class="sr-only">({stepWord[s.state]})</span>
				</li>
			{/each}
		</ol>
		<p class="mt-4 text-sm leading-[22px] font-semibold" role="status">{statusText}</p>
	</section>

	<PreprocessPreview items={previewItems} state={previewState} {onmore} />

	<div class="lg:col-span-2">
		<TrainingResult {result} description={resultDescription} simulated={prototype} />
	</div>
</div>
