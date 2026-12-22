<script lang="ts">
	import PillButton from '#lib/ui/PillButton.svelte';
	import { aspekOptions, daerahOptions, periodeOptions } from './sample-data';

	export type Query = { daerah: string; aspek: string; periode: string };
	let { onsearch, message }: { onsearch: (q: Query) => void; message?: string } = $props();

	let q = $state<Query>({
		daerah: daerahOptions[0],
		aspek: aspekOptions[0],
		periode: periodeOptions[0]
	});

	const fields = [
		{ key: 'daerah', label: 'Daerah', options: daerahOptions },
		{ key: 'aspek', label: 'Aspek', options: aspekOptions },
		{ key: 'periode', label: 'Periode', options: periodeOptions }
	] as const;

	function submit(e: SubmitEvent) {
		e.preventDefault();
		onsearch({ ...q });
	}
</script>

<div class="relative z-10 container-page">
	<form
		onsubmit={submit}
		class="grid gap-4 rounded-card border border-border bg-surface p-4 md:grid-cols-[1fr_1fr_1fr_auto] md:items-end md:p-5"
		aria-label="Coba sentimen per daerah"
	>
		{#each fields as f (f.key)}
			<label class="grid gap-2">
				<span class="text-[10px] font-semibold tracking-[0.16em] text-ink-muted uppercase"
					>{f.label}</span
				>
				<select
					bind:value={q[f.key]}
					class="h-10 w-full rounded-lg border border-border bg-surface px-3 text-[13px] text-ink"
				>
					{#each f.options as opt (opt)}<option>{opt}</option>{/each}
				</select>
			</label>
		{/each}
		<PillButton type="submit" icon="arrow-right">Coba sentimen</PillButton>
	</form>
	<p class="mt-3 min-h-5 text-[13px] text-ink-muted" role="status">{message ?? ''}</p>
</div>
