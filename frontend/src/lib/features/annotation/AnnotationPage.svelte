<script lang="ts">
	import { page } from '$app/state';
	import { isSampleMode, sampleParts } from '#lib/sample.js';
	import AnnotationLive from './AnnotationLive.svelte';
	import AnnotationSample from './AnnotationSample.svelte';
	import { SAMPLE_PARTS } from './annotation';

	// Halaman Anotasi: beri label dataset unggahan dengan model Hugging Face, periksa hasilnya per teks, lalu
	// aktifkan SATU hasil per dataset untuk training. Sungguhan: AnnotationLive (API). Dev `?contoh`: simulasi.
	const sample = isSampleMode(page.url, import.meta.env.DEV);
	const shown = sampleParts(page.url, import.meta.env.DEV, SAMPLE_PARTS);
</script>

{#if sample}
	<AnnotationSample {shown} />
{:else}
	<AnnotationLive />
{/if}
