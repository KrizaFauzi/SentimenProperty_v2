<script lang="ts">
	// Isi kartu yang datanya kosong: kerangka pucat sesuai bentuk isi kartu + satu kalimat yang
	// sama untuk semua kartu ("Belum ada data untuk ditampilkan."; `text` menggantinya, mis.
	// periode Ringkasan tanpa teks). Judul & subjudul kartu tetap dirender oleh kartunya sendiri.
	// Kerangka hanya hiasan (aria-hidden).
	type Shape = 'stat' | 'bar' | 'map' | 'rows' | 'words' | 'bars' | 'aspects' | 'texts' | 'cards';
	let {
		shape,
		text = 'Belum ada data untuk ditampilkan.',
		class: cls = ''
	}: { shape: Shape; text?: string; class?: string } = $props();

	const bar = 'rounded-full bg-surface-sunken';
	const rows = [72, 58, 80, 64, 70, 52];
	const words = [56, 84, 64, 48, 96, 72, 120, 60, 88, 52];
	const trend = [62, 70, 66, 78, 74, 86];
</script>

<div class="flex flex-col {cls}">
	<div class="pointer-events-none flex-1 opacity-70 select-none" aria-hidden="true">
		{#if shape === 'stat'}
			<div class="mt-1 h-[34px] w-24 rounded-md bg-surface-sunken"></div>
		{:else if shape === 'bar'}
			<div class="{bar} mt-3 h-2.5 w-full"></div>
		{:else if shape === 'map'}
			<div class="sp-ghost-map size-full min-h-60 rounded-lg"></div>
		{:else if shape === 'rows'}
			{#each rows as w, i (i)}
				<div class="flex min-h-11 items-center gap-3 border-b border-border">
					<div class="{bar} h-3" style:width="{w}%"></div>
					<div class="ml-auto h-6 w-16 shrink-0 rounded-full bg-surface-sunken"></div>
				</div>
			{/each}
		{:else if shape === 'words'}
			<div class="flex flex-wrap items-center justify-center gap-x-5 gap-y-3 px-2 py-8">
				{#each words as w, i (i)}
					<div
						class="rounded-lg bg-surface-sunken"
						style:width="{w}px"
						style:height="{18 + (i % 4) * 6}px"
					></div>
				{/each}
			</div>
		{:else if shape === 'bars'}
			<div class="mt-6 flex h-40 items-end gap-3">
				{#each trend as h, i (i)}
					<div class="flex-1 rounded-[4px] bg-surface-sunken" style:height="{h}%"></div>
				{/each}
			</div>
		{:else if shape === 'aspects'}
			{#each [0, 1, 2, 3] as i (i)}
				<div class="border-b border-border py-3">
					<div class="flex justify-between">
						<div class="{bar} h-3 w-24"></div>
						<div class="{bar} h-3 w-14"></div>
					</div>
					<div class="{bar} mt-3 h-2.5 w-full"></div>
				</div>
			{/each}
		{:else if shape === 'texts'}
			{#each [0, 1, 2] as i (i)}
				<div class="border-b border-border py-3">
					<div class="{bar} h-2.5 w-40"></div>
					<div class="{bar} mt-3 h-3 w-full"></div>
					<div class="{bar} mt-2 h-3 w-3/4"></div>
				</div>
			{/each}
		{:else if shape === 'cards'}
			<div class="flex gap-3 overflow-hidden">
				{#each [0, 1] as i (i)}
					<div class="w-[72%] max-w-72 shrink-0 rounded-2xl border border-border bg-surface p-4">
						<div class="{bar} h-3 w-14"></div>
						<div class="{bar} mt-3 h-4 w-32"></div>
						<div class="{bar} mt-3 h-3 w-24"></div>
					</div>
				{/each}
			</div>
		{/if}
	</div>
	<p
		class="text-ink-muted {shape === 'stat' || shape === 'bar'
			? 'mt-2 text-xs leading-[18px]'
			: 'mt-3 text-center text-sm leading-[22px]'}"
	>
		{text}
	</p>
</div>

<style>
	/* Area peta kosong: arsiran tipis (sama dengan EmptyDashboard), tanpa tile. */
	.sp-ghost-map {
		background: repeating-linear-gradient(
			45deg,
			var(--sp-surface-sunken) 0 2px,
			transparent 2px 10px
		);
		border: 1px solid var(--sp-border);
	}
</style>
