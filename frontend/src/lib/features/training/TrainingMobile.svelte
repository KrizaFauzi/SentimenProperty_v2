<script lang="ts">
	import { tick } from 'svelte';
	import { links } from '#lib/links.js';
	import { formatNumber } from '#lib/sentiment.js';
	import Button from '#lib/ui/Button.svelte';
	import Select from '#lib/ui/Select.svelte';
	import Switch from '#lib/ui/Switch.svelte';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import TrainingResult from './TrainingResult.svelte';
	import { PREPROCESS_STEPS, WIZARD_STEPS, compareNote, formatMetric } from './training';
	import type { ViewProps } from './view';

	// Training versi HP (mockup "HP — Training", "· Preprocessing", "· Latih"): satu langkah satu
	// layar, Data → Preprocessing → Latih (SYSTEM DESIGN.md §8). State training milik TrainingSample / TrainingLive.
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
		summary,
		onstart,
		oncancel,
		result,
		resultDescription,
		prototype,
		compare
	}: ViewProps = $props();

	let wizard = $state(0);

	let topEl = $state<HTMLElement>();
	async function go(i: number) {
		wizard = i;
		await tick();
		// Langkah baru dimulai dari atas (penanda langkah tetap terlihat). Tanpa animasi gulir.
		topEl?.scrollIntoView({ block: 'start' });
	}

	const card = 'rounded-2xl border border-border bg-surface p-4';
	const fieldLabel = 'block text-sm leading-[22px] font-medium';
	const sunken = 'rounded-xl bg-surface-sunken p-3';
	const stepMark = { pending: '○', active: '●', done: '✓' } as const;
	const stepWord = { pending: 'belum', active: 'berjalan', done: 'selesai' } as const;
	const countInk = { neg: 'text-neg-ink', neu: 'text-ink-muted', pos: 'text-pos-ink' } as const;
</script>

