<script lang="ts">
	import { onMount } from 'svelte';
	import 'leaflet/dist/leaflet.css';
	import '@geoman-io/leaflet-geoman-free/dist/leaflet-geoman.css';

	let container: HTMLDivElement;

	onMount(() => {
		let map: import('leaflet').Map | undefined;
		void (async () => {
			const L = await import('leaflet');
			await import('@geoman-io/leaflet-geoman-free');
			map = L.map(container).setView([-6.2, 106.8], 10);
			L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', {
				maxZoom: 19,
				attribution: '&copy; OpenStreetMap contributors'
			}).addTo(map);
			map.pm.addControls({ position: 'topleft' });
		})();
		return () => map?.remove();
	});
</script>

<section class="rounded-lg border border-zinc-200 bg-white p-4">
	<h2 class="mb-3 font-semibold">Peta (Leaflet + Geoman)</h2>
	<div bind:this={container} class="h-80 rounded"></div>
</section>
