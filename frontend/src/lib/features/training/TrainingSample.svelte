<script lang="ts">
	import { page } from '$app/state';
	import { onDestroy } from 'svelte';
	import type { PreviewItem } from '#lib/api.js';
	import { links } from '#lib/links.js';
	import DashboardShell from '#lib/features/dashboard/DashboardShell.svelte';
	import GhostOverlay from '#lib/features/dashboard/GhostOverlay.svelte';
	import { sampleParts } from '#lib/sample.js';
	import TrainingGhost from './TrainingGhost.svelte';
	import TrainingView from './TrainingView.svelte';
	import {
		ALGORITHMS,
		DATASETS,
		DEFAULT_PREPROCESS,
		NEXT_VERSION,
		PREVIEW_TEXT,
		ACTIVE_MODEL
	} from './sample-data';
	import {
		configSummary,
		preprocessPreview,
		simulateResult,
		split,
		stepState,
		trainingSteps,
		type Preprocess,
		type TrainingResult as Result
	} from './training';

	// Halaman Training mode CONTOH (dev `?contoh`; HP ≤ 600px = wizard TrainingMobile). PROTOTIPE: prosesnya
	// disimulasikan dengan timer dan semua angka contoh (training.ts). Mode sungguhan: TrainingLive.
	// Tanpa dataset → arahan ke Anotasi. Algoritma ditentukan kode, jadi tidak pernah kosong.
	const datasets = sampleParts(page.url, import.meta.env.DEV, ['dataset'] as const).has('dataset') ? DATASETS : [];
	const algorithms = ALGORITHMS;

	let datasetId = $state(datasets[0]?.id ?? '');
	let algorithmId = $state(algorithms[0]?.id ?? '');
	// Pemilih hasil anotasi dan pustaka tidak tampil di mode contoh; nilainya hanya pengikat.
	let runId = $state('');
	let libraryId = $state('');
	let settings = $state<Preprocess>({ ...DEFAULT_PREPROCESS });

	let version = $state(NEXT_VERSION);
	let progress = $state(0);
	let status = $state<'idle' | 'running' | 'done' | 'cancelled'>('idle');
	let result = $state<Result>();
	let resultLabel = $state('');
	let resultModel = $state('');
	let resultLemmatize = $state(false);

	const dataset = $derived(datasets.find((d) => d.id === datasetId));
	const algorithm = $derived(algorithms.find((a) => a.id === algorithmId));
	const ready = $derived(!!dataset && !!algorithm);
	const rows = $derived(dataset ? dataset.counts.neg + dataset.counts.neu + dataset.counts.pos : 0);
	const parts = $derived(split(rows));
	const labels = $derived(trainingSteps(algorithm));
	const running = $derived(status === 'running');
	const steps = $derived(labels.map((label, i) => ({ label, state: stepState(i, labels.length, progress) })));
	const currentStep = $derived(labels[Math.min(labels.length - 1, Math.floor(progress * labels.length))]);

	// Kalimat contoh tetap (tanpa kotak ketik): hasilnya mengikuti sakelar.
	const previewItems = $derived<PreviewItem[]>([
		{
			row_no: 0,
			teks: PREVIEW_TEXT,
			tokens: preprocessPreview(PREVIEW_TEXT, settings).map((t) => ({ original: t.original, result: t.result }))
		}
	]);

	const TICK_MS = 100;
	let timer: ReturnType<typeof setInterval> | undefined;
	const stop = () => {
		clearInterval(timer);
		timer = undefined;
	};
	onDestroy(stop);

	function start() {
		const [d, a] = [dataset, algorithm];
		if (!d || !a) return;
		if (status === 'done') version += 1;
		// Konfigurasi dikunci selama berjalan (kontrol dinonaktifkan), jadi cukup dibaca di akhir.
		const step = TICK_MS / a.durationMs;
		progress = 0;
		status = 'running';
		timer = setInterval(() => {
			progress = Math.min(1, progress + step);
			if (progress < 1) return;
			stop();
			result = simulateResult(d, a, $state.snapshot(settings), version);
			resultLabel = `${d.file} · ${a.label}`;
			resultModel = a.model;
			resultLemmatize = settings.lemmatize;
			status = 'done';
		}, TICK_MS);
	}

	function cancel() {
		stop();
		progress = 0;
		status = 'cancelled';
	}

	const statusText = $derived(
		status === 'running'
			? `Berjalan · ${Math.round(progress * 100)}% · ${currentStep}`
			: status === 'done'
				? `Selesai. Model v${version} disimpan, belum aktif.`
				: status === 'cancelled'
					? 'Dibatalkan. Tidak ada model yang disimpan.'
					: !dataset && !algorithm
						? 'Belum bisa dimulai: belum ada dataset dan algoritma.'
						: !dataset
							? 'Belum bisa dimulai: belum ada dataset.'
							: !algorithm
								? 'Belum bisa dimulai: belum ada algoritma.'
								: 'Siap dimulai.'
	);
</script>

{#snippet trainingGhost()}<TrainingGhost />{/snippet}

<DashboardShell active="training">
	{#if !datasets.length}
		<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em] nav:text-[34px] nav:leading-10">
			Training
		</h1>
		<!-- Training butuh dataset berlabel: kerangka halaman + arahan ke Anotasi (yang mengarahkan ke unggah bila perlu). -->
		<GhostOverlay
			class="mt-6"
			ghost={trainingGhost}
			icon="tag"
			title="Belum ada dataset berlabel"
			text="Training butuh dataset yang sudah diberi label sentimen. Beri label dataset di halaman Anotasi dulu."
			href={links.annotation}
			action="Ke Anotasi"
		/>
	{:else}
		<TrainingView
			datasetOptions={datasets.map((d) => ({ value: d.id, label: d.file }))}
			bind:datasetId
			bind:runId
			bind:libraryId
			algorithmOptions={algorithms.map((a) => ({ value: a.id, label: a.label }))}
			bind:algorithmId
			bind:settings
			locked={running}
			canStart={ready && !running}
			hasData={!!dataset}
			{rows}
			{parts}
			counts={dataset?.counts}
			hasRegion={dataset?.hasRegion ?? false}
			{previewItems}
			previewState="ready"
			{version}
			{steps}
			{progress}
			{running}
			{statusText}
			startLabel={status === 'done' ? 'Latih ulang' : 'Mulai training'}
			summary={dataset && algorithm ? configSummary(dataset.file, algorithm.model, settings.lemmatize) : undefined}
			onstart={start}
			oncancel={cancel}
			{result}
			resultDescription={resultLabel}
			prototype={true}
			compare={{ model: resultModel, lemmatize: resultLemmatize, active: ACTIVE_MODEL }}
		/>
	{/if}
</DashboardShell>
