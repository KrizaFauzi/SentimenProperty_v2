<!-- Kerangka halaman Training tanpa isi (hiasan di belakang GhostOverlay): "1. Data dan algoritma",
     "2. Preprocessing", "3. Training", pratinjau preprocessing, lalu "4. Hasil"; grid sama dengan TrainingPage. -->
<script lang="ts">
	const card = 'rounded-xl border border-border bg-surface p-4';
	const bar = 'rounded-full bg-surface-sunken';
	const field = 'mt-2 h-11 rounded-lg border border-border bg-surface-sunken';
	const switches = [28, 40, 32, 30];
	const steps = [44, 56, 38, 50];
</script>

<div class="grid grid-cols-[minmax(0,1fr)] gap-6 lg:grid-cols-2">
	<div class={card}>
		<div class="{bar} h-4 w-44"></div>
		<div class="{bar} mt-5 h-3 w-16"></div>
		<div class={field}></div>
		<div class="{bar} mt-3 h-3 w-52"></div>
		<div class="{bar} mt-3 h-2.5"></div>
		<div class="mt-3 flex gap-2">
			{#each [0, 1, 2] as i (i)}
				<div class="h-6 w-14 rounded-full bg-surface-sunken"></div>
			{/each}
		</div>
		<div class="{bar} mt-5 h-3 w-20"></div>
		<div class={field}></div>
	</div>

	<div class={card}>
		<div class="{bar} h-4 w-36"></div>
		<div class="{bar} mt-2 h-3 w-52"></div>
		<div class="mt-2">
			{#each switches as w, i (i)}
				<div class="flex items-center justify-between gap-4 border-b border-border py-3">
					<div class="min-w-0 flex-1">
						<div class="{bar} h-3" style:width="{w}%"></div>
						<div class="{bar} mt-2 h-2.5" style:width="{w + 20}%"></div>
					</div>
					<div class="h-7 w-12 shrink-0 rounded-full bg-surface-sunken"></div>
				</div>
			{/each}
		</div>
	</div>

	<div class={card}>
		<div class="flex items-center justify-between gap-4">
			<div class="{bar} h-4 w-48"></div>
			<div class="h-11 w-36 shrink-0 rounded-lg bg-surface-sunken"></div>
		</div>
		<div class="{bar} mt-4 h-2"></div>
		<div class="mt-4 grid gap-3">
			{#each steps as w, i (i)}
				<div class="{bar} h-3" style:width="{w}%"></div>
			{/each}
		</div>
		<div class="{bar} mt-5 h-3 w-48"></div>
	</div>

	<div class={card}>
		<div class="{bar} h-4 w-40"></div>
		<div class="mt-4 h-24 rounded-lg border border-border bg-surface-sunken"></div>
		<div class="mt-4 grid gap-2">
			{#each [90, 70, 80] as w, i (i)}
				<div class="{bar} h-3" style:width="{w}%"></div>
			{/each}
		</div>
	</div>

	<div class="{card} lg:col-span-2">
		<div class="{bar} h-4 w-20"></div>
		<div class="mt-4 grid grid-cols-2 gap-4 lg:grid-cols-4">
			{#each [0, 1, 2, 3] as i (i)}
				<div class="rounded-lg border border-border p-3">
					<div class="{bar} h-3 w-16"></div>
					<div class="mt-2 h-8 w-20 rounded-md bg-surface-sunken"></div>
					<div class="{bar} mt-2 h-2.5 w-24"></div>
				</div>
			{/each}
		</div>
	</div>
</div>
