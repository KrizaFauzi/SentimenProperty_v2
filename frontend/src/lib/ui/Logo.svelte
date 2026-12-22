<script lang="ts">
	// Logo PNG dipakai sebagai mask dengan warna token `logo` (merah tetap
	// #c1121f di kedua tema, sesuai SYSTEM DESIGN.md §1). Rasio asli 1622 × 326.
	// Di-import (bukan dari static/) agar nama filenya ber-hash dan ikut cache panjang.
	import logo from '#lib/assets/logo.png';

	let { class: cls = '' }: { class?: string } = $props();
</script>

<span role="img" aria-label="Sentimen Properti" class="logo inline-block bg-logo {cls}"
	style:--logo="url({logo})"
></span>

<style>
	.logo {
		aspect-ratio: 1622 / 326;
		mask: var(--logo) center / contain no-repeat;
	}
</style>
