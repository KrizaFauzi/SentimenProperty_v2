<script lang="ts">
	import { onMount } from 'svelte';
	import { animate } from 'motion';
	import { addHfModel, deleteHfModel, listHfModels, retryHfModel, type HfModel } from '#lib/api.js';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import SentimentChip from '#lib/ui/SentimentChip.svelte';
	import {
		addedMessage,
		checkHfLink,
		formatBytes,
		guessSentiment,
		hfErrorMessage,
		hfUrl,
		isPolling,
		progressText
	} from './hf';
	import { formatDate } from './models';
	import { createConfirm } from './confirm';
	import { createPoller } from './poller';

	// Kartu "Model Hugging Face": model penanda sentimen untuk Anotasi, ditambah cukup dengan link-nya.
	// Backend memeriksa model di Hugging Face lalu mengunduhnya (safetensors) ke SeaweedFS lewat antrean;
	// selama ada yang diunduh, daftar ditanyakan ulang tiap detik. Alur: prompt/Feature-BE/MODEL_DATASET.md.
	let { id = 'model-hf' }: { id?: string } = $props();

	const POLL_MS = 1000;
	/** Lama tombol Hapus menunggu klik kedua sebelum kembali ke tanda silang. */
	const CONFIRM_MS = 4000;

	let models = $state<HfModel[]>([]);
	let phase = $state<'loading' | 'error' | 'ok'>('loading');
	let link = $state('');
	let error = $state('');
	let adding = $state(false);
	/** Model yang sedang diulang/dihapus (tombolnya nonaktif). */
	let busy = $state<string | null>(null);
	let rowError = $state<{ id: string; text: string } | null>(null);
	let announce = $state('');
	/** Model yang tombol Hapus-nya sedang menunggu klik kedua. */
	let armed = $state<string | null>(null);
	const confirmDelete = createConfirm({ timeout: CONFIRM_MS, onChange: (id) => (armed = id) });

	const reduceMotion = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

	/** Umumkan model yang baru selesai atau gagal sejak muat sebelumnya. */
	function announceChanges(prev: HfModel[], next: HfModel[]) {
		const before = new Map(prev.map((m) => [m.id, m.status]));
		for (const m of next) {
			if (before.get(m.id) !== 'downloading' || m.status === 'downloading') continue;
			announce = m.status === 'ready' ? `${m.repo} siap pakai.` : `${m.repo} gagal diunduh.`;
		}
	}

	const poller = createPoller({
		fetch: listHfModels,
		apply(next) {
			announceChanges(models, next);
			models = next;
			phase = 'ok';
		},
		// Galat saat polling: tetap tampilkan daftar terakhir, coba lagi di tik berikutnya.
		fail() {
			if (phase === 'loading') phase = 'error';
		},
		shouldPoll: () => isPolling(models),
		interval: POLL_MS
	});

	function reload() {
		phase = 'loading';
		void poller.load();
	}

	onMount(() => {
		void poller.load();
		return () => {
			poller.stop();
			confirmDelete.cancel();
		};
	});

	/** Ganti satu model di daftar (atau taruh paling atas bila baru), lalu lanjutkan polling. */
	function put(m: HfModel) {
		const i = models.findIndex((x) => x.id === m.id);
		models = i < 0 ? [m, ...models] : models.map((x) => (x.id === m.id ? m : x));
		poller.changed();
	}

	async function add(e: SubmitEvent) {
		e.preventDefault();
		if (adding) return;
		const check = checkHfLink(link, models.map((m) => m.repo));
		if (!check.ok) {
			error = check.error;
			announce = '';
			return;
		}
		adding = true;
		try {
			const m = await addHfModel(link);
			put(m);
			link = '';
			error = '';
			announce = addedMessage(m);
		} catch (err) {
			error = hfErrorMessage(err);
			announce = '';
		} finally {
			adding = false;
		}
	}

	async function retry(m: HfModel) {
		busy = m.id;
		rowError = null;
		try {
			put(await retryHfModel(m.id));
			announce = `${m.repo} diunduh ulang.`;
		} catch (err) {
			rowError = { id: m.id, text: hfErrorMessage(err, 'Unduhan ulang gagal dimulai. Coba lagi.') };
		} finally {
			busy = null;
		}
	}

	/** Klik pertama hanya meminta konfirmasi; klik kedua dalam CONFIRM_MS baru menghapus. */
	function askRemove(m: HfModel) {
		if (!confirmDelete.press(m.id)) {
			rowError = null;
			announce = `Tekan Hapus sekali lagi untuk menghapus ${m.repo}.`;
			return;
		}
		void remove(m);
	}

	async function remove(m: HfModel) {
		busy = m.id;
		rowError = null;
		try {
			await deleteHfModel(m.id);
			models = models.filter((x) => x.id !== m.id);
			poller.changed();
			announce = `${m.repo} dihapus.`;
		} catch (err) {
			rowError = { id: m.id, text: hfErrorMessage(err, 'Model gagal dihapus. Coba lagi.') };
		} finally {
			busy = null;
		}
	}

	/** Lebar bilah progres mengikuti persen (Motion); tanpa animasi bila pengguna mengurangi gerak. */
	function bar(node: HTMLElement, pct: number) {
		const set = (p: number) => {
			if (reduceMotion()) node.style.width = `${p}%`;
			else animate(node, { width: `${p}%` }, { duration: 0.4, ease: 'easeOut' });
		};
		node.style.width = `${pct}%`;
		return { update: set };
	}

	/** Kilau berjalan saat model masih antre (progres belum diketahui). */
	function shimmer(node: HTMLElement) {
		if (reduceMotion()) return;
		const a = animate(node, { x: ['-100%', '300%'] }, { duration: 1.2, repeat: Infinity, ease: 'linear' });
		return { destroy: () => a.stop() };
	}

	/** Kerangka memuat berdenyut pelan. */
	function pulse(node: HTMLElement) {
		if (reduceMotion()) return;
		const a = animate(node, { opacity: [1, 0.45, 1] }, { duration: 1.4, repeat: Infinity, ease: 'easeInOut' });
		return { destroy: () => a.stop() };
	}
