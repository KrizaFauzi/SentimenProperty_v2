<script lang="ts">
	import Icon from '#lib/ui/Icon.svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import DashboardShell from './DashboardShell.svelte';
	import { nextStep, type PipelineStep } from './pipeline';

	// Dashboard tanpa data: kerangka kartu tetap ada (pucat, hiasan saja) agar halaman tetap terasa
	// dashboard; di tengahnya langkah berikutnya menuju data (`step`, lihat pipeline.ts).
	// `loading` = kerangka yang sama tanpa pesan, selama data dimuat.
	// `page` = halaman dashboard yang kosong; kerangka mengikuti susunan halaman itu.
	let {
		loading = false,
		page = 'summary',
		step = nextStep(null)
	}: { loading?: boolean; page?: 'summary' | 'map'; step?: PipelineStep } = $props();
	const isMap = $derived(page === 'map');
	const filterWidths = [[56, 64, 64], [72, 80], [64, 80, 72, 80], [96, 64, 104, 64, 88, 60, 80]];
	// Kerangka mengikuti susunan yang akan tampil: desktop atau HP (≤ 600px, breakpoint `nav`).
	const wide = new MediaQuery('min-width: 37.5625rem');

	const ghost = 'rounded-xl border border-border bg-surface p-4';
	const bar = 'rounded-full bg-surface-sunken';
	// Tinggi batang tren & lebar baris dibuat bervariasi agar kerangka tidak terlihat seragam.
	const trendBars = [62, 70, 66, 78, 74, 86];
	const rows = [72, 58, 80, 64, 70, 52, 76, 60];
	const words = [
		[56, 18],
		[84, 22],
		[64, 30],
		[48, 18],
		[96, 34],
		[72, 22],
		[120, 40],
		[60, 26],
		[88, 30],
		[52, 20]
	];
</script>

