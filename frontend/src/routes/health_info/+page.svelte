<script lang="ts">
	import HealthPanel from '#lib/components/HealthPanel.svelte';
	import JobDemo from '#lib/components/JobDemo.svelte';
	import MapDemo from '#lib/components/MapDemo.svelte';
	import BarChartDemo from '#lib/components/BarChartDemo.svelte';
	import WordCloudDemo from '#lib/components/WordCloudDemo.svelte';
</script>

<svelte:head>
	<title>Sentimen Properti — health info</title>
</svelte:head>

<!-- Halaman cek kesehatan & integrasi tech stack. -->
<main class="mx-auto max-w-5xl space-y-4 bg-zinc-50 p-6 text-zinc-900">
	<h1 class="text-2xl font-bold">Uji integrasi tech stack</h1>
	<div class="grid gap-4 md:grid-cols-2">
		<HealthPanel />
		<JobDemo />
	</div>
	<MapDemo />
	<div class="grid gap-4 md:grid-cols-2">
		<BarChartDemo />
		<WordCloudDemo />
	</div>
</main>
