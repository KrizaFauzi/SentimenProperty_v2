<script lang="ts">
	import { page } from '$app/state';
	import { untrack } from 'svelte';
	import { parsePeriod } from '#lib/features/dashboard/dashboard.js';
	import { latestOnly, nextSummaryView, startReload, type ViewState } from '#lib/features/dashboard/data.js';
	import EmptyDashboard from '#lib/features/dashboard/EmptyDashboard.svelte';
	import { nextStep, pendingText, sourceText } from '#lib/features/dashboard/pipeline.js';
	import { watchPipeline } from '#lib/features/dashboard/watch-pipeline.svelte.js';
	import { loadRegionMap, type RegionMapData } from './data';
	import RegionMapView from './RegionMapView.svelte';

	// Halaman Peta Daerah: memuat data lalu memilih tampilan, pola sama dengan SummaryPage.
	// Periode (`?periode=`) berubah → muat ulang; tampilan lama tetap ada (redup, `busy`). Muat ulang
	// gagal → tampilan lama + catatan "Coba lagi"; tidak ada data / gagal pertama → EmptyDashboard.
	// `$state.raw`: respons berisi geometri 38 daerah dan selalu diganti utuh.
	let view = $state.raw<ViewState<RegionMapData>>({ status: 'loading' });
	let busy = $state(false);

	const period = $derived(parsePeriod(page.url.searchParams.get('periode')));
	// Respons pilihan lama yang datang belakangan tidak menimpa pilihan baru.
	const loader = latestOnly(loadRegionMap);

	function load() {
		const url = untrack(() => page.url);
		busy = true;
		view = startReload(view);
		void loader.run(url).then(({ current, value }) => {
			if (!current) return;
			busy = false;
			view = nextSummaryView(view, value);
		});
	}

	// Langkah berikutnya saat kosong + sumber label; dataset selesai ditebak / model berganti → muat ulang.
	const pipeline = watchPipeline(import.meta.env.DEV && untrack(() => page.url.searchParams.has('contoh')), load);

	$effect(() => {
		void period;
		// Hanya periode yang memicu muat ulang, bukan perubahan URL lain.
		untrack(load);
		return () => loader.cancel();
	});
</script>

{#if view.status === 'ready'}
	<RegionMapView
		data={view.data}
		{period}
		{busy}
		failed={view.failed}
		onretry={load}
		source={sourceText(pipeline.value)}
		pending={pendingText(pipeline.value)}
	/>
{:else}
	<EmptyDashboard
		page="map"
		loading={view.status === 'loading' || !pipeline.settled}
		step={nextStep(pipeline.value)}
	/>
{/if}
