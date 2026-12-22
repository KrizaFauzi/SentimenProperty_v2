<script lang="ts">
	import type { PreviewItem } from '#lib/api.js';
	import Button from '#lib/ui/Button.svelte';
	import type { PreviewState } from './view';

	// Pratinjau preprocessing: baris contoh → tiap kata asli (atas) dan hasilnya (bawah). Data dari pemanggil
	// (API di mode sungguhan, kalimat contoh tetap di mode contoh tanpa `onmore`).
	let {
		items,
		state,
		onmore
	}: {
		items: PreviewItem[];
		state: PreviewState;
		/** Minta baris contoh lain; tanpa ini tombolnya tidak tampil. */
		onmore?: () => void;
	} = $props();

	const shown = $derived(items.filter((it) => it.tokens.length > 0));
</script>

<section class="rounded-xl border border-border bg-surface p-4" aria-labelledby="preview-title">
	<div class="flex items-center justify-between gap-4">
		<h2 id="preview-title" class="text-base leading-6 font-bold">Pratinjau preprocessing</h2>
		{#if onmore}
			<Button onclick={onmore} disabled={state === 'loading'}>Contoh lain</Button>
		{/if}
	</div>

	{#if state === 'error'}
		<p class="mt-3 text-sm leading-[22px] text-ink-muted" role="status">Pratinjau tidak tersedia.</p>
	{:else if state === 'loading' && shown.length === 0}
		<p class="mt-3 text-sm leading-[22px] text-ink-muted" role="status">Memuat pratinjau…</p>
	{:else if shown.length === 0}
		<p class="mt-3 text-sm leading-[22px] text-ink-muted">Belum ada contoh teks.</p>
	{:else}
		<div class="mt-3 grid gap-4" aria-live="polite">
			{#each shown as it, n (n)}
				<ol class="flex flex-wrap gap-2" aria-label="Hasil per kata, contoh {n + 1}">
					{#each it.tokens as t, i (i)}
						{@const changed = t.result !== t.original}
						<li
							class="flex flex-col items-center rounded-lg border px-3 py-2 font-mono text-[13px] leading-5 {changed
								? 'border-brand/60 bg-brand-tint'
								: 'border-border'}"
						>
							<span class="text-ink-muted">{t.original}</span>
							<span class="sr-only">{changed ? 'menjadi' : 'tetap'}</span>
							<span class="font-semibold text-ink">{t.result ?? 'dibuang'}</span>
						</li>
					{/each}
				</ol>
			{/each}
		</div>
	{/if}

	<p class="mt-3 text-xs leading-[18px] font-medium text-ink-muted">
		Atas: kata asli. Bawah: hasil. Kotak merah berarti berubah.
	</p>
</section>
