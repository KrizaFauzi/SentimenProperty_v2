<script lang="ts">
	import { onDestroy } from 'svelte';
	import {
		activateTraining,
		deleteDataset,
		getTrainingOptions,
		listDatasets,
		listTrainings,
		type Dataset,
		type TrainingJSON,
		type TrainingOptions
	} from '#lib/api.js';
	import ModelsView from './ModelsView.svelte';
	import { activationFailure, activationOf, activeVersionOf, predicting, toDatasets, toVersions } from './live';
	import { createPoller } from './poller';

	// Halaman Model & Dataset mode SUNGGUHAN: dataset unggahan, versi model hasil Training, dan aktivasi versi milik
	// akun ini. Mengaktifkan = model menebak semua dataset dulu; selama ada tebakan berjalan daftar dimuat ulang.
	// Kartu Model Hugging Face memuat datanya sendiri. Spesifikasi: prompt/Feature-BE/MODEL_DATASET.md.
	const POLL_MS = 2000;

	let phase = $state<'loading' | 'error' | 'ready'>('loading');
	let datasets = $state.raw<Dataset[]>([]);
	let trainings = $state.raw<TrainingJSON[]>([]);
	let algorithms = $state.raw<TrainingOptions['algorithms']>([]);

	const versions = $derived(toVersions(trainings, algorithms));
	const activeVersion = $derived(activeVersionOf(trainings));
	const items = $derived(toDatasets(datasets, activeVersion !== undefined));

	const poller = createPoller({
		// Pilihan algoritma tidak berubah: cukup dimuat sekali.
		fetch: () =>
			Promise.all([listDatasets(), listTrainings(), algorithms.length ? undefined : getTrainingOptions()]),
		apply: ([ds, runs, options]) => {
			datasets = ds;
			trainings = runs;
			if (options) algorithms = options.algorithms;
			phase = 'ready';
		},
		// Gagal saat memuat ulang: tampilan terakhir tetap.
		fail: () => {
			if (phase !== 'ready') phase = 'error';
		},
		shouldPoll: () => phase === 'ready' && predicting(datasets, trainings),
		interval: POLL_MS
	});
	onDestroy(() => poller.stop());

	function load() {
		phase = 'loading';
		void poller.load();
	}
	load();

	function uploaded(d: Dataset) {
		// Daftar belum/gagal dimuat: muat ulang, supaya tidak tampil sebagian.
		if (phase !== 'ready') return load();
		datasets = [d, ...datasets.filter((x) => x.id !== d.id)];
		poller.changed();
	}

	async function remove(id: string) {
		await deleteDataset(id);
		datasets = datasets.filter((d) => d.id !== id);
		// Backend ikut menghapus model yang dilatih dari dataset ini.
		trainings = trainings.filter((t) => t.dataset_id !== id);
		poller.changed();
	}

	async function activate(version: number) {
		const target = trainings.find((t) => t.version === version);
		if (!target) return;
		await activateTraining(target.id);
		// Aktivasi versi lain dibatalkan dan tebakan gagal diulang di server: ambil keadaan terbarunya.
		await poller.load();
	}
</script>

<ModelsView
	{phase}
	models={versions}
	datasets={items}
	{activeVersion}
	activation={activationOf(trainings)}
	activationError={activationFailure(trainings)}
	onretry={load}
	onactivate={activate}
	onuploaded={uploaded}
	onremove={remove}
/>
