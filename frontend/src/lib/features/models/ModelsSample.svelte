<script lang="ts">
	import { page } from '$app/state';
	import ModelsView from './ModelsView.svelte';
	import { ACTIVE_VERSION, DATASETS, MODELS } from './sample-data';
	import { itemOf, shownSamples } from './models';

	// Halaman Model & Dataset mode CONTOH (dev `?contoh`, `?contoh&kosongkan=model` / `dataset`): riwayat versi dan
	// kartu Dataset = data contoh, "Aktifkan" hanya mengubah state di browser ini. Kartu Unggah dataset dan Model
	// Hugging Face tetap memakai backend.
	const shown = shownSamples(page.url, import.meta.env.DEV);
	const datasets = shown.datasets ? DATASETS.map(itemOf) : [];
	const models = shown.models ? MODELS : [];

	let activeVersion = $state(models.some((m) => m.version === ACTIVE_VERSION) ? ACTIVE_VERSION : undefined);
</script>

<ModelsView
	phase="ready"
	{models}
	{datasets}
	{activeVersion}
	sample={shown.datasets}
	onactivate={(version) => {
		activeVersion = version;
		return Promise.resolve();
	}}
/>
