<script lang="ts">
	import Button from '#lib/ui/Button.svelte';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';
	import CardEmpty from './CardEmpty.svelte';
	import { cloudMode } from './cloud';
	import { cloudFontsReady, layoutCloud, type PlacedWord } from './cloud-layout';
	import { wordsReady } from './dashboard';
	import type { CloudWord } from './sample-data';

	// Word cloud: ukuran = frekuensi, warna = kecenderungan sentimen (SYSTEM DESIGN.md §6). Tata letak dari
	// d3-cloud (cloud-layout.ts): lima kata teratas mendatar, sisanya 0°/90°. Tiap kata tetap tombol yang
	// diletakkan absolut; klik menyaring daftar teks, klik lagi melepas. Urutan tombol = frekuensi turun.
	// Tanpa lematisasi (data sungguhan): lemma = kata asli, jadi tombol "Lemma / Kata asli" tidak ada.
	let {
		words,
		lemmatized,
		selected,
		onselect
	}: {
		words: CloudWord[];
		lemmatized: boolean;
		selected?: string;
		onselect: (lemma: string | undefined) => void;
	} = $props();

	let mode = $state<'lemma' | 'original'>('lemma');
	const ready = $derived(wordsReady(words));
	const color = { pos: 'text-pos-ink', neu: 'text-neu-ink', neg: 'text-neg-ink' };

	let width = $state(0);
	let height = $state(0);
	let placed = $state.raw<PlacedWord[]>([]);
	let status = $state<'pending' | 'done' | 'failed'>('pending');
	const view = $derived(cloudMode(ready, status, placed.length));
	// Daftar cadangan (d3-cloud gagal): urut frekuensi turun, sama dengan urutan Tab awan.
	const fallback = $derived([...words].sort((a, b) => b.count - a.count));

	// Hitung ulang saat kata, mode, atau ukuran area berubah. Menunggu font (ukuran canvas d3-cloud = ukuran
	// tombol), lalu satu kali per frame: saat jendela ditarik, ukuran berubah tiap frame. Pembersihan efek membatalkan
	// hitungan lama, jadi hasil basi atau hasil setelah komponen dilepas tidak pernah ditulis.
	$effect(() => {
		const list = words;
		const m = mode;
		const w = width;
		const h = height;
		if (!ready || w <= 0 || h <= 0) return;
		let live = true;
		let frame = 0;
		void cloudFontsReady()
			.catch(() => undefined)
			.then(() => {
				if (!live) return;
				frame = requestAnimationFrame(() => {
					if (!live) return;
					try {
						placed = layoutCloud(list, m, w, h).placed;
						status = 'done';
					} catch (e) {
						console.error('Word cloud: tata letak gagal, memakai daftar biasa', e);
						status = 'failed';
					}
				});
			});
		return () => {
			live = false;
			cancelAnimationFrame(frame);
		};
	});
</script>

<section class="flex flex-col rounded-xl border border-border bg-surface p-4" aria-labelledby="wc-title">
	<div class="flex flex-wrap items-start justify-between gap-3">
		<div>
			<h2 id="wc-title" class="text-base leading-6 font-bold">Word cloud</h2>
			<p class="text-xs leading-[18px] text-ink-muted">
				Semua daerah · klik kata untuk menyaring daftar
			</p>
		</div>
		{#if ready && lemmatized}
		<div class="flex gap-2" role="group" aria-label="Bentuk kata">
			<Button pressed={mode === 'lemma'} onclick={() => (mode = 'lemma')}>Lemma</Button>
			<Button pressed={mode === 'original'} onclick={() => (mode = 'original')}>Kata asli</Button>
		</div>
		{/if}
	</div>

	{#if !ready}
		<CardEmpty shape="words" class="my-auto" />
	{:else}
	<div class="relative my-3 h-60 w-full overflow-hidden nav:h-70" bind:clientWidth={width} bind:clientHeight={height}>
		{#if view === 'list'}
			<ul class="flex h-full flex-wrap content-start gap-x-3 gap-y-1 overflow-y-auto">
				{#each fallback as w (w.lemma)}
					{@const on = selected === w.lemma}
					{@const text = mode === 'lemma' ? w.lemma : w.original}
					<li>
						<button
							type="button"
							aria-pressed={on}
							aria-label="{text}, {SENTIMENT_LABEL[w.kind].text}, {w.count} kali"
							onclick={() => onselect(on ? undefined : w.lemma)}
							class="cursor-pointer rounded-sm text-base font-bold transition-opacity hover:underline {color[
								w.kind
							]} {selected && !on ? 'opacity-35' : ''} {on ? 'underline decoration-2 underline-offset-4' : ''}"
							>{text}</button
						>
					</li>
				{/each}
			</ul>
		{:else}
			<ul class="absolute inset-0">
				{#each placed as w (w.lemma)}
					{@const on = selected === w.lemma}
					<!-- Tombol = kotak mask d3-cloud (tidak bertumpuk, selalu di dalam area): area klik dan cincin fokus
					     (offset ke dalam) tidak menimpa kata lain. Teks digambar seperti d3-cloud di canvas: dari jangkar
					     (tengah, garis dasar), diputar, lalu digeser setengah lebar ke kiri dan setinggi `baseline` ke atas. -->
					<li
						class="absolute"
						style:left="{w.left}px"
						style:top="{w.top}px"
						style:width="{w.width}px"
						style:height="{w.height}px"
					>
						<button
							type="button"
							aria-pressed={on}
							aria-label="{w.text}, {SENTIMENT_LABEL[w.kind].text}, {w.count} kali"
							onclick={() => onselect(on ? undefined : w.lemma)}
							class="group relative block size-full cursor-pointer rounded-sm p-0 transition-opacity focus-visible:outline-offset-[-2px] {color[
								w.kind
							]} {selected && !on ? 'opacity-35' : ''}"
						>
							<span
								class="pointer-events-none absolute origin-top-left leading-none whitespace-nowrap group-hover:underline {on
									? 'underline decoration-2 underline-offset-4'
									: ''}"
								style:left="{w.ox}px"
								style:top="{w.oy}px"
								style:transform="rotate({w.rotate}deg) translate(-50%, -{w.baseline}px)"
								style:font-size="{w.size}px"
								style:font-weight={w.weight}>{w.text}</span
							>
						</button>
					</li>
				{/each}
			</ul>
		{/if}
	</div>

	<p class="text-xs leading-[18px] text-ink-muted">
		Ukuran = frekuensi. Warna = kecenderungan:
		<span class="font-semibold text-neg-ink">▼ negatif</span>,
		<span class="font-semibold text-neu-ink">● netral</span>,
		<span class="font-semibold text-pos-ink">▲ positif</span>.
	</p>
	{/if}
</section>
