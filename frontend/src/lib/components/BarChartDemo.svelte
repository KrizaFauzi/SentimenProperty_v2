<script lang="ts">
	import { onMount } from 'svelte';
	import { Chart, BarController, BarElement, CategoryScale, LinearScale, Tooltip } from 'chart.js';

	Chart.register(BarController, BarElement, CategoryScale, LinearScale, Tooltip);

	let canvas: HTMLCanvasElement;

	onMount(() => {
		const chart = new Chart(canvas, {
			type: 'bar',
			data: {
				labels: ['Negatif', 'Netral', 'Positif'],
				datasets: [{ data: [32, 32, 36], backgroundColor: ['#7f1d1d', '#d4d4d8', '#4ead7f'] }]
			},
			options: {
				maintainAspectRatio: false, plugins: { legend: { display: false } } }
		});
		return () => chart.destroy();
	});
</script>

<section class="rounded-lg border border-zinc-200 bg-white p-4">
	<h2 class="mb-3 font-semibold">Chart.js (data dummy)</h2>
	<!-- Kontainer bertinggi tetap: canvas responsif Chart.js butuh induk dengan ukuran pasti. -->
	<div class="relative h-64"><canvas bind:this={canvas}></canvas></div>
</section>
