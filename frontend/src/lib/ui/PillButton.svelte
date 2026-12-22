<script lang="ts">
	import type { Snippet } from 'svelte';
	import Icon, { type IconName } from './Icon.svelte';

	// Tombol landing: pil dengan neumorphism lembut (Sistem Desain → Tombol landing).
	type Props = {
		variant?: 'primary' | 'ghost';
		size?: 'sm' | 'md';
		href?: string;
		type?: 'button' | 'submit';
		icon?: IconName;
		/** Isi untuk tombol ikon saja (tanpa children). */
		label?: string;
		onclick?: (e: MouseEvent) => void;
		class?: string;
		children?: Snippet;
	};
	let {
		variant = 'primary',
		size = 'md',
		href,
		type = 'button',
		icon,
		label,
		onclick,
		class: cls = '',
		children
	}: Props = $props();

	const iconOnly = $derived(!children);
	const base =
		'inline-flex shrink-0 items-center justify-center gap-2 rounded-full font-semibold transition-[background-color,box-shadow,transform] active:translate-y-px active:shadow-neumorph-pressed';
	const variants = {
		primary: 'bg-brand text-on-brand shadow-neumorph-brand hover:bg-brand-hover',
		ghost: 'bg-surface text-ink shadow-neumorph hover:bg-bg'
	};
	const sizes = $derived(
		iconOnly
			? size === 'sm'
				? 'size-9'
				: 'size-13'
			: size === 'sm'
				? 'h-10 px-4 text-[13px]'
				: 'h-13 px-6 text-sm'
	);
	const classes = $derived(`${base} ${variants[variant]} ${sizes} ${cls}`);
</script>

{#snippet inner()}
	{@render children?.()}
	{#if icon}<Icon name={icon} size={iconOnly ? 16 : 14} />{/if}
{/snippet}

{#if href !== undefined}
	<a {href} class={classes} aria-label={label} {onclick}>{@render inner()}</a>
{:else}
	<button {type} class={classes} aria-label={label} {onclick}>{@render inner()}</button>
{/if}
