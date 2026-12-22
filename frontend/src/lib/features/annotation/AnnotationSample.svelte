<script lang="ts">
	import { onDestroy } from 'svelte';
	import DashboardShell from '#lib/features/dashboard/DashboardShell.svelte';
	import GhostOverlay from '#lib/features/dashboard/GhostOverlay.svelte';
	import { links } from '#lib/links.js';
	import AnnotationGhost from './AnnotationGhost.svelte';
	import AnnotationList from './AnnotationList.svelte';
	import AnnotationResult from './AnnotationResult.svelte';
	import AnnotationSetup from './AnnotationSetup.svelte';
	import { formatShortDate } from '#lib/features/dashboard/dashboard.js';
	import {
		annotationCounts,
		filterAnnotations,
		runsFor,
		simulateAnnotation,
		summaryOfSample,
		type Kind,
		type SamplePart
	} from './annotation';
	import { loadAnnotation } from './data';
	import type { LabelChoice } from './label-map';

	// Halaman Anotasi mode CONTOH (dev `?contoh`, `?contoh&kosongkan=dataset,model`): anotasi disimulasikan
	// dengan timer (annotation.ts), pemetaan label tetap. Mode sungguhan: AnnotationLive.svelte.
	let { shown }: { shown: Set<SamplePart> } = $props();
	// svelte-ignore state_referenced_locally
	const data = loadAnnotation(shown);
	const { datasets, annotators, texts, regionNames } = data;

	let runs = $state(data.runs);
	let datasetId = $state(datasets[0]?.id ?? '');
	let annotatorId = $state(annotators[0]?.id ?? '');
	let selectedRunId = $state('');
	let status = $state<'idle' | 'running' | 'done' | 'cancelled'>('idle');
	let progress = $state(0);
	/** Nomor hasil dari anotasi terakhir yang selesai (untuk teks status). */
	let doneNumber = $state(0);
	let kind = $state<Kind>();
	let query = $state('');

	const datasetRuns = $derived(runsFor(runs, datasetId));
	// Hasil terpilih: pilihan pengguna → yang terbaru.
	const run = $derived(datasetRuns.find((r) => r.id === selectedRunId) ?? datasetRuns[0]);
	const annotator = $derived(annotators.find((a) => a.id === annotatorId));
	const setupDatasets = datasets.map((d) => ({ id: d.id, file: d.file, rows: texts.length }));
	const setupModels = annotators.map((a) => ({ id: a.id, repo: a.repo, labels: Object.keys(a.labels) }));
	const labelMap = $derived<Record<string, LabelChoice | undefined>>({ ...(annotator?.labels ?? {}) });
	const repoOf = (id: string) => annotators.find((a) => a.id === id)?.repo ?? id;
	const summaries = $derived(datasetRuns.map((r) => summaryOfSample(r, repoOf(r.annotatorId))));
	const summary = $derived(run && summaryOfSample(run, repoOf(run.annotatorId)));
	const items = $derived(
		(run?.rows ? filterAnnotations(run.rows, { kind, query }) : []).map((r) => ({
			key: String(r.id),
			meta: `${regionNames[r.regionId] ?? r.regionId} · ${r.source} · ${formatShortDate(r.date)}`,
			text: r.text,
			kind: r.kind,
			score: r.score
		}))
	);
	const counts = $derived({ ...annotationCounts(run?.rows ?? [], query), ignored: 0 });
	const running = $derived(status === 'running');

	function selectDataset(id: string) {
		if (id === datasetId) return;
		datasetId = id;
		selectedRunId = '';
		status = 'idle';
		progress = 0;
		kind = undefined;
		query = '';
	}

	// Mode contoh tidak punya teks diabaikan; tab Diabaikan tidak pernah tampil.
	const setKind = (k: Kind | 'ignored' | undefined) => (kind = k === 'ignored' ? undefined : k);

	function selectRun(id: string) {
		selectedRunId = id;
		kind = undefined;
	}

	const TICK_MS = 100;
	let timer: ReturnType<typeof setInterval> | undefined;
	const stop = () => {
		clearInterval(timer);
		timer = undefined;
	};
	onDestroy(stop);

	function start() {
		const a = annotator;
		if (!a || !datasetId) return;
		const step = TICK_MS / a.durationMs;
		progress = 0;
		status = 'running';
		timer = setInterval(() => {
			progress = Math.min(1, progress + step);
			if (progress < 1) return;
			stop();
			const number = Math.max(0, ...datasetRuns.map((r) => r.number)) + 1;
			const today = new Date().toISOString().slice(0, 10);
			const created = simulateAnnotation(texts, a, datasetId, number, today);
			runs = [...runs, created];
			doneNumber = number;
			selectRun(created.id);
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
			? `Berjalan · ${Math.round(progress * 100)}%`
			: status === 'done'
				? `Selesai. Hasil #${doneNumber} ditambahkan ke riwayat.`
				: status === 'cancelled'
					? 'Dibatalkan. Tidak ada hasil yang disimpan.'
					: !annotators.length
						? 'Belum ada model Hugging Face.'
						: 'Siap dijalankan.'
	);

	const subtitle = $derived(run ? `#${run.number} · ${repoOf(run.annotatorId)}` : '');
</script>

{#snippet annotationGhost()}<AnnotationGhost />{/snippet}

<DashboardShell active="annotation">
	<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em] nav:text-[34px] nav:leading-10">
		Anotasi label
	</h1>
	{#if !datasets.length}
		<!-- Tanpa dataset halaman ini belum bisa dipakai: kerangka halaman + arahan ke langkah sebelumnya. -->
		<GhostOverlay
			class="mt-6"
			ghost={annotationGhost}
			icon="database"
			title="Belum ada dataset untuk dianotasi"
			text="Unggah CSV teks warga di Model & Dataset, lalu kembali ke sini untuk memberi label sentimen dengan model Hugging Face."
			href={links.uploadDataset}
			action="Unggah dataset"
			actionIcon="upload"
		/>
	{:else}
	<p class="mt-1 text-xs leading-[18px] font-medium text-ink-muted">
		Prototipe: model Hugging Face disimulasikan, label dan skor hanya contoh.
	</p>

	<!-- minmax(0,1fr): nama repo HF yang panjang tidak boleh melebarkan kolom di HP. -->
	<div class="mt-6 grid grid-cols-[minmax(0,1fr)] gap-6 lg:grid-cols-2">
		<AnnotationSetup
			datasets={setupDatasets}
			models={setupModels}
			bind:datasetId={() => datasetId, selectDataset}
			bind:modelId={annotatorId}
			bind:labelMap={() => labelMap, () => {}}
			locked
			{running}
			{progress}
			{statusText}
			onstart={start}
			oncancel={cancel}
		/>
		<AnnotationResult
			runs={summaries}
			run={summary}
			onselect={selectRun}
		/>
		{#if run}
			<AnnotationList
				{items}
				{counts}
				{subtitle}
				bind:kind={() => kind, setKind}
				bind:query
				class="lg:col-span-2"
			/>
		{/if}
	</div>
	{/if}
</DashboardShell>
