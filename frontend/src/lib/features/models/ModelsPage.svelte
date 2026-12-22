<script lang="ts">
	import { page } from '$app/state';
	import { isSampleMode } from '#lib/sample.js';
	import ModelsLive from './ModelsLive.svelte';
	import ModelsSample from './ModelsSample.svelte';

	// Halaman Model & Dataset. Sungguhan: ModelsLive (API). Dev `?contoh`: ModelsSample (data contoh).
	const sample = isSampleMode(page.url, import.meta.env.DEV);
</script>

{#if sample}
	<ModelsSample />
{:else}
	<ModelsLive />
{/if}
