<script lang="ts">
	import WordCloud from '#lib/features/dashboard/WordCloud.svelte';
	import { cloudWords } from '#lib/features/dashboard/sample-data.js';

	// Demo /health_info: komponen word cloud dashboard (d3-cloud) dengan data contoh.
	let selected = $state<string>();
</script>

<WordCloud words={cloudWords} lemmatized {selected} onselect={(w) => (selected = w)} />
