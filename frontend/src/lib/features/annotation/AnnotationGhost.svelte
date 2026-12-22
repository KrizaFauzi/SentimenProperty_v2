<!-- Kerangka halaman Anotasi tanpa isi (hiasan di belakang GhostOverlay): kartu "1. Dataset dan model",
     "Hasil anotasi", lalu "Daftar anotasi"; susunan grid sama dengan AnnotationPage. -->
<script lang="ts">
	const card = 'rounded-xl border border-border bg-surface p-4';
	const bar = 'rounded-full bg-surface-sunken';
	const field = 'mt-2 h-11 rounded-lg border border-border bg-surface-sunken';
	const rows = [82, 64, 90, 58, 76, 70];
	const filters = [72, 88, 88, 72];
</script>

<div class="grid grid-cols-[minmax(0,1fr)] gap-6 lg:grid-cols-2">
	<div class={card}>
		<div class="{bar} h-4 w-44"></div>
		<div class="{bar} mt-5 h-3 w-16"></div>
		<div class={field}></div>
		<div class="{bar} mt-2 h-3 w-32"></div>
		<div class="{bar} mt-5 h-3 w-36"></div>
		<div class={field}></div>
		<div class="mt-4 flex flex-wrap gap-2">
			{#each [96, 88, 96] as w, i (i)}
				<div class="h-7 rounded-full bg-surface-sunken" style:width="{w}px"></div>
			{/each}
		</div>
		<div class="mt-6 flex items-center justify-between gap-4">
			<div class="{bar} h-3 w-40"></div>
			<div class="h-11 w-40 rounded-lg bg-surface-sunken"></div>
		</div>
		<div class="{bar} mt-3 h-2"></div>
	</div>

	<div class={card}>
		<div class="{bar} h-4 w-32"></div>
		<div class="{bar} mt-2 h-3 w-40"></div>
		<div class="{bar} mt-5 h-4 w-36"></div>
		<div class="{bar} mt-3 h-2.5"></div>
		<div class="mt-3 flex gap-2">
			{#each [0, 1, 2] as i (i)}
				<div class="h-6 w-12 rounded-full bg-surface-sunken"></div>
			{/each}
		</div>
		<div class="{bar} mt-6 h-3 w-28"></div>
		<div class="mt-2 flex flex-wrap gap-2">
			<div class="h-11 w-28 rounded-lg bg-surface-sunken"></div>
			<div class="h-11 w-36 rounded-lg bg-surface-sunken"></div>
		</div>
	</div>

	<div class="{card} lg:col-span-2">
		<div class="flex flex-wrap items-start justify-between gap-3">
			<div>
				<div class="{bar} h-4 w-36"></div>
				<div class="{bar} mt-2 h-3 w-28"></div>
			</div>
			<div class="h-11 w-full rounded-lg border border-border bg-surface-sunken sm:w-60"></div>
		</div>
		<div class="mt-4 flex flex-wrap gap-2">
			{#each filters as w, i (i)}
				<div class="h-11 rounded-lg bg-surface-sunken" style:width="{w}px"></div>
			{/each}
		</div>
		<div class="mt-4">
			{#each rows as w, i (i)}
				<div class="flex items-start gap-3 border-b border-border py-3 last:border-b-0">
					<div class="min-w-0 flex-1">
						<div class="{bar} h-2.5 w-40"></div>
						<div class="{bar} mt-2 h-3" style:width="{w}%"></div>
					</div>
					<div class="h-6 w-20 shrink-0 rounded-full bg-surface-sunken"></div>
				</div>
			{/each}
		</div>
	</div>
</div>
