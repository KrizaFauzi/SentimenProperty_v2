<script lang="ts">
	import { onDestroy } from 'svelte';
	import {
		ApiError,
		cancelTraining,
		getTrainingOptions,
		listTrainingSources,
		listTrainings,
		previewTraining,
		startTraining,
		type PreviewItem,
		type TrainingJSON,
		type TrainingOptions,
		type TrainingSource
	} from '#lib/api.js';
	import Button from '#lib/ui/Button.svelte';
	import DashboardShell from '#lib/features/dashboard/DashboardShell.svelte';
	import GhostOverlay from '#lib/features/dashboard/GhostOverlay.svelte';
	import { createPoller } from '#lib/features/models/poller.js';
	import { links } from '#lib/links.js';
	import TrainingGhost from './TrainingGhost.svelte';
	import TrainingView from './TrainingView.svelte';
	import {
		countsOf,
		initialRunId,
		liveStatusText,
		liveStepState,
		restoreTarget,
		resultFromApi,
		runLabel,
		trainingErrorMessage
	} from './live';
	import { configSummary, split, trainingSteps, type Algorithm, type Preprocess } from './training';
	import type { PreviewState } from './view';

	// Halaman Training mode SUNGGUHAN: melatih model dari hasil anotasi tersimpan. Training berjalan di ml-worker;
	// halaman menanyakan riwayat tiap detik selama ada training yang berjalan (muat ulang halaman → lanjut).
	// Pratinjau preprocessing minta ke server (Python): 2 baris dari hasil anotasi terpilih. Spesifikasi:
	// prompt/Feature-BE/TRAINING.md.
	const POLL_MS = 1000;
	const PREVIEW_DELAY_MS = 300;
	const CANCELLED = 'Dibatalkan. Tidak ada model yang disimpan.';

	let phase = $state<'loading' | 'error' | 'ready'>('loading');
	let options = $state<TrainingOptions>({ algorithms: [], libraries: [] });
	let sources = $state<TrainingSource[]>([]);
	let trainings = $state<TrainingJSON[]>([]);
	let datasetId = $state('');
	let runId = $state('');
	let algorithmId = $state('');
	let libraryId = $state('');
	// Bawaan sesuai mockup: stopword tidak dihapus.
	let settings = $state<Preprocess>({ caseFolding: true, cleanSymbols: true, stopwords: false, lemmatize: true });
	let starting = $state(false);
	let cancelling = $state(false);
	/** Id training yang dijalankan dari halaman ini (hasil/status "Selesai…" hanya untuk training itu). */
	let startedId = $state('');
	let actionError = $state('');
	let cancelNote = $state('');

	let previewItems = $state<PreviewItem[]>([]);
	let previewState = $state<PreviewState>('ready');
	let previewSeq = 0;
	let previewRun = '';
	let previewRows: number[] = [];

	const usable = $derived(sources.filter((s) => s.runs.length > 0));
	const source = $derived(usable.find((s) => s.dataset_id === datasetId));
	const run = $derived(source?.runs.find((r) => r.id === runId));
	const algorithm = $derived(options.algorithms.find((a) => a.id === algorithmId));
	const runningTraining = $derived(trainings.find((t) => t.status === 'running'));
	const startedTraining = $derived(trainings.find((t) => t.id === startedId));
	// Kartu Training menampilkan yang berjalan, atau yang baru dijalankan dari halaman ini.
	const shown = $derived(runningTraining ?? startedTraining);
	const resultTraining = $derived(
		(startedTraining?.status === 'done' ? startedTraining : undefined) ??
			trainings.find((t) => t.status === 'done' && t.annotation_run_id === runId)
	);
	const result = $derived(resultTraining ? resultFromApi(resultTraining) : undefined);
	const resultDescription = $derived.by(() => {
		const t = resultTraining;
		if (!t) return '';
		const label = options.algorithms.find((a) => a.id === t.algorithm)?.label ?? t.algorithm;
		return `${t.file_name} · #${t.annotation_number} · ${label}`;
	});
	// Nomor versi diberikan server saat selesai (nomor yang terhapus tidak dipakai ulang), jadi tidak ditebak di sini.
	const version = $derived(shown?.version ?? undefined);
	const rows = $derived(run ? run.pos + run.neu + run.neg : 0);
	const locked = $derived(starting || !!runningTraining);
	const canStart = $derived(!!run && !!algorithmId && !!libraryId && !locked);

	// Langkah memakai nama model training yang ditampilkan (bukan yang sedang dipilih bila beda).
	const stepModel = $derived(options.algorithms.find((a) => a.id === (shown?.algorithm ?? algorithmId)));
	const stepAlgo = $derived<Algorithm | undefined>(
		stepModel && { ...stepModel, base: 0, durationMs: 0 }
	);
	const steps = $derived(
		trainingSteps(stepAlgo).map((label, i) => ({
			label,
			state: shown ? liveStepState(i, shown) : ('pending' as const)
		}))
	);
	const progress = $derived(
		shown?.status === 'done' ? 1 : shown?.status === 'running' ? shown.progress / 100 : 0
	);
	const statusText = $derived(
		actionError ||
			(runningTraining
				? liveStatusText(runningTraining, stepModel?.model)
				: cancelNote || liveStatusText(shown, stepModel?.model))
	);

	const poller = createPoller({
		fetch: () => listTrainings(),
		apply: (value) => {
			trainings = value;
			// Galat aksi (mis. gagal membatalkan) hilang begitu tidak ada lagi training yang berjalan.
			if (!value.some((t) => t.status === 'running')) actionError = '';
		},
		fail: () => {},
		shouldPoll: () => trainings.some((t) => t.status === 'running'),
		interval: POLL_MS
	});
	onDestroy(() => {
		poller.stop();
		previewSeq++;
	});

	function resetNotes() {
		startedId = '';
		cancelNote = '';
		actionError = '';
	}

	function selectDataset(id: string) {
		if (id === datasetId) return;
		datasetId = id;
		runId = initialRunId(usable.find((s) => s.dataset_id === id));
		resetNotes();
	}

	function selectRun(id: string) {
		if (id === runId) return;
		runId = id;
		resetNotes();
	}

	async function load() {
		phase = 'loading';
		try {
			const [opts, srcs, list] = await Promise.all([
				getTrainingOptions(),
				listTrainingSources(),
				listTrainings()
			]);
			options = opts;
			sources = srcs;
			trainings = list;
			const first = srcs.find((s) => s.runs.length > 0);
			datasetId = first?.dataset_id ?? '';
			runId = initialRunId(first);
			algorithmId = opts.algorithms[0]?.id ?? '';
			libraryId = opts.libraries[0]?.id ?? '';
			// Muat ulang saat ada training berjalan: tampilkan konfigurasinya, lalu lanjut polling.
			// Tanpa yang berjalan: training terbaru, supaya hasil/galatnya tetap terlihat.
			const target = restoreTarget(list, srcs);
			startedId = target.startedId;
			if (target.selection) {
				const t = target.selection.training;
				datasetId = target.selection.datasetId;
				runId = target.selection.runId;
				algorithmId = t.algorithm;
				libraryId = t.library;
				settings = { ...t.preprocess };
			}
			phase = 'ready';
			poller.changed();
		} catch {
			phase = 'error';
		}
	}
	void load();

	async function start() {
		if (!canStart) return;
		actionError = '';
		cancelNote = '';
		starting = true;
		try {
			const created = await startTraining({
				annotation_run_id: runId,
				algorithm: algorithmId,
				library: libraryId,
				preprocess: $state.snapshot(settings)
			});
			startedId = created.id;
			trainings = [created, ...trainings.filter((t) => t.id !== created.id)];
			poller.changed();
		} catch (e) {
			actionError = trainingErrorMessage(e);
			// Training lain sudah berjalan (mis. dari tab lain): muat riwayat supaya progresnya terlihat.
			if (e instanceof ApiError && e.code === 'busy') void poller.load();
		} finally {
			starting = false;
		}
	}

	async function cancel() {
		const target = runningTraining;
		if (!target || cancelling) return;
		cancelling = true;
		actionError = '';
		try {
			await cancelTraining(target.id);
			// Batal menghapus barisnya (tidak ada versi tersimpan).
			trainings = trainings.filter((t) => t.id !== target.id);
			startedId = '';
			cancelNote = CANCELLED;
		} catch (e) {
			actionError = trainingErrorMessage(e);
		} finally {
			cancelling = false;
			void poller.load();
		}
	}

	// Pratinjau: baris yang sama selama hanya sakelar/pustaka yang berubah; `more` atau hasil anotasi baru → baris baru.
	async function loadPreview(id: string, library: string, preprocess: Preprocess, more: boolean) {
		const mine = ++previewSeq;
		if (previewRun !== id) previewItems = [];
		previewState = 'loading';
		const keep = !more && previewRun === id && previewRows.length > 0;
		const body = { annotation_run_id: id, library, preprocess };
		try {
			let res = await previewTraining(keep ? { ...body, row_nos: previewRows } : body);
			// Nomor baris usang (hasil berubah di server): minta contoh baru.
			if (keep && res.items.length === 0) res = await previewTraining(body);
			if (mine !== previewSeq) return;
			previewItems = res.items;
			previewRows = res.items.map((it) => it.row_no);
			previewRun = id;
			previewState = 'ready';
		} catch {
			if (mine !== previewSeq) return;
			previewState = 'error';
		}
	}

	// Hasil anotasi, pustaka, atau sakelar berubah → minta ulang (ditunda; jawaban lama dibuang lewat previewSeq).
	$effect(() => {
		const id = runId;
		const library = libraryId;
		const preprocess = $state.snapshot(settings);
		if (!id || !library) {
			previewSeq++;
			previewItems = [];
			previewState = 'ready';
			return;
		}
		const t = setTimeout(() => void loadPreview(id, library, preprocess, false), PREVIEW_DELAY_MS);
		return () => clearTimeout(t);
	});
