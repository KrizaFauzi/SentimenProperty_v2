<script lang="ts">
	import { links } from '#lib/links.js';
	import { formatNumber } from '#lib/sentiment.js';
	import Button from '#lib/ui/Button.svelte';
	import Select from '#lib/ui/Select.svelte';
	import { LABEL_CHOICES, type LabelChoice } from './label-map';

	// Kartu "1. Dataset dan model": pilih dataset & model Hugging Face, atur pemetaan label model ke
	// sentimen, lalu jalankan anotasi. State milik halaman (AnnotationLive / AnnotationSample).
	let {
		datasets,
		models,
		datasetId = $bindable(),
		modelId = $bindable(),
		labelMap = $bindable(),
		locked,
		problem,
		running,
		progress,
		statusText,
		onstart,
		oncancel
	}: {
		datasets: { id: string; file: string; rows: number }[];
		models: { id: string; repo: string; labels: string[] }[];
		datasetId: string;
		modelId: string;
		/** Label asli → pilihan; `undefined` = belum dipilih. */
		labelMap: Record<string, LabelChoice | undefined>;
		/** Pemetaan tidak bisa diubah (mode contoh, atau anotasi sedang berjalan). */
		locked: boolean;
		/** Alasan tombol Jalankan nonaktif (mis. pemetaan belum lengkap). */
		problem?: string;
		running: boolean;
		/** 0–1 */
		progress: number;
		statusText: string;
		onstart: () => void;
		/** Hanya mode contoh; tanpa ini tombol Batalkan tidak ditampilkan. */
		oncancel?: () => void;
	} = $props();

	const dataset = $derived(datasets.find((d) => d.id === datasetId));
	const model = $derived(models.find((m) => m.id === modelId));
	const noNeutral = $derived(!!model && !model.labels.some((l) => labelMap[l] === 'neu'));
	const fieldLabel = 'block text-xs leading-[18px] font-medium text-ink-muted';
	const choiceId = (i: number) => `ann-label-${i}`;

	function choose(label: string, value: string) {
		labelMap = { ...labelMap, [label]: value as LabelChoice };
	}
</script>

<section class="rounded-xl border border-border bg-surface p-4" aria-labelledby="setup-title">
	<h2 id="setup-title" class="text-base leading-6 font-bold">1. Dataset dan model</h2>

	<p id="ann-dataset-label" class="{fieldLabel} mt-4">Dataset</p>
	<Select
		id="ann-dataset"
		labelledby="ann-dataset-label"
		options={datasets.map((d) => ({ value: d.id, label: d.file }))}
		bind:value={datasetId}
		disabled={running || !dataset}
		placeholder="Belum ada dataset"
		class="mt-1 bg-surface aria-disabled:bg-surface-sunken"
	/>
	{#if !dataset}
		<p class="mt-3 text-xs leading-[18px] font-medium text-ink-muted">
			Unggah dataset dulu di
			<a href={links.uploadDataset} class="font-semibold text-brand-ink underline underline-offset-2"
				>Model &amp; Dataset</a
			>.
		</p>
	{:else}
		<p class="mt-2 text-xs leading-[18px] font-medium text-ink-muted">
			{formatNumber(dataset.rows)} teks akan diberi label
		</p>
	{/if}

	<p id="ann-model-label" class="{fieldLabel} mt-4">Model Hugging Face</p>
	<Select
		id="ann-model"
		labelledby="ann-model-label"
		options={models.map((m) => ({ value: m.id, label: m.repo }))}
		bind:value={modelId}
		disabled={running || !model}
		placeholder="Belum ada model"
		class="mt-1 bg-surface aria-disabled:bg-surface-sunken"
	/>
	{#if !models.length}
		<p class="mt-2 text-xs leading-[18px] font-medium text-ink-muted">
			Tambahkan link model di
			<a href={links.hfModels} class="font-semibold text-brand-ink underline underline-offset-2">Model &amp; Dataset</a>
			dan tunggu sampai Siap pakai.
		</p>
	{/if}
	{#if model}
		<p class="mt-3 text-xs leading-[18px] font-medium text-ink-muted">
			Preprocessing mengikuti tokenizer model ini. Petakan setiap label model ke sentimen:
		</p>
		<ul class="mt-1">
			{#each model.labels as raw, i (raw)}
				<li class="flex min-h-11 items-center gap-3 border-b border-border px-1 py-1 text-sm leading-5">
					<span id={choiceId(i)} class="w-28 shrink-0 font-mono text-[13px] font-semibold break-all">{raw}</span>
					<span aria-hidden="true">→</span>
					<Select
						id="{choiceId(i)}-select"
						labelledby={choiceId(i)}
						options={LABEL_CHOICES}
						bind:value={() => labelMap[raw] ?? '', (v) => choose(raw, v)}
						disabled={locked}
						placeholder="Pilih sentimen"
						class="min-w-0 flex-1 bg-surface aria-disabled:bg-surface-sunken"
					/>
				</li>
			{/each}
		</ul>
		{#if noNeutral}
			<p class="mt-2 text-xs leading-[18px] font-medium text-ink-muted">
				Tidak ada label yang dipetakan ke Netral, jadi tidak akan ada teks Netral.
			</p>
		{/if}
	{/if}

	<div class="mt-6 flex items-center justify-between gap-4">
		<p class="text-sm leading-[22px] font-semibold" role="status">{statusText}</p>
		{#if running && oncancel}
			<Button onclick={oncancel}>Batalkan</Button>
		{:else}
			<Button
				variant="primary"
				disabled={running || !dataset || !model || !!problem}
				onclick={onstart}>Jalankan anotasi</Button
			>
		{/if}
	</div>
	{#if problem && model && !running}
		<p class="mt-2 text-xs leading-[18px] font-medium text-ink-muted">{problem}</p>
	{/if}
	<div
		role="progressbar"
		aria-label="Kemajuan anotasi"
		aria-valuemin={0}
		aria-valuemax={100}
		aria-valuenow={Math.round(progress * 100)}
		class="mt-3 h-2 overflow-hidden rounded-full bg-surface-sunken"
	>
		<div class="h-full rounded-full bg-brand" style:width="{progress * 100}%"></div>
	</div>
</section>
