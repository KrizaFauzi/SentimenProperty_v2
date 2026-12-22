<script lang="ts">
	import { links } from '#lib/links.js';
	import PillButton from '#lib/ui/PillButton.svelte';
	import { animate, inView, scroll, stagger, type AnimationSequence } from 'motion';
	import { onMount } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import SectionHeader from './SectionHeader.svelte';
	import { steps, tokenPairs } from './sample-data';
	import { stepSegments } from './scroll-effects';

	const card = 'rounded-card border border-border bg-surface p-6';

	let pinEl: HTMLDivElement;
	let contentEl: HTMLDivElement;
	let stepsEl: HTMLOListElement;
	let fillEl: HTMLDivElement;
	let cardEls: HTMLLIElement[] = [];
	let resultEl: HTMLElement;
	let ctaEl: HTMLElement;
	let tokensEl: HTMLUListElement;

	// Seluruh section (judul, garis, kartu langkah, kartu hasil, CTA) ditahan (sticky)
	// hanya bila muat di tinggi layar; kalau tidak, sebagian akan terpotong.
	// Diukur langsung, bukan lewat lebar layar: tingginya bergantung tata letak.
	const FIT_MARGIN = 32;
	const reduce = new MediaQuery('(prefers-reduced-motion: reduce)');
	let contentH = $state(0);
	let viewH = $state(0);
	const pinned = $derived(contentH > 0 && contentH + FIT_MARGIN <= viewH && !reduce.current);

	// Panjang scroll selama ditahan, per "satuan" timeline, dalam persen tinggi layar.
	// Satuan: kartu 2, 3, 4, kartu hasil, token, CTA = 6, lalu jeda sebelum lepas.
	const PER_UNIT = 40;
	const UNITS = 6;
	const HOLD = 0.5;
	const scrollLen = $derived(((UNITS + HOLD) * PER_UNIT * viewH) / 100);
	// Kotak sticky setinggi isinya (bukan setinggi layar) agar tidak menyisakan
	// ruang kosong saat lepas; `top` menaruhnya di tengah layar selama ditahan.
	const pinTop = $derived(Math.max(0, (viewH - contentH) / 2));

	onMount(() => {
		const check = () => {
			contentH = contentEl.offsetHeight;
			viewH = innerHeight;
		};
		check();
		const ro = new ResizeObserver(check);
		ro.observe(contentEl);
		addEventListener('resize', check);
		return () => {
			ro.disconnect();
			removeEventListener('resize', check);
		};
	});

	const tokenParts = () => ({
		cleans: [...tokensEl.querySelectorAll<HTMLElement>('[data-clean]')],
		marks: [...tokensEl.querySelectorAll<HTMLElement>('[data-mark]')]
	});

	/** Keadaan akhir: dipakai saat mode berganti (mis. jendela diubah ukurannya). */
	function reset() {
		const { cleans, marks } = tokenParts();
		const now = { duration: 0 };
		animate(fillEl, { scaleX: 1 }, now);
		animate([...cardEls, resultEl, ctaEl, ...cleans], { opacity: 1, y: 0 }, now);
		animate(marks, { opacity: 1 }, now);
	}

	const appear = (el: Element, at: number, duration = 1): AnimationSequence[number] => [
		el,
		{ opacity: [0, 1], y: [32, 0] },
		{ at, duration, ease: 'easeOut' }
	];

	$effect(() => {
		if (reduce.current) return;
		const n = steps.length;
		const { cleans, marks } = tokenParts();

		if (pinned) {
			// Ditahan: mulai dengan kartu 1; tiap scroll memunculkan kartu 2, 3, 4,
			// lalu kartu hasil (bentuk bersih token muncul, kata yang berubah disorot),
			// lalu CTA. Semua terikat posisi scroll (bisa maju-mundur).
			const seg = stepSegments(n - 1, 0.1);
			const tokensAt = n - 1 + 0.6;
			const marksAt = tokensAt + cleans.length * 0.12 + 0.2;
			const timeline = animate([
				[fillEl, { scaleX: [1 / n, 1] }, { at: 0, duration: n - 1, ease: 'linear' }],
				...cardEls.slice(1).map((el, i) => appear(el, seg[i].at, seg[i].duration)),
				appear(resultEl, n - 1),
				...cleans.map((el, i): AnimationSequence[number] => [
					el,
					{ opacity: [0, 1], y: [6, 0] },
					{ at: tokensAt + i * 0.12, duration: 0.3 }
				]),
				...marks.map((el, i): AnimationSequence[number] => [
					el,
					{ opacity: [0, 1] },
					{ at: marksAt + i * 0.2, duration: 0.4 }
				]),
				appear(ctaEl, UNITS - 1),
				[fillEl, { scaleX: [1, 1] }, { at: UNITS, duration: HOLD }]
			]);
			const stop = scroll(timeline, {
				target: pinEl,
				offset: [`start ${pinTop}px`, `end ${pinTop + contentH}px`]
			});
			return () => {
				stop();
				reset();
			};
		}

		// Tidak ditahan: garis & kartu langkah muncul sepanjang scroll biasa
		// (mulai saat kartu masuk dari bawah layar, selesai saat bawahnya di 35%).
		const seg = stepSegments(n, 0.1);
		const timeline = animate([
			[fillEl, { scaleX: [0, 1] }, { at: 0, duration: n, ease: 'linear' }],
			...cardEls.map((el, i) => appear(el, seg[i].at, seg[i].duration))
		]);
		const stop = scroll(timeline, { target: stepsEl, offset: ['start 1', 'end 0.35'] });

		// Token: sekali saja, saat daftarnya terlihat.
		animate(cleans, { opacity: 0, y: 6 }, { duration: 0 });
		animate(marks, { opacity: 0 }, { duration: 0 });
		const stopTokens = inView(
			tokensEl,
			() => {
				stopTokens();
				animate(cleans, { opacity: 1, y: 0 }, { duration: 0.35, delay: stagger(0.1) });
				animate(
					marks,
					{ opacity: 1 },
					{ duration: 0.4, delay: stagger(0.15, { startDelay: cleans.length * 0.1 + 0.15 }) }
				);
			},
			{ amount: 0.6 }
		);
		return () => {
			stop();
			stopTokens();
			reset();
		};
	});
