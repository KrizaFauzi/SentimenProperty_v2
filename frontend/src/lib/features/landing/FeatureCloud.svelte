<script lang="ts">
	import { cloudMode } from '#lib/features/dashboard/cloud.js';
	import type { PlacedWord } from '#lib/features/dashboard/cloud-layout.js';
	import type { CloudWord } from '#lib/features/dashboard/sample-data.js';

	// Word cloud contoh di kartu Fitur: tata letak d3-cloud yang sama dengan Ringkasan (cloud-layout.ts), tetapi
	// hanya tampilan, kata tidak bisa diklik. d3-cloud dimuat terpisah agar tidak memberatkan muat awal landing.
	let { words }: { words: CloudWord[] } = $props();

	const color = { pos: 'text-pos-ink', neu: 'text-neu-ink', neg: 'text-neg-ink' };

	let width = $state(0);
	let height = $state(0);
	let placed = $state.raw<PlacedWord[]>([]);
	let status = $state<'pending' | 'done' | 'failed'>('pending');
	const view = $derived(cloudMode(words.length > 0, status, placed.length));

	// Hitung ulang saat ukuran area berubah; hitungan lama dibatalkan (pola sama dengan WordCloud.svelte).
	$effect(() => {
		const list = words;
		const w = width;
		const h = height;
		if (!list.length || w <= 0 || h <= 0) return;
		let live = true;
		let frame = 0;
		const fail = (e: unknown) => {
			if (!live) return;
			console.error('Word cloud landing: tata letak gagal, memakai daftar biasa', e);
			status = 'failed';
		};
		void import('#lib/features/dashboard/cloud-layout.js')
			.then(async ({ cloudFontsReady, layoutCloud }) => {
				await cloudFontsReady().catch(() => undefined);
				if (!live) return;
				frame = requestAnimationFrame(() => {
					try {
						placed = layoutCloud(list, 'lemma', w, h).placed;
						status = 'done';
					} catch (e) {
						fail(e);
					}
				});
			})
			.catch(fail);
		return () => {
			live = false;
			cancelAnimationFrame(frame);
		};
	});
</script>

<div class="relative h-52 w-full overflow-hidden" bind:clientWidth={width} bind:clientHeight={height}>
	{#if view === 'list'}
		<ul class="flex h-full flex-wrap content-center justify-center gap-x-3 gap-y-1 font-bold">
			{#each words as w (w.lemma)}
				<li class={color[w.kind]}>{w.lemma}</li>
			{/each}
		</ul>
	{:else}
		<ul>
			{#each placed as w (w.lemma)}
				<!-- Dari jangkar d3-cloud (tengah, garis dasar), sama dengan WordCloud.svelte. -->
				<li
					class="absolute origin-top-left leading-none whitespace-nowrap {color[w.kind]}"
					style:left="{w.left + w.ox}px"
					style:top="{w.top + w.oy}px"
					style:transform="rotate({w.rotate}deg) translate(-50%, -{w.baseline}px)"
					style:font-size="{w.size}px"
					style:font-weight={w.weight}
				>
					{w.text}
				</li>
			{/each}
		</ul>
	{/if}
</div>
