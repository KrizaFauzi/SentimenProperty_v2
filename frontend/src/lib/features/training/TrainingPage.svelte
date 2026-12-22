<script lang="ts">
	import { page } from '$app/state';
	import { isSampleMode } from '#lib/sample.js';
	import TrainingLive from './TrainingLive.svelte';
	import TrainingSample from './TrainingSample.svelte';

	// Halaman Training: latih model klasifikasi dari hasil anotasi tersimpan. Sungguhan: TrainingLive (API,
	// training di ml-worker). Dev `?contoh`: simulasi dengan data contoh.
	const sample = isSampleMode(page.url, import.meta.env.DEV);
</script>

{#if sample}
	<TrainingSample />
{:else}
	<TrainingLive />
{/if}