<DashboardShell active={page}>
	<div aria-busy={loading}>
		<h1 class="text-[26px] leading-[30px] font-extrabold tracking-[-0.03em] nav:text-[34px] nav:leading-10">
			{isMap ? 'Peta Daerah' : wide.current ? 'Ringkasan sentimen' : 'Ringkasan'}
		</h1>
		{#if loading}<p class="sr-only" role="status">Memuat {isMap ? 'peta daerah' : 'ringkasan'}…</p>{/if}

		<div class="relative mt-6">
			<!-- Kerangka: susunan kartu dashboard yang sebenarnya, tanpa isi. -->
			{#if isMap && !wide.current}
				<!-- Peta Daerah HP: periode + filter, peta, rincian, daftar daerah. -->
				<div
					class="pointer-events-none select-none {loading ? '' : 'opacity-70'}"
					aria-hidden="true"
					inert
				>
					<div class="flex gap-2">
						<div class="h-[54px] flex-1 rounded-2xl border border-border bg-surface-sunken"></div>
						<div class="h-[54px] w-24 rounded-2xl border border-border bg-surface"></div>
					</div>
					<div class="mt-4 rounded-2xl border border-border bg-surface p-4">
						<div class="{bar} h-4 w-40"></div>
						<div class="sp-ghost-map mt-3 h-64 rounded-lg"></div>
					</div>
					<div class="mt-4 rounded-2xl border border-border bg-surface p-4">
						<div class="{bar} h-3 w-14"></div>
						<div class="mt-2 h-6 w-36 rounded-md bg-surface-sunken"></div>
						<div class="mt-3 flex justify-between">
							<div class="{bar} h-3 w-28"></div>
							<div class="h-7 w-16 rounded-md bg-surface-sunken"></div>
						</div>
					</div>
					<div class="{bar} mt-6 h-4 w-28"></div>
					<div class="mt-2 rounded-2xl border border-border bg-surface px-4">
						{#each rows.slice(0, 5) as w, i (i)}
							<div class="flex min-h-14 items-center gap-3 border-b border-border last:border-b-0">
								<div class="flex-1">
									<div class="{bar} h-3" style:width="{w}%"></div>
									<div class="{bar} mt-2 h-2.5 w-16"></div>
								</div>
								<div class="{bar} h-3 w-14"></div>
							</div>
						{/each}
					</div>
				</div>
			{:else if isMap}
				<!-- Peta Daerah: filter, peta + rincian, tabel daerah × aspek. -->
				<div
					class="pointer-events-none grid gap-6 select-none {loading ? '' : 'opacity-70'}"
					aria-hidden="true"
					inert
				>
					<div class={ghost}>
						<div class="flex flex-wrap gap-x-8 gap-y-4">
							{#each filterWidths.slice(0, 3) as group, g (g)}
								<div>
									<div class="{bar} h-3 w-16"></div>
									<div class="mt-2 flex gap-2">
										{#each group as w, i (i)}
											<div class="h-11 rounded-lg bg-surface-sunken" style:width="{w}px"></div>
										{/each}
									</div>
								</div>
							{/each}
						</div>
						<div class="{bar} mt-4 h-3 w-12"></div>
						<div class="mt-2 flex flex-wrap gap-2">
							{#each filterWidths[3] as w, i (i)}
								<div class="h-11 rounded-lg bg-surface-sunken" style:width="{w}px"></div>
							{/each}
						</div>
					</div>
					<div class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_320px] lg:items-start">
						<div class="{ghost} flex h-[600px] flex-col">
							<div class="{bar} h-4 w-44"></div>
							<div class="sp-ghost-map mt-4 flex-1 rounded-lg"></div>
						</div>
						<div class={ghost}>
							<div class="{bar} h-3 w-14"></div>
							<div class="mt-3 h-7 w-40 rounded-md bg-surface-sunken"></div>
							<div class="mt-4 h-8 w-20 rounded-md bg-surface-sunken"></div>
							<div class="{bar} mt-4 h-2.5 w-full"></div>
							{#each [0, 1, 2] as i (i)}
								<div class="border-b border-border py-3">
									<div class="{bar} h-3 w-full"></div>
									<div class="{bar} mt-2 h-3 w-3/4"></div>
								</div>
							{/each}
						</div>
					</div>
					<div class={ghost}>
						<div class="{bar} h-4 w-32"></div>
						{#each rows as w, i (i)}
							<div class="mt-2 flex items-center gap-1">
								<div class="w-40 shrink-0"><div class="{bar} h-3" style:width="{w}%"></div></div>
								{#each [0, 1, 2, 3, 4, 5] as j (j)}
									<div class="h-11 flex-1 rounded bg-surface-sunken"></div>
								{/each}
							</div>
						{/each}
					</div>
				</div>
			{:else if !wide.current}
				<div
					class="pointer-events-none select-none {loading ? '' : 'opacity-70'}"
					aria-hidden="true"
					inert
				>
					<!-- Sentimen keseluruhan -->
					<div class="rounded-2xl border border-border bg-surface p-4">
						<div class="{bar} h-3 w-36"></div>
						<div class="mt-3 flex justify-between">
							<div class="h-7 w-32 rounded-md bg-surface-sunken"></div>
							<div class="h-7 w-16 rounded-md bg-surface-sunken"></div>
						</div>
						<div class="{bar} mt-4 h-3 w-full"></div>
						<div class="mt-4 h-11 rounded-xl bg-surface-sunken"></div>
					</div>
					<!-- Perlu perhatian -->
					<div class="{bar} mt-6 h-4 w-32"></div>
					<div class="-mr-4 mt-3 flex gap-3 overflow-hidden">
						{#each [0, 1] as i (i)}
							<div class="w-[72%] shrink-0 rounded-2xl border border-border bg-surface p-4">
								<div class="{bar} h-3 w-14"></div>
								<div class="{bar} mt-3 h-4 w-32"></div>
								<div class="{bar} mt-3 h-3 w-24"></div>
							</div>
						{/each}
					</div>
					<!-- Tab + daftar daerah -->
					<div class="mt-6 h-[54px] rounded-2xl border border-border bg-surface-sunken"></div>
					<div class="mt-3 rounded-2xl border border-border bg-surface px-4">
						{#each rows as w, i (i)}
							<div class="flex min-h-16 items-center gap-3 border-b border-border last:border-b-0">
								<div class="flex-1">
									<div class="{bar} h-3" style:width="{w}%"></div>
									<div class="{bar} mt-2 h-2.5 w-16"></div>
								</div>
								<div class="{bar} h-3 w-14"></div>
							</div>
						{/each}
					</div>
				</div>
			{:else}
			<div
				class="pointer-events-none grid grid-cols-12 gap-4 select-none xl:gap-6 {loading
					? ''
					: 'opacity-70'}"
				aria-hidden="true"
				inert
			>
				{#each [0, 1, 2, 3] as i (i)}
					<div class="{ghost} col-span-12 sm:col-span-6 xl:col-span-3">
						<div class="{bar} h-3 w-28"></div>
						<div class="mt-3 h-8 w-24 rounded-md bg-surface-sunken"></div>
						<div class="{bar} mt-3 h-3 w-36"></div>
					</div>
				{/each}

				<div class="{ghost} col-span-12 flex min-h-[460px] flex-col nav:min-h-[620px] xl:col-span-9">
					<div class="{bar} h-4 w-44"></div>
					<div class="sp-ghost-map mt-4 flex-1 rounded-lg"></div>
				</div>
				<div class="{ghost} col-span-12 xl:col-span-3">
					<div class="{bar} h-4 w-36"></div>
					{#each rows as w, i (i)}
						<div class="flex items-center gap-3 border-b border-border py-3.5">
							<div class="{bar} h-3" style:width="{w}%"></div>
							<div class="ml-auto h-6 w-16 shrink-0 rounded-full bg-surface-sunken"></div>
						</div>
					{/each}
				</div>

				<div class="{ghost} col-span-12 lg:col-span-7">
					<div class="{bar} h-4 w-32"></div>
					<div class="flex flex-wrap items-center justify-center gap-x-6 gap-y-4 px-4 py-10">
						{#each words as [w, h], i (i)}
							<div class="rounded-lg bg-surface-sunken" style:width="{w}px" style:height="{h}px"></div>
						{/each}
					</div>
				</div>
				<div class="{ghost} col-span-12 lg:col-span-5">
					<div class="{bar} h-4 w-32"></div>
					<div class="mt-6 flex h-44 items-end gap-3">
						{#each trendBars as h, i (i)}
							<div class="flex-1 rounded-[4px] bg-surface-sunken" style:height="{h}%"></div>
						{/each}
					</div>
				</div>
			</div>
			{/if}

			{#if !loading}
				<!-- Pesan: menempel di layar saat kerangka digulir, posisi awal di atas area peta. -->
				<div class="absolute inset-0 flex justify-center pt-24 nav:px-2 nav:pt-40">
					<section
						class="sticky top-[calc(50dvh-120px)] h-fit w-full max-w-110 rounded-xl border border-border bg-surface p-6 text-center shadow-soft nav:p-8"
						aria-labelledby="empty-title"
					>
						<span
							class="mx-auto flex size-12 items-center justify-center rounded-full bg-brand-tint text-brand-ink"
						>
							<Icon name={step.icon} size={22} />
						</span>
						<h2 id="empty-title" class="mt-4 text-lg leading-7 font-bold">{step.title}</h2>
						<p class="mt-2 text-sm leading-[22px] text-ink-muted">{step.text}</p>
						<a
							href={step.href}
							class="mt-6 inline-flex h-11 items-center justify-center gap-2 rounded-lg border border-brand bg-brand px-4 text-sm leading-[22px] font-semibold text-on-brand transition-colors hover:border-brand-hover hover:bg-brand-hover"
						>
							<Icon name={step.actionIcon} />
							{step.action}
						</a>
					</section>
				</div>
			{/if}
		</div>
	</div>
</DashboardShell>

<style>
	/* Area peta kosong: arsiran tipis seperti legenda "Data kurang", tanpa tile. */
	.sp-ghost-map {
		background: repeating-linear-gradient(
			45deg,
			var(--sp-surface-sunken) 0 2px,
			transparent 2px 10px
		);
		border: 1px solid var(--sp-border);
	}
</style>
