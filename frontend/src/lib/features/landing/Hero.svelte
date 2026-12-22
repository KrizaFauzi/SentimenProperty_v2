<script lang="ts">
	import { links } from '#lib/links.js';
	import PillButton from '#lib/ui/PillButton.svelte';
</script>

<!-- Foto memenuhi pojok kanan atas lalu memudar ke warna latar. -->
<div class="hero-photo pointer-events-none absolute inset-x-0 top-0 h-[340px] md:left-auto md:h-[760px] md:w-[64%]">
	<!-- enhanced:img membuat AVIF/WebP dalam beberapa lebar + width/height saat build. -->
	<enhanced:img
		src="#lib/assets/hero-house.webp"
		sizes="(min-width: 768px) 64vw, 100vw"
		alt="Rumah dua lantai bercat merah dengan halaman rumput di kawasan perumahan"
		class="size-full object-cover object-[58%_40%]"
		fetchpriority="high"
	/>
</div>

<section class="relative z-10 container-page pt-[230px] pb-10 md:pt-20 md:pb-12">
	<p class="text-[11px] font-semibold tracking-[0.18em] text-ink-muted uppercase">
		Lebih dari sekadar lokasi
	</p>
	<h1
		class="mt-4 text-[clamp(2.75rem,9vw,4.25rem)] leading-[1.03] font-extrabold tracking-[-0.035em]"
	>
		<span class="block">Kenali</span>
		<span class="block">daerahnya</span>
		<span class="block text-brand-ink">sebelum</span>
		<span class="block">memilih</span>
		<span class="block">properti.</span>
	</h1>
	<p class="mt-5 max-w-[42ch] text-[15px] leading-6 font-medium">
		Perkiraan sentimen warga dari ulasan, media sosial, forum, dan berita berbahasa Indonesia.
	</p>
	<div class="mt-7 flex flex-wrap gap-3">
		<PillButton href={links.signup} icon="arrow-right">Daftar</PillButton>
		<PillButton href="#cara-kerja" variant="ghost" icon="arrow-right">Lihat cara kerjanya</PillButton>
	</div>
</section>

<style>
	.hero-photo {
		mask-image: linear-gradient(to bottom, #000 55%, transparent);
	}
	@media (min-width: 768px) {
		.hero-photo {
			mask-image:
				linear-gradient(to right, transparent 0%, #000 42%),
				linear-gradient(to bottom, #000 58%, transparent 96%);
			mask-composite: intersect;
		}
	}
</style>
