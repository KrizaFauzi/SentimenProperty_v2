<script lang="ts">
	import { onDestroy, tick, untrack } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import type { Dataset } from '#lib/api.js';
	import { formatNumber } from '#lib/sentiment.js';
	import Button from '#lib/ui/Button.svelte';
	import DashboardShell from '#lib/features/dashboard/DashboardShell.svelte';
	import NextStep from '#lib/features/dashboard/NextStep.svelte';
	import { links } from '#lib/links.js';
	import { formatMetric } from '#lib/features/training/training.js';
	import ConfusionMatrix from './ConfusionMatrix.svelte';
	import DatasetList from './DatasetList.svelte';
	import HfModels from './HfModels.svelte';
	import MetricCompare from './MetricCompare.svelte';
	import ModelsMobile from './ModelsMobile.svelte';
	import UploadDataset from './UploadDataset.svelte';
	import { createConfirm } from './confirm';
	import { activateErrorMessage, type Activation } from './live';
	import { AS_OF } from './sample-data';
	import {
		activateWarning,
		compare,
		compareNote,
		datasetSummary,
		formatDate,
		metricsOf,
		type DatasetItem,
		type ModelVersion
	} from './models';

	// Tampilan halaman Model & Dataset (mockup "Model & Dataset"; HP ≤ 600px = ModelsMobile). Datanya dari ModelsLive
	// (API) atau ModelsSample (dev `?contoh`). Tanpa dataset → kartu unggah + Model Hugging Face saja; ada dataset
	// tanpa model → arahan ke Training.
	let {
		phase,
		models,
		datasets,
		activeVersion,
		activation,
		activationError = '',
		sample = false,
		onretry,
		onactivate,
		onuploaded,
		onremove
	}: {
		phase: 'loading' | 'error' | 'ready';
		/** Versi terbesar dulu. */
		models: ModelVersion[];
		datasets: DatasetItem[];
		activeVersion?: number;
		/** Versi yang sedang menebak semua dataset sebelum menjadi aktif. */
		activation?: Activation;
		/** Aktivasi terakhir gagal di server; '' = tidak ada. */
		activationError?: string;
		/** Data yang tampil adalah data contoh: sebutkan di subjudul. */
		sample?: boolean;
		onretry?: () => void;
		/** Selesai saat aktivasi diterima server; menolak (reject) bila gagal, galatnya ditampilkan di kartu riwayat. */
		onactivate: (version: number) => Promise<void>;
		onuploaded?: (d: Dataset) => void;
		/** Tanpa ini (mode contoh) dataset tidak bisa dihapus. */
		onremove?: (id: string) => Promise<void>;
	} = $props();

	let pickedVersion = $state<number>();
	let announce = $state('');
	let activating = $state<number>();
	let activateError = $state('');
	let mobileTab = $state<'versi' | 'dataset'>('versi');

	const wide = new MediaQuery('min-width: 37.5625rem');

	const metrics = $derived(new Map(models.map((m) => [m.version, metricsOf(m.confusion)])));
	const summary = $derived(datasetSummary(datasets));
	const active = $derived(models.find((m) => m.version === activeVersion));
	// Versi terpilih bisa hilang (datasetnya dihapus): kembali ke yang terbaru.
	const selected = $derived(models.find((m) => m.version === pickedVersion) ?? models[0]);
	const comparison = $derived(selected ? compare(selected, active) : undefined);
	const empty = $derived(phase === 'ready' && !datasets.length);
	/** ModelsMobile hanya untuk data yang sudah ada; memuat, galat, dan kosong satu susunan untuk semua lebar. */
	const mobile = $derived(!wide.current && phase === 'ready' && !empty);

	/** Versi yang peringatannya sedang tampil: tombolnya menunggu klik kedua. */
	let armed = $state<number>();
	const confirmWeak = createConfirm({
		timeout: 10_000,
		onChange: (id) => (armed = id === null ? undefined : Number(id))
	});
	onDestroy(() => confirmWeak.cancel());
	const warnings = $derived(new Map(models.map((m) => [m.version, activateWarning(m.version, m.confusion)])));

	// Aktivasi baru selesai setelah semua dataset ditebak: umumkan saat versinya benar-benar berganti (atau gagal).
	let awaited: number | undefined;
	$effect(() => {
		if (activation) awaited = activation.version;
		else if (awaited !== undefined && awaited === activeVersion) {
			announce = `v${awaited} sekarang model aktif.`;
			awaited = undefined;
		} else if (awaited !== undefined && activationError) {
			announce = activationError;
			awaited = undefined;
		}
	});

	/** Model yang lemah di suatu label butuh klik kedua (peringatan tampil dulu). `force` = tebak ulang model aktif. */
	async function activate(version: number, force = false) {
		if (activating !== undefined) return;
		const warning = warnings.get(version);
		if (!force && warning && !confirmWeak.press(String(version))) {
			announce = `${warning} Tekan sekali lagi untuk tetap mengaktifkan.`;
			return;
		}
		confirmWeak.cancel();
		activating = version;
		activateError = '';
		if (!force) awaited = version;
		try {
			await onactivate(version);
			if (activation?.version === version) announce = `v${version} mulai menebak semua dataset.`;
		} catch (e) {
			awaited = undefined;
			activateError = activateErrorMessage(e);
			announce = `v${version} gagal diaktifkan. ${activateError}`;
		} finally {
			activating = undefined;
		}
	}

	/** Dataset yang gagal ditebak: mengaktifkan lagi model aktif mengulang tebakan yang gagal saja. */
	function repredict() {
		if (activeVersion !== undefined) void activate(activeVersion, true);
	}

	function uploaded(d: Dataset) {
		announce = `${d.file_name} diunggah.`;
		onuploaded?.(d);
	}

	let upload = $state<UploadDataset>();
	/** Ke kartu Unggah dataset (HP: tab Dataset dulu). `pick` = langsung buka pemilih file. */
	async function goUpload(pick: boolean) {
		mobileTab = 'dataset';
		await tick();
		document.getElementById(mobile ? 'm-unggah' : 'unggah')?.scrollIntoView({ block: 'start' });
		if (pick) upload?.pick();
	}

	/** Ke kartu Model Hugging Face (HP: tab Dataset dulu). */
	async function goHf() {
		mobileTab = 'dataset';
		await tick();
		document.getElementById(mobile ? 'm-model-hf' : 'model-hf')?.scrollIntoView({ block: 'start' });
	}

	// links.uploadDataset = `#unggah`: buka kartu unggah tanpa langsung membuka pemilih file.
	// links.hfModels = `#model-hf`: buka kartu Model Hugging Face.
	// Menunggu data selesai dimuat: susunan halaman (dan letak kartunya) baru pasti setelah itu.
	let hashDone = false;
	$effect(() => {
		if (phase === 'loading' || hashDone) return;
		hashDone = true;
		untrack(() => {
			if (location.hash === '#unggah') void goUpload(false);
			if (location.hash === '#model-hf') void goHf();
		});
	});

	const card = 'rounded-xl border border-border bg-surface p-4';
	const statLabel = 'text-xs leading-[18px] font-semibold text-ink-muted';
	const statNumber = 'mt-1 font-mono text-[28px] leading-[34px] font-semibold tracking-[-0.02em]';
	const note = 'mt-1 text-xs leading-[18px] text-ink-muted';
	const th = 'bg-surface-sunken px-3 py-2 text-xs leading-[18px] font-semibold text-ink-muted whitespace-nowrap';
	const num = 'px-3 text-right font-mono text-[13px] tabular-nums';
