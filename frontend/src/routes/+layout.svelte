<script lang="ts">
	import './layout.css';
	// Ikon gelembung chat yang dipotong dari logo.png (logo utuh terlalu lebar untuk tab).
	import favicon from '#lib/assets/favicon.png';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
</script>

<svelte:head>
	<link rel="icon" type="image/png" href={favicon} />
</svelte:head>

{@render children()}