</script>

<section aria-labelledby="cara-kerja-title" id="cara-kerja" class="container-page scroll-mt-6 pt-20">
	<!-- Saat ditahan: pembungkus = tinggi isi + panjang scroll; isinya sticky di tengah layar. -->
	<div bind:this={pinEl} style:height={pinned ? `${contentH + scrollLen}px` : undefined}>
		<div class={pinned ? 'sticky' : ''} style:top={pinned ? `${pinTop}px` : undefined}>
			<!-- Diukur untuk menentukan apakah muat; tingginya tidak berubah saat ditahan. -->
			<div bind:this={contentEl}>
				<SectionHeader id="cara-kerja-title" label="Cara kerja" title="Dari teks mentah ke keputusan" />

				<div class="mt-6 h-1 overflow-hidden rounded-full bg-border" aria-hidden="true">
					<div bind:this={fillEl} class="h-full origin-left rounded-full bg-brand"></div>
				</div>
				<ol bind:this={stepsEl} class="mt-3 grid grid-cols-2 gap-3 sm:gap-5 lg:grid-cols-4">
					{#each steps as s, i (s.title)}
						<li bind:this={cardEls[i]} class={card}>
							<p class="text-[44px] leading-[48px] font-bold text-brand-ink" aria-hidden="true">{i + 1}</p>
							<h3 class="mt-6 text-[15px] font-bold">{s.title}</h3>
							<p class="mt-2 text-[13px] leading-5 text-ink-muted">{s.body}</p>
						</li>
					{/each}
				</ol>

				<div class="mt-5 grid gap-5 md:grid-cols-12">
					<article bind:this={resultEl} class="{card} md:col-span-7">
						<h3 class="text-lg font-bold tracking-[-0.01em]">Hasilnya bisa diperiksa</h3>
						<p class="mt-3 text-[13px] text-ink-muted">
							Anda melihat kata mana yang berubah, bukan hanya skor akhirnya.
						</p>
						<ul bind:this={tokensEl} class="mt-4 flex flex-wrap gap-2 font-mono text-[11px]">
							{#each tokenPairs as t (t.raw)}
								{@const changed = t.raw !== t.clean}
								<li class="relative isolate grid gap-0.5 rounded-lg border border-border px-2.5 py-1.5 text-center">
									{#if changed}
										<!-- Sorotan terpisah agar bisa dimunculkan lewat opacity tanpa menghitung warna di JS. -->
										<span
											data-mark
											class="pointer-events-none absolute -inset-px -z-10 rounded-lg border border-brand bg-brand-tint"
											aria-hidden="true"
										></span>
									{/if}
									<span class="text-ink-muted">{t.raw}</span>
									<span data-clean class="font-semibold">
										{#if changed}<span class="sr-only">menjadi </span>{/if}{t.clean}
									</span>
								</li>
							{/each}
						</ul>
					</article>

					<article bind:this={ctaEl} class="{card} md:col-span-5">
						<h3 class="text-lg font-bold tracking-[-0.01em]">Mulai dari data yang Anda punya</h3>
						<p class="mt-3 max-w-[40ch] text-[13px] leading-5 text-ink-muted">
							Skor adalah perkiraan, selalu ditampilkan bersama periode dan jumlah teksnya.
						</p>
						<PillButton href={links.uploadDataset} icon="upload" class="mt-5">Unggah dataset</PillButton>
					</article>
				</div>
			</div>
		</div>
	</div>
</section>
