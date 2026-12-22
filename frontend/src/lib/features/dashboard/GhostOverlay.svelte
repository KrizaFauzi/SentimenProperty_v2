<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { IconName } from '#lib/ui/Icon.svelte';
	import NextStep from './NextStep.svelte';

	// Halaman kerja yang belum bisa dipakai, dengan gaya yang sama seperti EmptyDashboard: kerangka pucat
	// susunan halaman itu di belakang (`ghost`, hiasan saja), panel NextStep menempel di tengah layar.
	let {
		ghost,
		class: cls = '',
		...step
	}: {
		ghost: Snippet;
		icon: IconName;
		title: string;
		text: string;
		href: string;
		action: string;
		actionIcon?: IconName;
		class?: string;
	} = $props();
</script>

<div class="relative {cls}">
	<div class="pointer-events-none opacity-70 select-none" aria-hidden="true" inert>
		{@render ghost()}
	</div>
	<!-- Panel menempel di layar saat kerangka digulir. -->
	<div class="absolute inset-0 flex justify-center pt-24 nav:px-2 nav:pt-40">
		<NextStep {...step} class="sticky top-[calc(50dvh-120px)] h-fit shadow-soft" />
	</div>
</div>
