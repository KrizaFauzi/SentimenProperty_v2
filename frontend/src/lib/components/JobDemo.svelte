<script lang="ts">
	import { onDestroy } from 'svelte';
	import { enqueuePing, getJob, type JobStatus } from '#lib/api.js';
	import { jobErrorMessage } from './job-demo';

	let job = $state<JobStatus | null>(null);
	let error = $state('');
	let busy = $state(false);
	let timer: ReturnType<typeof setTimeout> | undefined;

	async function poll(id: string) {
		try {
			job = await getJob(id);
			if (job.status === 'done' || job.status === 'failed') {
				busy = false;
				return;
			}
			timer = setTimeout(() => poll(id), 500);
		} catch (e) {
			error = jobErrorMessage(e);
			busy = false;
		}
	}

	async function start() {
		error = '';
		job = null;
		busy = true;
		try {
			const { id } = await enqueuePing();
			await poll(id);
		} catch (e) {
			error = jobErrorMessage(e);
			busy = false;
		}
	}

	onDestroy(() => clearTimeout(timer));
</script>

<section class="rounded-lg border border-zinc-200 bg-white p-4">
	<div class="mb-3 flex items-center justify-between">
		<h2 class="font-semibold">Antrean job (Go → Redis → Python)</h2>
		<button
			class="rounded bg-red-700 px-3 py-1 text-sm text-white hover:bg-red-800 disabled:opacity-50"
			onclick={start}
			disabled={busy}
		>
			Kirim job ping
		</button>
	</div>
	{#if error}
		<p class="text-sm text-red-700">{error}</p>
	{/if}
	{#if job}
		<div class="h-2 overflow-hidden rounded bg-zinc-100">
			<div class="h-full bg-emerald-600 transition-all" style:width="{job.progress}%"></div>
		</div>
		<p class="mt-2 font-mono text-sm">
			{job.status} · {job.progress}% · percobaan {job.attempts}{job.message ? ` · ${job.message}` : ''}
		</p>
	{/if}
</section>
