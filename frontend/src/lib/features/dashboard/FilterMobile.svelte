<script lang="ts">
	import type { Snippet } from 'svelte';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';

	// Filter versi HP, dipakai Ringkasan dan Peta Daerah: periode (segmen) + tombol Filter yang membuka
	// lembar bawah berisi kelompok filter lain (`children`, biasanya FilterGroup).
	let {
		periods,
		period,
		onperiod,
		active,
		withSheet = true,
		onreset,
		children
	}: {
		periods: readonly { key: string; label: string }[];
		period: string;
		onperiod: (key: string) => void;
		/** Jumlah filter lembar bawah yang tidak bawaan; tampil di tombol Filter. */
		active: number;
		/** false = tanpa tombol Filter (mis. periode tanpa teks). */
		withSheet?: boolean;
		onreset: () => void;
		children: Snippet;
	} = $props();

	// Empat periode tidak muat di samping tombol Filter pada layar sempit: segmen satu baris penuh.
	const wrap = $derived(periods.length > 3);
	let sheet = $state<HTMLDialogElement>();
</script>

<div class="mt-4 flex gap-2 {wrap ? 'flex-col' : ''}">
	<div
		role="group"
		aria-label="Periode"
		class="grid flex-1 gap-1 rounded-2xl border border-border bg-surface-sunken p-1 {wrap
			? 'grid-cols-4'
			: 'grid-cols-3'}"
	>
		{#each periods as p (p.key)}
			{@const on = period === p.key}
			<button
				type="button"
				aria-pressed={on}
				onclick={() => onperiod(p.key)}
				class="h-11 rounded-xl text-sm leading-[22px] font-semibold whitespace-nowrap transition-colors {on
					? 'bg-surface text-ink shadow-soft'
					: 'text-ink-muted hover:text-ink'}">{p.label}</button
			>
		{/each}
	</div>
	{#if withSheet}
		<button
			type="button"
			aria-haspopup="dialog"
			onclick={() => sheet?.showModal()}
			class="inline-flex min-h-11 shrink-0 items-center justify-center gap-2 rounded-2xl border border-border bg-surface px-4 text-sm leading-[22px] font-semibold hover:bg-surface-sunken"
		>
			<Icon name="filter" />
			Filter
			{#if active}
				<span
					class="inline-flex size-5 items-center justify-center rounded-full bg-brand font-mono text-[11px] text-on-brand"
					><span class="sr-only">,</span>{active}<span class="sr-only"> aktif</span></span
				>
			{/if}
		</button>
	{/if}
</div>

<!-- Lembar bawah Filter: <dialog> modal (fokus terkunci, Esc menutup); klik latar = tutup. -->
<dialog
	bind:this={sheet}
	aria-labelledby="m-filter-title"
	onclick={(e) => e.target === sheet && sheet.close()}
	class="sp-sheet fixed inset-x-0 top-auto bottom-0 m-0 max-h-[85dvh] w-full max-w-none overflow-y-auto rounded-t-2xl border border-border bg-surface p-4 pb-[calc(16px+env(safe-area-inset-bottom))] text-ink"
>
	<div class="flex items-center justify-between gap-3">
		<h2 id="m-filter-title" class="text-lg leading-7 font-bold">Filter</h2>
		<button
			type="button"
			aria-label="Tutup filter"
			onclick={() => sheet?.close()}
			class="-mr-2 inline-flex size-11 items-center justify-center rounded-lg hover:bg-surface-sunken"
		>
			<Icon name="x" size={18} />
		</button>
	</div>

	{@render children()}

	<div class="mt-6 grid grid-cols-2 gap-2">
		<Button onclick={onreset}>Atur ulang</Button>
		<Button variant="primary" onclick={() => sheet?.close()}>Lihat hasil</Button>
	</div>
</dialog>

<style>
	.sp-sheet::backdrop {
		background: var(--sp-scrim);
	}
</style>
