<script lang="ts">
	import { MediaQuery } from 'svelte/reactivity';
	import TrainingDesktop from './TrainingDesktop.svelte';
	import TrainingMobile from './TrainingMobile.svelte';
	import type { ViewProps } from './view';

	// Memilih susunan: HP ≤ 600px = wizard TrainingMobile, selain itu TrainingDesktop. Hanya satu yang dirender;
	// state tetap di induk (TrainingSample / TrainingLive).
	let {
		datasetId = $bindable(),
		runId = $bindable(),
		libraryId = $bindable(),
		algorithmId = $bindable(),
		settings = $bindable(),
		...rest
	}: ViewProps = $props();

	// Batas = breakpoint `nav` di layout.css.
	const wide = new MediaQuery('min-width: 37.5625rem');
</script>

{#if wide.current}
	<TrainingDesktop {...rest} bind:datasetId bind:runId bind:libraryId bind:algorithmId bind:settings />
{:else}
	<TrainingMobile {...rest} bind:datasetId bind:runId bind:libraryId bind:algorithmId bind:settings />
{/if}
