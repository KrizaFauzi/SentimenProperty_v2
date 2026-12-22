<script lang="ts">
	import { onDestroy } from 'svelte';
	import {
		ApiError,
		annotationTexts,
		listAnnotations,
		listDatasets,
		listHfModels,
		startAnnotation,
		type AnnotationRunJSON,
		type AnnotationTextPage,
		type Dataset,
		type HfModel
	} from '#lib/api.js';
	import Button from '#lib/ui/Button.svelte';
	import DashboardShell from '#lib/features/dashboard/DashboardShell.svelte';
	import GhostOverlay from '#lib/features/dashboard/GhostOverlay.svelte';
	import { createPoller } from '#lib/features/models/poller.js';
	import { links } from '#lib/links.js';
	import AnnotationGhost from './AnnotationGhost.svelte';
	import AnnotationList from './AnnotationList.svelte';
	import AnnotationResult from './AnnotationResult.svelte';
	import AnnotationSetup from './AnnotationSetup.svelte';
	import type { Kind, ListItem } from './annotation';
	import { initialLabelMap, labelMapProblem, type LabelChoice } from './label-map';
	import { itemFromApi, liveStatusText, summaryFromApi } from './live';

	// Halaman Anotasi mode SUNGGUHAN: dataset unggahan + model Hugging Face yang Siap pakai dari Model & Dataset.
	// Anotasi berjalan di ml-worker (job annotate_dataset); halaman menanyakan riwayat tiap detik selama ada
	// hasil yang berjalan. Spesifikasi: prompt/Feature-BE/hasil_anotasi.md.
	const POLL_MS = 1000;
	const PAGE = 100;
	const SEARCH_DELAY_MS = 300;

	let phase = $state<'loading' | 'error' | 'ready'>('loading');
	let datasets = $state<Dataset[]>([]);
	let models = $state<HfModel[]>([]);
	let datasetId = $state('');
	let modelId = $state('');
	let labelMap = $state<Record<string, LabelChoice | undefined>>({});
	let runs = $state<AnnotationRunJSON[]>([]);
	let selectedRunId = $state('');
	let starting = $state(false);
	/** Id hasil yang dijalankan dari halaman ini (teks status "Selesai…" hanya untuk hasil itu). */
	let startedId = $state('');
	let actionError = $state('');

	let kind = $state<Kind | 'ignored'>();
	let query = $state('');
	let search = $state('');
	let textPage = $state<AnnotationTextPage>();
	let items = $state<ListItem[]>([]);
	let textsLoading = $state(false);
	let textsError = $state('');
	let textSeq = 0;

	const model = $derived(models.find((m) => m.id === modelId));
	const modelLabels = $derived(model?.labels.map((l) => l.name) ?? []);
	const runningRun = $derived(runs.find((r) => r.status === 'running'));
	const running = $derived(starting || !!runningRun);
	// Hasil terpilih: pilihan pengguna → yang terbaru.
	const run = $derived(runs.find((r) => r.id === selectedRunId) ?? runs[0]);
	const textRunId = $derived(run?.status === 'done' ? run.id : '');
	const problem = $derived(model ? labelMapProblem(modelLabels, labelMap) : undefined);
	const statusText = $derived(
		runningRun
			? liveStatusText(runningRun)
			: actionError ||
					(startedId && runs[0]?.id === startedId
						? liveStatusText(runs[0])
						: !models.length
							? 'Belum ada model Hugging Face yang siap pakai.'
							: 'Siap dijalankan.')
	);
	const progress = $derived(runningRun ? runningRun.progress / 100 : 0);
	const canRetry = $derived(
		run?.status === 'failed' && !!run.model_id && models.some((m) => m.id === run.model_id) && !running
	);

	const poller = createPoller({
		fetch: () => (datasetId ? listAnnotations(datasetId) : Promise.resolve([])),
		apply: (value) => (runs = value),
		fail: () => {},
		shouldPoll: () => runs.some((r) => r.status === 'running'),
		interval: POLL_MS
	});
	onDestroy(() => poller.stop());

	function selectModel(id: string) {
		modelId = id;
		const m = models.find((x) => x.id === id);
		labelMap = m ? initialLabelMap(m.labels.map((l) => l.name), m.label_map ?? {}) : {};
	}

	function resetSelection() {
		selectedRunId = '';
		actionError = '';
		kind = undefined;
		query = '';
	}

	function selectDataset(id: string) {
		if (id === datasetId) return;
		datasetId = id;
		runs = [];
		startedId = '';
		resetSelection();
		poller.changed();
		void poller.load();
	}

	function selectRun(id: string) {
		selectedRunId = id;
		kind = undefined;
	}

	async function load() {
		phase = 'loading';
		try {
			const [ds, ms] = await Promise.all([listDatasets(), listHfModels()]);
			datasets = ds;
			models = ms.filter((m) => m.status === 'ready');
			datasetId = datasets[0]?.id ?? '';
			selectModel(models[0]?.id ?? '');
			phase = 'ready';
			if (datasetId) await poller.load();
		} catch {
			phase = 'error';
		}
	}
	void load();

	async function run_(datasetIdArg: string, modelIdArg: string, map: Record<string, LabelChoice>) {
		actionError = '';
		starting = true;
		try {
			const created = await startAnnotation({ dataset_id: datasetIdArg, model_id: modelIdArg, label_map: map });
			startedId = created.id;
			models = models.map((m) => (m.id === modelIdArg ? { ...m, label_map: map } : m));
			runs = [created, ...runs.filter((r) => r.id !== created.id)];
			selectRun(created.id);
			poller.changed();
		} catch (e) {
			actionError =
				e instanceof ApiError && e.code === 'busy'
					? 'Sedang ada anotasi lain yang berjalan. Tunggu sampai selesai.'
					: e instanceof Error
						? e.message
						: 'Anotasi tidak dapat dimulai.';
		} finally {
			starting = false;
		}
	}

	function start() {
		if (!datasetId || !model || problem) return;
		void run_(datasetId, model.id, labelMap as Record<string, LabelChoice>);
	}

	function retry() {
		if (!run || !run.model_id) return;
		void run_(run.dataset_id, run.model_id, run.label_map);
	}

	async function loadTexts(id: string, k: Kind | 'ignored' | undefined, q: string, offset: number) {
		const mine = ++textSeq;
		textsLoading = true;
		textsError = '';
		try {
			const p = await annotationTexts(id, { kind: k, q, offset, limit: PAGE });
			if (mine !== textSeq) return;
			const next = p.items.map(itemFromApi);
			items = offset === 0 ? next : [...items, ...next];
			textPage = p;
		} catch {
			if (mine !== textSeq) return;
			textsError = 'Daftar teks tidak dapat dimuat.';
		} finally {
			if (mine === textSeq) textsLoading = false;
		}
	}

	// Cari ditunda sebentar agar tidak meminta server tiap ketukan.
	$effect(() => {
		const q = query;
		const t = setTimeout(() => (search = q), SEARCH_DELAY_MS);
		return () => clearTimeout(t);
	});

	// Ganti hasil, tab, atau kata cari → muat ulang dari awal (jawaban lama dibuang lewat textSeq).
	$effect(() => {
		const id = textRunId;
		const k = kind;
		const q = search;
		if (!id) {
			textSeq++;
			items = [];
			textPage = undefined;
			return;
		}
		void loadTexts(id, k, q, 0);
	});

	const setupDatasets = $derived(datasets.map((d) => ({ id: d.id, file: d.file_name, rows: d.rows })));
	const setupModels = $derived(
		models.map((m) => ({ id: m.id, repo: m.repo, labels: m.labels.map((l) => l.name) }))
	);
	const summaries = $derived(runs.map(summaryFromApi));
	const counts = $derived(textPage?.counts ?? { all: 0, pos: 0, neu: 0, neg: 0, ignored: 0 });
	const subtitle = $derived(run ? `#${run.number} · ${run.model_repo}` : '');
