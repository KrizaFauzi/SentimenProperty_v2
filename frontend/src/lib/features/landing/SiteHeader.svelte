<script lang="ts">
	import { links } from '#lib/links.js';
	import Logo from '#lib/ui/Logo.svelte';
	import PillButton from '#lib/ui/PillButton.svelte';
	import ThemeToggle from '#lib/ui/ThemeToggle.svelte';

	const nav = [
		{ label: 'Preview', href: '#preview' },
		{ label: 'Fitur', href: '#fitur' },
		{ label: 'Cara kerja', href: '#cara-kerja' },
		{ label: 'Kontak', href: '#kontak' }
	];
</script>

<header class="relative z-20 container-page flex items-center justify-between gap-4 pt-5">
	<a href="/" class="rounded-md" aria-label="Sentimen Properti, ke beranda">
		<Logo class="h-8 sm:h-10" />
	</a>
	<nav
		aria-label="Utama"
		class="flex items-center gap-1 rounded-full bg-surface/85 p-1.5 shadow-neumorph backdrop-blur-md sm:gap-2 sm:pl-5"
	>
		<ul class="hidden items-center gap-6 pr-3 text-[13px] font-semibold md:flex">
			{#each nav as item (item.href)}
				<li><a class="rounded-sm hover:text-brand-ink" href={item.href}>{item.label}</a></li>
			{/each}
		</ul>
		<ThemeToggle />
		<PillButton href={links.signup} icon="arrow-right" size="sm">Daftar</PillButton>
	</nav>
</header>
