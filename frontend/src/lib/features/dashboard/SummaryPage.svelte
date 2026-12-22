<script lang="ts">
	import { page } from '$app/state';
	import { untrack } from 'svelte';
	import { parsePeriod } from './dashboard';
	import { latestOnly, loadSummaryState, nextSummaryView, startReload, type SummaryViewState } from './data';
	import EmptyDashboard from './EmptyDashboard.svelte';
	import { nextStep, pendingText, sourceText } from './pipeline';
	import SummaryView from './SummaryView.svelte';
	import { watchPipeline } from './watch-pipeline.svelte';

	// Dashboard Ringkasan: memuat data lalu memilih tampilan. Tidak ada data dan gagal dimuat
	// pertama kali sengaja sama (EmptyDashboard); lihat data.ts. Periode (`?periode=`) atau aspek (`?aspek=`) berubah →
	// muat ulang; selama memuat ulang tampilan lama tetap ada (redup, `busy`), bukan kerangka
	// kosong. Muat ulang gagal → tampilan lama + pemilih tetap, dengan catatan + "Coba lagi" (`nextSummaryView`, `startReload`).
	let view = $state<SummaryViewState>({ status: 'loading' });
	let busy = $state(false);

	const period = $derived(parsePeriod(page.url.searchParams.get('periode')));
	const aspect = $derived(page.url.searchParams.get('aspek') ?? '');
	// Respons pilihan lama yang datang belakangan tidak menimpa pilihan baru.
	const loader = latestOnly(loadSummaryState);

	// Muat untuk URL saat ini; catatan galat lama langsung dihapus (periode diganti atau "Coba lagi").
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
		void aspect;
		// Hanya periode dan aspek yang memicu muat ulang, bukan perubahan URL lain.
		untrack(load);
		return () => loader.cancel();
	});
</script>

{#if view.status === 'ready'}
	<SummaryView
		data={view.data}
		{period}
		{aspect}
		{busy}
		failed={view.failed}
		onretry={load}
		source={sourceText(pipeline.value)}
		pending={pendingText(pipeline.value)}
	/>
{:else}
	<EmptyDashboard loading={view.status === 'loading' || !pipeline.settled} step={nextStep(pipeline.value)} />
{/if}
