<script lang="ts">
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';

	// Kontrol halaman Peringkat daerah (desktop & HP): ‹ "11–20 dari 23 daerah" ›. Tidak dirender bila
	// hanya satu halaman. Tombol di ujung memakai aria-disabled (bukan `disabled`) agar fokus keyboard
	// tidak hilang saat tombol yang sedang difokus menjadi tidak aktif.
	let {
		page,
		totalPages,
		label,
		busy = false,
		onpage
	}: {
		page: number;
		totalPages: number;
		/** Teks tengah, dari `rangeLabel()`. */
		label: string;
		/** Halaman lain sedang dimuat. */
		busy?: boolean;
		onpage: (n: number) => void;
	} = $props();

	const atFirst = $derived(page <= 1);
	const atLast = $derived(page >= totalPages);
	const off = 'cursor-not-allowed opacity-40 hover:bg-surface';
</script>

{#if totalPages > 1}
	<nav aria-label="Halaman peringkat daerah" class="mt-3 flex items-center justify-between gap-2">
		<Button
			class="w-11 px-0 {atFirst ? off : ''}"
			aria-label="Halaman sebelumnya"
			aria-disabled={atFirst}
			onclick={() => {
				if (!atFirst) onpage(page - 1);
			}}
		>
			<Icon name="arrow-left" size={16} />
		</Button>
		<span class="font-mono text-xs leading-[18px] text-ink-muted" aria-live="polite" aria-busy={busy}>
			{label}
		</span>
		<Button
			class="w-11 px-0 {atLast ? off : ''}"
			aria-label="Halaman berikutnya"
			aria-disabled={atLast}
			onclick={() => {
				if (!atLast) onpage(page + 1);
			}}
		>
			<Icon name="arrow-right" size={16} />
		</Button>
	</nav>
{/if}
