<script lang="ts">
	import { onMount } from 'svelte';
	import { getHealth, type Health } from '#lib/api.js';

	let health = $state<Health | null>(null);
	let error = $state('');

	async function load() {
		error = '';
		try {
			health = await getHealth();
		} catch (e) {
			health = null;
			error = e instanceof Error ? e.message : String(e);
		}
	}

	onMount(load);
</script>

<section class="rounded-lg border border-zinc-200 bg-white p-4">
	<div class="mb-3 flex items-center justify-between">
		<h2 class="font-semibold">Status layanan</h2>
		<button class="rounded border border-zinc-300 px-3 py-1 text-sm hover:bg-zinc-50" onclick={load}>
			Muat ulang
		</button>
	</div>
	{#if error}
		<p class="text-sm text-red-700">{error}</p>
	{:else if health}
		<ul class="space-y-1 text-sm">
			{#each Object.entries(health.checks).sort() as [name, result] (name)}
				<li class="flex justify-between">
					<span class="font-mono">{name}</span>
					<span class={result === 'ok' ? 'text-emerald-700' : 'text-red-700'}>{result}</span>
				</li>
			{/each}
		</ul>
	{:else}
		<p class="text-sm text-zinc-500">Memeriksa…</p>
	{/if}
</section>
