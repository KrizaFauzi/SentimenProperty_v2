<script lang="ts">
	import AnnotationPage from '#lib/features/annotation/AnnotationPage.svelte';
</script>

<svelte:head>
	<title>Anotasi — Sentimen Properti</title>
	<meta
		name="description"
		content="Beri label dataset dengan model Hugging Face, periksa hasilnya per teks, lalu pilih hasil yang dipakai untuk training."
	/>
</svelte:head>

<AnnotationPage />
