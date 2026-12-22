<script lang="ts" generics="T">
	import Button from '#lib/ui/Button.svelte';

	// Satu kelompok filter: label kecil + deretan tombol pilihan. Dipakai kartu filter desktop dan
	// lembar Filter HP di Ringkasan dan Peta Daerah.
	let {
		id,
		label,
		options,
		value,
		onchange,
		class: cls = ''
	}: {
		/** id unik label. */
		id: string;
		label: string;
		options: readonly { value: T; label: string }[];
		value: T;
		onchange: (value: T) => void;
		class?: string;
	} = $props();
</script>

<div role="group" aria-labelledby={id} class={cls}>
	<p {id} class="text-xs leading-[18px] font-medium text-ink-muted">{label}</p>
	<div class="mt-1 flex flex-wrap gap-2">
		{#each options as o (o.label)}
			<Button pressed={value === o.value} onclick={() => onchange(o.value)}>{o.label}</Button>
		{/each}
	</div>
</div>
