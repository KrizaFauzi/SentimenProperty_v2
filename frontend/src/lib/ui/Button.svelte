<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLButtonAttributes } from 'svelte/elements';

	// Tombol dashboard (SYSTEM DESIGN.md §5): utama merah, biasa bergaris, ghost teks merah.
	// Datar tanpa neumorphism (itu khusus tombol landing), sudut 8px, tinggi 44px (target sentuh).
	type Props = HTMLButtonAttributes & {
		variant?: 'primary' | 'outline' | 'ghost';
		/** Untuk tombol pilihan (tab/segmen): tampil seperti utama saat aktif. */
		pressed?: boolean;
		children: Snippet;
	};
	let {
		variant = 'outline',
		pressed,
		type = 'button',
		class: cls = '',
		children,
		...rest
	}: Props = $props();

	const look = $derived(pressed ? 'primary' : variant);
	const variants = {
		primary: 'border-brand bg-brand text-on-brand hover:border-brand-hover hover:bg-brand-hover',
		outline: 'border-border-strong bg-surface text-ink hover:bg-surface-sunken',
		ghost: 'border-transparent text-brand-ink hover:bg-brand-tint'
	};
</script>

<button
	{type}
	aria-pressed={pressed}
	class="inline-flex h-11 shrink-0 items-center justify-center gap-2 rounded-lg border px-4 text-sm leading-[22px] font-semibold whitespace-nowrap transition-colors disabled:cursor-not-allowed disabled:border-border disabled:bg-surface-sunken disabled:text-ink-muted {variants[
		look
	]} {cls}"
	{...rest}
>
	{@render children()}
</button>