<div bind:this={topEl} class="scroll-mt-20">
	<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em]">Training</h1>
	{#if prototype}
		<p class="mt-1 text-sm leading-[22px] text-ink-muted">Prototipe · proses disimulasikan, angka hanya contoh</p>
	{/if}
</div>

<!-- Penanda langkah: selesai = ✓, aktif = lingkaran merah, berikutnya bernomor. Langkah selesai bisa diketuk. -->
<nav aria-label="Langkah training" class="mt-4">
	<ol class="grid grid-cols-3">
		{#each WIZARD_STEPS as label, i (label)}
			{@const done = i < wizard}
			{@const on = i === wizard}
			<li>
				<button
					type="button"
					disabled={!done || running}
					onclick={() => go(i)}
					aria-current={on ? 'step' : undefined}
					class="flex min-h-11 w-full flex-col items-center gap-1 rounded-lg disabled:cursor-default"
				>
					<span
						class="flex size-[30px] items-center justify-center rounded-full border-2 font-mono text-xs leading-none font-semibold {on
							? 'border-brand bg-brand text-on-brand'
							: 'border-border-strong text-ink'}"
						aria-hidden="true">{done ? '✓' : i + 1}</span
					>
					<span class="text-xs leading-[18px] {on ? 'font-semibold text-ink' : 'font-medium text-ink-muted'}">
						{label}<span class="sr-only">{done ? ' (selesai)' : on ? ' (sekarang)' : ''}</span>
					</span>
				</button>
			</li>
		{/each}
	</ol>
</nav>

<div class="mt-4 grid gap-4">
	{#if wizard === 0}
		<section class={card} aria-labelledby="m-data-title">
			<h2 id="m-data-title" class="text-lg leading-7 font-bold">1. Data dan algoritma</h2>

			<p id="m-dataset-label" class="{fieldLabel} mt-3">Dataset</p>
			<Select
				id="m-dataset"
				labelledby="m-dataset-label"
				options={datasetOptions}
				bind:value={datasetId}
				disabled={locked || !hasData}
				placeholder="Belum ada dataset"
				class="mt-1 bg-surface-sunken"
			/>

			{#if runOptions}
				<p id="m-run-label" class="{fieldLabel} mt-4">Hasil anotasi</p>
				<Select
					id="m-run"
					labelledby="m-run-label"
					options={runOptions}
					bind:value={runId}
					disabled={locked || !runOptions.length}
					placeholder="Belum ada hasil anotasi"
					class="mt-1 bg-surface-sunken"
				/>
			{/if}

			<div class="{sunken} mt-3 text-xs leading-[18px]">
				{#if !hasData}
					<p class="font-medium text-ink-muted">
						Unggah dataset dulu di
						<a href={links.uploadDataset} class="font-semibold text-brand-ink underline underline-offset-2"
							>Model &amp; Dataset</a
						>.
					</p>
				{:else if counts}
					<p class="text-ink-muted">
						{formatNumber(rows)} baris · {formatNumber(parts.train)} latih, {formatNumber(parts.test)} uji (80:20)
					</p>
					<ul class="mt-3 flex flex-wrap gap-x-4 gap-y-1 font-semibold" aria-label="Jumlah baris per label">
						{#each ['neg', 'neu', 'pos'] as const as k (k)}
							<li class={countInk[k]}>
								<span aria-hidden="true">{SENTIMENT_LABEL[k].symbol}</span>
								<span class="sr-only">{SENTIMENT_LABEL[k].text}</span>
								{formatNumber(counts[k])}
							</li>
						{/each}
					</ul>
					<p class="mt-2 font-semibold text-ink-muted">
						{#if hasRegion}
							<span aria-hidden="true">✓</span> Ada kolom daerah, bisa dipetakan
						{:else}
							<span aria-hidden="true">✕</span> Tidak ada kolom daerah, tidak bisa dipetakan
						{/if}
					</p>
				{/if}
			</div>

			<p id="m-algorithm-label" class="{fieldLabel} mt-4">Algoritma</p>
			<Select
				id="m-algorithm"
				labelledby="m-algorithm-label"
				options={algorithmOptions}
				bind:value={algorithmId}
				disabled={locked || !algorithmOptions.length}
				placeholder="Belum ada algoritma"
				class="mt-1 bg-surface-sunken"
			/>

			<Button variant="primary" class="mt-4 w-full" disabled={!canStart && !running} onclick={() => go(1)}>
				Lanjut ke preprocessing <span aria-hidden="true">→</span>
			</Button>
			{#if !canStart && !running}
				<p class="mt-2 text-xs leading-[18px] text-ink-muted">{statusText}</p>
			{/if}
		</section>
	{:else if wizard === 1}
		<section class={card} aria-labelledby="m-pre-title">
			<h2 id="m-pre-title" class="text-lg leading-7 font-bold">2. Preprocessing</h2>
			{#if libraryOptions}
				<p id="m-library-label" class="{fieldLabel} mt-3">Pustaka bahasa</p>
				<Select
					id="m-library"
					labelledby="m-library-label"
					options={libraryOptions}
					bind:value={libraryId}
					disabled={locked || !libraryOptions.length}
					placeholder="Belum ada pustaka"
					class="mt-1 bg-surface-sunken"
				/>
			{/if}
			<p class="mt-3 text-xs leading-[18px] text-ink-muted">Dijalankan berurutan dari atas ke bawah</p>
			<ol class="mt-1">
				{#each PREPROCESS_STEPS as s (s.id)}
					<li class="flex items-center justify-between gap-3 border-b border-border py-2">
						<div>
							<p id="m-pre-{s.id}" class="text-sm leading-[22px] font-medium">{s.label}</p>
							<p id="m-pre-{s.id}-hint" class="text-xs leading-[18px] text-ink-muted">{s.hint}</p>
						</div>
						<Switch
							bind:checked={settings[s.id]}
							disabled={locked}
							labelledby="m-pre-{s.id}"
							describedby="m-pre-{s.id}-hint"
						/>
					</li>
				{/each}
			</ol>

			<div class="{sunken} mt-4">
				<div class="flex items-center justify-between gap-3">
					<h3 class="text-sm leading-[22px] font-semibold">Pratinjau</h3>
					{#if onmore}
						<Button onclick={onmore} disabled={previewState === 'loading'}>Contoh lain</Button>
					{/if}
				</div>
				{#if previewState === 'error'}
					<p class="mt-3 text-sm leading-[22px] text-ink-muted" role="status">Pratinjau tidak tersedia.</p>
				{:else if previewState === 'loading' && !previewItems.length}
					<p class="mt-3 text-sm leading-[22px] text-ink-muted" role="status">Memuat pratinjau…</p>
				{:else if !previewItems.length}
					<p class="mt-3 text-sm leading-[22px] text-ink-muted">Belum ada contoh teks.</p>
				{:else}
					<div class="mt-3 grid gap-3" aria-live="polite">
						{#each previewItems as it, n (n)}
							<p class="text-sm leading-6">
								{#each it.tokens as t, i (i)}
									{#if t.result !== t.original}
										<del class="text-ink-muted">{t.original}</del><span class="sr-only"> menjadi </span><ins
											class="font-semibold text-ink no-underline">{t.result ?? 'dibuang'}</ins
										>{' '}
									{:else}
										<span class="font-semibold">{t.original}</span>{' '}
									{/if}
								{/each}
							</p>
						{/each}
					</div>
				{/if}
				<p class="mt-2 text-xs leading-[18px] text-ink-muted">
					Dicoret: kata asli yang berubah. Tebal: hasil.
				</p>
			</div>

			<div class="mt-4 grid grid-cols-2 gap-3">
				<Button class="w-full" onclick={() => go(0)}><span aria-hidden="true">←</span> Kembali</Button>
				<Button variant="primary" class="w-full" onclick={() => go(2)}>
					Lanjut <span aria-hidden="true">→</span>
				</Button>
			</div>
		</section>
	{:else}
		<section class={card} aria-labelledby="m-train-title">
			<h2 id="m-train-title" class="text-lg leading-7 font-bold">3. Training model {version ? `v${version}` : 'baru'}</h2>
			{#if summary}
				<p class="text-xs leading-[18px] text-ink-muted">{summary}</p>
			{/if}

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

			{#if running}
				<Button class="mt-4 w-full" onclick={oncancel}>Batalkan</Button>
			{:else if result}
				<Button variant="primary" class="mt-4 w-full" disabled={!canStart} onclick={onstart}>{startLabel}</Button>
			{:else}
				<div class="mt-4 grid grid-cols-2 gap-3">
					<Button class="w-full" onclick={() => go(1)}><span aria-hidden="true">←</span> Kembali</Button>
					<Button variant="primary" class="w-full" disabled={!canStart} onclick={onstart}>{startLabel}</Button>
				</div>
			{/if}
		</section>

		{#if result && !compare}
			<TrainingResult {result} description={resultDescription} simulated={prototype} />
		{:else if result && compare}
			<section class={card} aria-labelledby="m-result-title" aria-live="polite">
				<h2 id="m-result-title" class="text-lg leading-7 font-bold">4. Hasil</h2>
				<dl class="mt-3 grid grid-cols-2 gap-3">
					{#each [{ tag: 'Baru', v: result.version, model: compare.model, f1: result.macroF1, lemma: compare.lemmatize }, { tag: 'Aktif', v: compare.active.version, model: compare.active.model, f1: compare.active.macroF1, lemma: compare.active.lemmatize }] as m (m.tag)}
						<div class="rounded-xl border border-border bg-surface-sunken p-3">
							<dt class="text-sm leading-[22px] font-medium text-ink-muted">{m.tag}</dt>
							<dd class="mt-1 font-mono text-[28px] leading-[34px] font-semibold tracking-[-0.02em]">
								{formatMetric(m.f1)}
							</dd>
							<dd class="text-xs leading-[18px] text-ink-muted">F1 makro</dd>
							<dd class="mt-1 text-sm leading-5 font-bold">v{m.v} · {m.model}</dd>
							<dd class="text-xs leading-[18px] text-ink-muted">Lemma: {m.lemma ? 'Ya' : 'Tidak'}</dd>
						</div>
					{/each}
				</dl>
				<p class="mt-3 text-xs leading-[18px] text-ink-muted">{compareNote(result, compare.active)}</p>
				<p class="mt-3 text-xs leading-[18px] text-ink-muted">
					v{result.version} tersimpan di riwayat versi dan belum aktif. Aktifkan dari halaman Model &amp; Dataset.
				</p>
				<a
					href={links.models}
					class="mt-4 inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg border border-border-strong bg-surface px-4 text-sm leading-[22px] font-semibold text-ink hover:bg-surface-sunken"
				>
					Buka Model &amp; Dataset <span aria-hidden="true">→</span>
				</a>
			</section>
		{/if}
	{/if}
</div>