</script>

<section {id} class="scroll-mt-20 rounded-xl border border-border bg-surface p-4" aria-labelledby="{id}-title">
	<h2 id="{id}-title" class="text-base leading-6 font-bold">Model Hugging Face</h2>
	<p class="mt-1 text-xs leading-[18px] text-ink-muted">Model penanda sentimen yang dipakai di Anotasi.</p>

	<form class="mt-4" novalidate onsubmit={add}>
		<label for="{id}-link" class="text-xs leading-[18px] font-semibold">Link model</label>
		<div class="mt-2 flex flex-wrap gap-3">
			<input
				id="{id}-link"
				type="url"
				inputmode="url"
				autocomplete="off"
				spellcheck="false"
				placeholder="huggingface.co/pemilik/nama-model"
				bind:value={link}
				oninput={() => (error = '')}
				aria-invalid={error ? true : undefined}
				aria-describedby={error ? `${id}-error` : `${id}-hint`}
				class="h-11 min-w-0 flex-1 basis-56 rounded-lg border bg-surface px-3 text-sm leading-[22px] text-ink placeholder:text-ink-muted focus:border-border-strong {error
					? 'border-neg-ink'
					: 'border-border'}"
			/>
			<Button type="submit" variant="primary" disabled={adding}>
				{adding ? 'Memeriksa…' : 'Tambah model'}
			</Button>
		</div>
		{#if error}
			<p id="{id}-error" class="mt-2 text-xs leading-[18px] font-semibold text-neg-ink">{error}</p>
		{:else}
			<p id="{id}-hint" class="mt-2 text-xs leading-[18px] text-ink-muted">
				Salin dari halaman model di huggingface.co. Model diperiksa, lalu diunduh ke server.
			</p>
		{/if}
	</form>
	<p class="sr-only" role="status">{announce}</p>

	<h3 class="mt-6 text-xs leading-[18px] font-semibold text-ink-muted">Daftar model</h3>
	{#if phase === 'loading'}
		<ul class="mt-1" aria-busy="true" aria-label="Memuat daftar model">
			{#each [0, 1, 2] as i (i)}
				<li class="border-b border-border px-3 py-3">
					<div use:pulse class="h-4 w-2/3 rounded bg-surface-sunken"></div>
					<div use:pulse class="mt-2 h-3 w-1/3 rounded bg-surface-sunken"></div>
				</li>
			{/each}
		</ul>
	{:else if phase === 'error'}
		<div class="mt-1 flex flex-wrap items-center gap-3 border-b border-border px-3 py-3">
			<p class="flex-1 text-sm leading-[22px] text-ink-muted">Daftar model tidak bisa dimuat.</p>
			<Button onclick={reload}>Coba lagi</Button>
		</div>
	{:else if models.length === 0}
		<p class="mt-1 border-b border-border px-3 py-3 text-sm leading-[22px] text-ink-muted">
			Belum ada model Hugging Face.
		</p>
	{:else}
		<ul class="mt-1">
			{#each models as m (m.id)}
				<li class="border-b border-border py-3 pl-3">
					<div class="flex min-h-11 items-center gap-3">
						<a
							href={hfUrl(m.repo)}
							target="_blank"
							rel="noopener noreferrer"
							class="min-w-0 flex-1 font-mono text-[13px] leading-5 break-all underline-offset-2 hover:underline"
							>{m.repo}<span class="sr-only"> (buka di Hugging Face, tab baru)</span></a
						>
						{#if m.status === 'ready'}
							<span class="shrink-0 text-xs leading-[18px] font-semibold text-pos-ink">
								<span aria-hidden="true" class="text-pos">●</span> Siap pakai
							</span>
						{:else if m.status === 'failed'}
							<span class="shrink-0 text-xs leading-[18px] font-semibold text-neg-ink">
								<span aria-hidden="true">●</span> Gagal
							</span>
						{/if}
						{#if m.status !== 'downloading'}
							<!-- Satu tombol yang berganti rupa, supaya fokus keyboard tetap di tempat. -->
							<Button
								variant={armed === m.id ? 'primary' : 'ghost'}
								aria-label={armed === m.id
									? `Yakin hapus ${m.repo}? Tekan lagi untuk menghapus`
									: `Hapus ${m.repo}`}
								disabled={busy === m.id}
								onclick={() => askRemove(m)}
								onblur={() => armed === m.id && confirmDelete.cancel()}
								onkeydown={(e) => e.key === 'Escape' && armed === m.id && confirmDelete.cancel()}
							>
								{#if armed === m.id}Hapus?{:else}<Icon name="x" />{/if}
							</Button>
						{/if}
					</div>

					{#if m.status === 'downloading'}
						<div
							class="relative mt-1 mr-3 h-2 overflow-hidden rounded-full bg-surface-sunken"
							role="progressbar"
							aria-label="Unduhan {m.repo}"
							aria-valuemin={0}
							aria-valuemax={100}
							aria-valuenow={m.progress}
							aria-valuetext={progressText(m)}
						>
							{#if m.progress > 0}
								<div use:bar={m.progress} class="h-full rounded-full bg-brand"></div>
							{:else}
								<div use:shimmer class="h-full w-1/3 rounded-full bg-brand/60"></div>
							{/if}
						</div>
						<p class="mt-2 pr-3 text-xs leading-[18px] text-ink-muted">{progressText(m)}</p>
					{:else if m.status === 'ready'}
						<div class="mt-1 flex flex-wrap items-center gap-1.5 pr-3">
							{#each m.labels as label (label.id)}
								{@const kind = guessSentiment(label.name)}
								{#if kind}
									<span title={label.name}><SentimentChip {kind} /></span>
								{:else}
									<span
										class="inline-flex items-center rounded-full border border-border px-2 py-0.5 font-mono text-[11px] leading-4 text-ink"
										>{label.name}</span
									>
								{/if}
							{/each}
						</div>
						<p class="mt-2 pr-3 text-xs leading-[18px] text-ink-muted">
							{formatBytes(m.size_bytes)}{#if m.downloaded_at}
								· diunduh {formatDate(m.downloaded_at.slice(0, 10))}{/if}
						</p>
					{:else}
						<div class="mt-1 flex flex-wrap items-center gap-3 pr-3">
							<p class="min-w-0 flex-1 basis-48 text-xs leading-[18px] text-ink-muted">{m.error}</p>
							<Button disabled={busy === m.id} onclick={() => retry(m)}>Coba lagi</Button>
						</div>
					{/if}
					{#if rowError?.id === m.id}
						<p class="mt-2 pr-3 text-xs leading-[18px] font-semibold text-neg-ink">{rowError.text}</p>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</section>
