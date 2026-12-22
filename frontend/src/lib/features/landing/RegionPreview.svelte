<script lang="ts">
	import { animate } from 'motion';
	import { classify, formatNumber, pct, total, wrapIndex, type Counts } from '#lib/sentiment.js';
	import PillButton from '#lib/ui/PillButton.svelte';
	import SentimentChip from '#lib/ui/SentimentChip.svelte';
	import { coverflowOffset, coverflowPose } from './coverflow';
	import RegionMap from './RegionMap.svelte';
	import { regionMarkers, regions } from './sample-data';

	let { index = $bindable(0) }: { index?: number } = $props();

	const region = $derived(regions[index]);

	const cards = regions.map((r) => {
		const n = total(r.counts);
		return {
			...r,
			kind: classify(r.counts),
			stats: statsOf(r.counts, n)
		};
	});

	function statsOf(c: Counts, n: number) {
		return [
			{ value: formatNumber(n), label: 'Teks' },
			{ value: pct(c.pos, n), label: 'Positif' },
			{ value: pct(c.neu, n), label: 'Netral' },
			{ value: pct(c.neg, n), label: 'Negatif' }
		];
	}

	const go = (i: number) => (index = wrapIndex(i, regions.length));

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'ArrowLeft') go(index - 1);
		else if (e.key === 'ArrowRight') go(index + 1);
		else return;
		e.preventDefault();
	}

	// --- Coverflow (Motion) ---------------------------------------------------
	const cardEls: HTMLElement[] = [];
	const veilEls: HTMLElement[] = [];
	const lastOffset: (number | undefined)[] = [];

	$effect(() => {
		const active = index;
		const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;

		cardEls.forEach((el, i) => {
			const off = coverflowOffset(i, active, cardEls.length);
			const prev = lastOffset[i];
			const pose = coverflowPose(off);
			const first = prev === undefined;
			lastOffset[i] = off;
			el.style.zIndex = String(pose.zIndex);

			// Lompat lebih dari satu posisi (mis. putaran balik atau klik titik jauh):
			// muncul dari sisi tujuan, jangan melintas di depan kartu tengah.
			if (prev !== undefined && !reduce && Math.abs(off - prev) > 1) {
				const from = coverflowPose(off + Math.sign(off || 1));
				animate(el, { x: from.x, rotateY: from.rotateY, scale: from.scale, opacity: 0 }, { duration: 0 });
			}

			const t = first || reduce ? { duration: 0 } : { type: 'spring' as const, bounce: 0.18, duration: 0.65 };
			animate(el, { x: pose.x, rotateY: pose.rotateY, scale: pose.scale, opacity: pose.opacity }, t);
			animate(veilEls[i], { opacity: pose.veil }, first || reduce ? { duration: 0 } : { duration: 0.4 });
		});
	});
</script>

<section id="preview" aria-labelledby="preview-title" class="container-page scroll-mt-6 pt-14">
	<div class="flex flex-wrap items-start justify-between gap-4">
		<h2
			id="preview-title"
			class="text-[clamp(1.75rem,4vw,2.25rem)] leading-[1.1] font-bold tracking-[-0.03em]"
		>
			Suara warga.<br /><span class="text-brand-ink">Terbaca per daerah.</span>
		</h2>
		<p class="text-xs font-medium text-ink-muted">Data hanyalah contoh</p>
	</div>

	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<div
		role="region"
		aria-roledescription="carousel"
		aria-label="Contoh sentimen per daerah"
		{onkeydown}
		class="mt-5"
	>
		<p class="sr-only" aria-live="polite">
			{region.name}, {region.interpretation}
		</p>

		<!-- Semua kartu ditumpuk di satu sel grid: tinggi panggung = kartu tertinggi. -->
		<div class="grid [perspective:1600px]">
			{#each cards as c, i (c.id)}
				{@const active = i === index}
				<!-- Kartu samping bisa diklik; navigasi keyboard lewat panah & titik di bawah. -->
				<article
					bind:this={cardEls[i]}
					aria-hidden={active ? undefined : 'true'}
					onclick={active ? undefined : () => go(i)}
					class="relative col-start-1 row-start-1 mx-auto grid w-[86%] overflow-hidden rounded-card border border-border bg-surface shadow-[var(--sp-shadow-soft)] md:w-[78%] md:grid-cols-[7fr_5fr] {active
						? ''
						: 'cursor-pointer'}"
				>
					<div class="flex items-center bg-bg/70 p-5 md:p-8">
						<!-- Tiap kartu punya peta sendiri, terkunci di daerahnya seperti gambar. -->
						<RegionMap
							regions={regionMarkers}
							focus={c.id}
							locked
							label="Peta contoh, {c.name} disorot"
						/>
					</div>
					<div class="p-6 md:p-8">
						<SentimentChip kind={c.kind} />
						<h3 class="mt-3 text-[26px] leading-[30px] font-bold tracking-[-0.02em]">{c.name}</h3>
						<p class="mt-1 text-xs font-semibold">Aspek utama: {c.mainAspect}</p>
						<p class="mt-4 border-b border-border pb-4 text-[13px] text-ink-muted">
							Kata yang sering muncul: {c.topWords.join(' · ')}
						</p>
						<dl class="mt-4 grid grid-cols-3 gap-x-4 gap-y-3 border-b border-border pb-4">
							{#each c.stats as s (s.label)}
								<div class="flex flex-col-reverse gap-1">
									<dt class="text-[11px] text-ink-muted">{s.label}</dt>
									<dd class="font-mono text-[13px] font-semibold">{s.value}</dd>
								</div>
							{/each}
						</dl>
						<div class="mt-5 border-l-2 border-brand pl-3">
							<p class="text-[11px] text-ink-muted">Interpretasi</p>
							<p class="mt-1 text-[15px] leading-6 font-semibold">{c.interpretation}</p>
						</div>
					</div>
					<div
						bind:this={veilEls[i]}
						class="pointer-events-none absolute inset-0 bg-bg opacity-0"
						aria-hidden="true"
					></div>
				</article>
			{/each}
		</div>


		<div class="mt-5 flex items-center justify-center gap-5">
			<PillButton variant="ghost" icon="arrow-left" label="Daerah sebelumnya" onclick={() => go(index - 1)} />
			<div class="flex gap-1">
				{#each regions as r, i (r.name)}
					<button
						type="button"
						onclick={() => go(i)}
						aria-label="Tampilkan {r.name}"
						aria-current={i === index ? 'true' : undefined}
						class="grid size-6 place-items-center rounded-full"
					>
						<span
							class="size-2 rounded-full transition-colors {i === index
								? 'bg-brand'
								: 'bg-ink-muted/50'}"
						></span>
					</button>
				{/each}
			</div>
			<PillButton variant="ghost" icon="arrow-right" label="Daerah berikutnya" onclick={() => go(index + 1)} />
		</div>
	</div>
</section>