</script>

{#snippet trainingGhost()}<TrainingGhost />{/snippet}

<DashboardShell active="training">
	{#if phase === 'loading'}
		<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em] nav:text-[34px] nav:leading-10">
			Training
		</h1>
		<p class="mt-6 text-sm leading-[22px] text-ink-muted" role="status">Memuat data training…</p>
	{:else if phase === 'error'}
		<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em] nav:text-[34px] nav:leading-10">
			Training
		</h1>
		<div class="mt-6 rounded-xl border border-border bg-surface p-4">
			<p class="text-sm leading-[22px] font-semibold" role="alert">Data training tidak dapat dimuat.</p>
			<div class="mt-3"><Button onclick={load}>Coba lagi</Button></div>
		</div>
	{:else if !usable.length}
		<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em] nav:text-[34px] nav:leading-10">
			Training
		</h1>
		<!-- Training butuh hasil anotasi selesai: kerangka halaman + arahan ke Anotasi. -->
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
			datasetOptions={usable.map((s) => ({ value: s.dataset_id, label: s.file_name }))}
			bind:datasetId={() => datasetId, selectDataset}
			runOptions={(source?.runs ?? []).map((r) => ({ value: r.id, label: runLabel(r) }))}
			bind:runId={() => runId, selectRun}
			libraryOptions={options.libraries.map((l) => ({ value: l.id, label: l.label }))}
			bind:libraryId
			algorithmOptions={options.algorithms.map((a) => ({ value: a.id, label: a.label }))}
			bind:algorithmId
			bind:settings
			{locked}
			{canStart}
			hasData={true}
			{rows}
			parts={split(rows)}
			counts={run && countsOf(run)}
			hasRegion={source?.has_region ?? false}
			{previewItems}
			{previewState}
			onmore={() => run && loadPreview(run.id, libraryId, $state.snapshot(settings), true)}
			{version}
			{steps}
			{progress}
			running={!!runningTraining}
			{statusText}
			startLabel={result ? 'Latih ulang' : 'Mulai training'}
			summary={source && algorithm ? configSummary(source.file_name, algorithm.model, settings.lemmatize) : undefined}
			onstart={start}
			oncancel={cancel}
			{result}
			{resultDescription}
			prototype={false}
		/>
	{/if}
</DashboardShell>
