<script lang="ts">
	// Judul bagian landing: garis 2px di atas, label kiri, judul kanan.
	let { label, title, id }: { label: string; title: string; id: string } = $props();
</script>

<div class="flex flex-wrap items-start justify-between gap-x-6 gap-y-2 border-t-2 border-ink pt-4">
	<p class="text-[10px] font-semibold tracking-[0.16em] text-ink-muted uppercase">{label}</p>
	<h2 {id} class="text-[clamp(1.75rem,4vw,2.25rem)] leading-tight font-bold tracking-[-0.03em]">
		{title}
	</h2>
</div>