</script>

{#snippet annotationGhost()}<AnnotationGhost />{/snippet}

<DashboardShell active="annotation">
	<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em] nav:text-[34px] nav:leading-10">
		Anotasi label
	</h1>
	{#if phase === 'loading'}
		<p class="mt-6 text-sm leading-[22px] text-ink-muted" role="status">Memuat data anotasi…</p>
	{:else if phase === 'error'}
		<div class="mt-6 rounded-xl border border-border bg-surface p-4">
			<p class="text-sm leading-[22px] font-semibold" role="alert">Data anotasi tidak dapat dimuat.</p>
			<div class="mt-3"><Button onclick={load}>Coba lagi</Button></div>
		</div>
	{:else if !datasets.length}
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
		<!-- minmax(0,1fr): nama repo HF yang panjang tidak boleh melebarkan kolom di HP. -->
		<div class="mt-6 grid grid-cols-[minmax(0,1fr)] gap-6 lg:grid-cols-2">
			<AnnotationSetup
				datasets={setupDatasets}
				models={setupModels}
				bind:datasetId={() => datasetId, selectDataset}
				bind:modelId={() => modelId, selectModel}
				bind:labelMap
				locked={running}
				{problem}
				{running}
				{progress}
				{statusText}
				onstart={start}
			/>
			<AnnotationResult
				runs={summaries}
				run={run && summaryFromApi(run)}
				onselect={selectRun}
				onretry={canRetry ? retry : undefined}
			/>
			{#if textRunId}
				<AnnotationList
					{items}
					{counts}
					{subtitle}
					bind:kind
					bind:query
					more={items.length < (textPage?.total ?? 0)}
					loading={textsLoading}
					error={textsError}
					onmore={() => run && loadTexts(run.id, kind, search, items.length)}
					class="lg:col-span-2"
				/>
			{/if}
		</div>
	{/if}
</DashboardShell>