</script>

{#snippet menuItems(close: () => void)}
	<button
		type="button"
		class="flex h-11 w-full items-center rounded-[10px] px-3 text-left text-sm font-medium hover:bg-surface-sunken"
		onclick={() => {
			close();
			void goUpload(true);
		}}>Unggah dataset</button
	>
{/snippet}

<DashboardShell active="models" menu={menuItems}>
	<p class="sr-only" role="status">{announce}</p>

	{#if mobile}
		<ModelsMobile
			{models}
			{datasets}
			{metrics}
			{summary}
			{active}
			{selected}
			{comparison}
			{sample}
			{activating}
			{activation}
			activateError={activateError || activationError}
			{armed}
			{warnings}
			ondisarm={() => confirmWeak.cancel()}
			onrepredict={sample ? undefined : repredict}
			bind:tab={mobileTab}
			bind:upload
			onselect={(version) => (pickedVersion = version)}
			onactivate={(version) => activate(version)}
			onuploaded={uploaded}
			{onremove}
		/>
	{:else}
		<div class="flex flex-wrap items-start justify-between gap-4">
			<div>
				<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em] nav:text-[34px] nav:leading-10">
					Model &amp; Dataset
				</h1>
				{#if empty}
					<p class="mt-1 text-sm leading-[22px] text-ink-muted nav:text-xs nav:leading-[18px]">
						Semua dimulai dari unggahan CSV teks warga.
					</p>
				{:else if sample}
					<p class="mt-1 text-xs leading-[18px] text-ink-muted">
						Data contoh · per {formatDate(AS_OF)} · angka ilustrasi, bukan hasil uji
					</p>
				{/if}
			</div>
			{#if !empty && wide.current}
				<Button variant="primary" onclick={() => goUpload(true)}>Unggah dataset</Button>
			{/if}
		</div>

		{#if phase === 'loading'}
			<p class="sr-only" role="status">Memuat model dan dataset…</p>
			<div class="mt-6 grid grid-cols-2 gap-4 xl:grid-cols-4 xl:gap-6" aria-hidden="true">
				{#each [0, 1, 2, 3] as i (i)}
					<div class={card}>
						<div class="h-3 w-20 rounded-full bg-surface-sunken"></div>
						<div class="mt-3 h-7 w-16 rounded-md bg-surface-sunken"></div>
						<div class="mt-3 h-3 w-28 max-w-full rounded-full bg-surface-sunken"></div>
					</div>
				{/each}
			</div>
			<div class="{card} mt-6" aria-hidden="true">
				<div class="h-4 w-40 rounded-full bg-surface-sunken"></div>
				{#each [0, 1, 2] as i (i)}
					<div class="mt-4 h-11 rounded-lg bg-surface-sunken"></div>
				{/each}
			</div>
		{:else if phase === 'error'}
			<div class="{card} mt-6">
				<p class="text-sm leading-[22px] font-semibold" role="alert">Model dan dataset tidak dapat dimuat.</p>
				<div class="mt-3"><Button onclick={onretry}>Coba lagi</Button></div>
			</div>
		{:else if !empty}
			<!-- Kartu angka -->
			<div class="mt-6 grid grid-cols-2 gap-4 xl:grid-cols-4 xl:gap-6">
				<section class={card} aria-label="Model aktif">
					<h2 class={statLabel}>Model aktif</h2>
					{#if active}
						<p class={statNumber}>v{active.version}</p>
						<p class={note}>{active.algorithm} · lemma: {active.lemmatize ? 'Ya' : 'Tidak'}</p>
					{:else}
						<p class={statNumber}>–</p>
						<p class={note}>{models.length ? 'Belum ada yang diaktifkan' : 'Belum ada model'}</p>
					{/if}
				</section>
				<section class={card} aria-label="F1 makro model aktif">
					<h2 class={statLabel}>F1 makro model aktif</h2>
					{#if active}
						{@const m = metrics.get(active.version)!}
						<p class={statNumber}>{formatMetric(m.f1)}</p>
						<p class={note}>diuji pada {formatNumber(m.test)} baris</p>
					{:else}
						<p class={statNumber}>–</p>
						<p class={note}>{models.length ? 'Belum ada model aktif' : 'Belum ada model'}</p>
					{/if}
				</section>
				<section class={card} aria-label="Dataset tersimpan">
					<h2 class={statLabel}>Dataset tersimpan</h2>
					<p class={statNumber}>{formatNumber(summary.count)}</p>
					<p class={note}>{summary.mappable} punya kolom daerah</p>
				</section>
				<section class={card} aria-label="Total baris">
					<h2 class={statLabel}>Total baris</h2>
					<p class={statNumber}>{formatNumber(summary.rows)}</p>
					<p class={note}>dari semua dataset</p>
				</section>
			</div>

			{#if !selected || !comparison}
				<!-- Ada dataset, belum ada model: riwayat, matriks, dan perbandingan belum punya isi. -->
				<NextStep
					class="mt-6 max-w-none"
					icon="sliders"
					title="Belum ada model terlatih"
					text="Latih model pertama dari dataset berlabel di Training. Riwayat versi, matriks konfusi, dan perbandingan muncul di sini setelahnya."
					href={links.training}
					action="Ke Training"
				/>
			{:else}
				{@const m = metrics.get(selected.version)!}
				<!-- Riwayat versi -->
				<section class="{card} mt-6" aria-labelledby="history-title">
					<h2 id="history-title" class="text-base leading-6 font-bold">Riwayat versi model</h2>
					<p class={note}>
						Klik nomor versi untuk melihat rinciannya. Model baru tidak otomatis aktif: saat diaktifkan, model menebak
						semua dataset dulu, lalu hasilnya tampil di Ringkasan dan Peta Daerah.
					</p>
					{#if activateError || activationError}
						<p class="mt-2 text-xs leading-[18px] font-semibold text-neg-ink">{activateError || activationError}</p>
					{/if}
					<div class="relative mt-4 overflow-x-auto">
						<table class="w-full text-sm leading-[22px]">
							<thead>
								<tr>
									<th scope="col" class="{th} text-left">Versi</th>
									<th scope="col" class="{th} text-left">Algoritma</th>
									<th scope="col" class="{th} text-left">Lemmatization</th>
									<th scope="col" class="{th} text-left">Dataset</th>
									<th scope="col" class="{th} text-right">Akurasi</th>
									<th scope="col" class="{th} text-right">Presisi</th>
									<th scope="col" class="{th} text-right">Recall</th>
									<th scope="col" class="{th} text-right">F1 makro</th>
									<th scope="col" class="{th} text-left">Status</th>
								</tr>
							</thead>
							<tbody>
								{#each models as v (v.version)}
									{@const vm = metrics.get(v.version)!}
									{@const isActive = v.version === activeVersion}
									{@const isSelected = v.version === selected.version}
									{@const isArmed = armed === v.version}
									<tr class="{isArmed ? '' : 'border-b border-border'} {isActive ? 'bg-brand-tint' : ''}">
										<th scope="row" class="px-3 py-3 text-left font-normal">
											<button
												type="button"
												aria-pressed={isSelected}
												aria-label="v{v.version}, lihat rincian"
												onclick={() => (pickedVersion = v.version)}
												class="flex h-11 w-14 items-center justify-center rounded-lg bg-surface font-semibold transition-colors hover:bg-surface-sunken {isSelected
													? 'border-2 border-ink'
													: 'border border-border-strong'}">v{v.version}</button
											>
											<span class="mt-1 block text-xs leading-[18px] whitespace-nowrap text-ink-muted"
												>{formatDate(v.trained)}</span
											>
										</th>
										<td class="px-3">{v.algorithm}</td>
										<td class="px-3">{v.lemmatize ? 'Ya' : 'Tidak'}</td>
										<td class="px-3 font-mono text-[13px]">{v.source}</td>
										<td class={num}>{formatMetric(vm.accuracy)}</td>
										<td class={num}>{formatMetric(vm.precision)}</td>
										<td class={num}>{formatMetric(vm.recall)}</td>
										<td class={num}>{formatMetric(vm.f1)}</td>
										<td class="px-3">
											{#if isActive}
												<span
													class="inline-flex h-6 items-center rounded-full border border-brand-ink px-2 text-xs leading-[18px] font-semibold text-brand-ink"
													>Aktif</span
												>
											{:else if activation?.version === v.version}
												<span class="text-xs leading-[18px] font-semibold whitespace-nowrap"
													>Menebak… {activation.progress}%</span
												>
											{:else}
												<Button
													variant={isArmed ? 'primary' : undefined}
													aria-label={isArmed ? `Tetap aktifkan v${v.version}` : `Aktifkan v${v.version}`}
													disabled={activating !== undefined}
													onclick={() => activate(v.version)}
													onblur={() => isArmed && confirmWeak.cancel()}
													onkeydown={(e) => e.key === 'Escape' && isArmed && confirmWeak.cancel()}
													>{activating === v.version
														? 'Mengaktifkan…'
														: isArmed
															? 'Tetap aktifkan'
															: 'Aktifkan'}</Button
												>
											{/if}
										</td>
									</tr>
									{#if isArmed}
										<tr class="border-b border-border">
											<td colspan="9" class="px-3 pb-3 text-xs leading-[18px] font-semibold text-neg-ink"
												>{warnings.get(v.version)}</td
											>
										</tr>
									{/if}
								{/each}
							</tbody>
						</table>
					</div>
				</section>

				<!-- Rincian versi terpilih -->
				<div class="mt-6 grid gap-6 lg:grid-cols-[3fr_2fr]">
					<section class={card} aria-labelledby="matrix-title">
						<h2 id="matrix-title" class="text-base leading-6 font-bold">Matriks konfusi v{selected.version}</h2>
						<p class={note}>
							{formatNumber(m.test)} baris uji dari {selected.source} · kotak tebal = tebakan benar
						</p>
						<div class="mt-4">
							<ConfusionMatrix
								confusion={selected.confusion}
								caption="Matriks konfusi v{selected.version}: baris = label asli, kolom = tebakan model"
							/>
						</div>
					</section>

					<section class={card} aria-labelledby="compare-title">
						<h2 id="compare-title" class="text-base leading-6 font-bold">
							v{selected.version} dibanding model aktif
						</h2>
						<p class={note}>{compareNote(selected, comparison, activeVersion)}</p>
						<div class="mt-2">
							<MetricCompare metrics={m} {comparison} version={selected.version} {activeVersion} />
						</div>
					</section>
				</div>
			{/if}
		{/if}

		<!-- Dataset + unggah. Kartu Unggah dan Model Hugging Face tidak dibuat ulang saat data selesai dimuat (file yang
		     sudah dipilih tetap ada); tanpa dataset keduanya berdampingan. -->
		{@const showList = phase === 'ready' && !empty}
		<div class="mt-6 grid items-start gap-6 {showList ? 'lg:grid-cols-[3fr_2fr]' : 'lg:grid-cols-2'}">
			{#if showList}
				<section class={card} aria-labelledby="datasets-title">
					<h2 id="datasets-title" class="text-base leading-6 font-bold">Dataset</h2>
					<div class="mt-4"><DatasetList
							{datasets}
							{models}
							{activeVersion}
							{onremove}
							onrepredict={sample ? undefined : repredict}
						/></div>
				</section>
			{/if}
			<div class={showList ? 'grid gap-6' : 'contents'}>
				<UploadDataset id="unggah" bind:this={upload} onuploaded={uploaded} />
				<HfModels />
			</div>
		</div>
	{/if}
</DashboardShell>
