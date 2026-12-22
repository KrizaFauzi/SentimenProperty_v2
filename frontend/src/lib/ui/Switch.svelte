<script lang="ts">
	// Sakelar Ya/Tidak. Kata di kiri sakelar agar keadaan tidak hanya dibaca dari warna.
	// Area klik setinggi 44px (target sentuh), jalur yang terlihat 40×24px.
	let {
		checked = $bindable(false),
		disabled = false,
		labelledby,
		describedby
	}: { checked?: boolean; disabled?: boolean; labelledby: string; describedby?: string } = $props();
</script>

<button
	type="button"
	role="switch"
	aria-checked={checked}
	aria-labelledby={labelledby}
	aria-describedby={describedby}
	{disabled}
	onclick={() => (checked = !checked)}
	class="group inline-flex h-11 shrink-0 items-center gap-2 rounded-lg pl-2 text-xs leading-[18px] font-semibold text-ink-muted disabled:cursor-not-allowed disabled:opacity-60"
>
	<span aria-hidden="true">{checked ? 'Ya' : 'Tidak'}</span>
	<span
		class="relative h-6 w-10 rounded-full {checked ? 'bg-brand' : 'bg-border-strong'}"
	>
		<span
			class="absolute top-[3px] left-[3px] size-[18px] rounded-full bg-on-brand {checked
				? 'translate-x-4'
				: ''}"
		></span>
	</span>
</button>
