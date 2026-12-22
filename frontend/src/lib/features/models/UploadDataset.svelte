<script lang="ts">
	import { uploadDataset, type Dataset } from '#lib/api.js';
	import { links } from '#lib/links.js';
	import { formatNumber } from '#lib/sentiment.js';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { datasetErrorMessage, factsOf } from './datasets';
	import { CSV_COLUMNS, MAX_CSV_BYTES, checkCsv, type CsvCheck } from './models';

	// Kartu "Unggah dataset": file CSV (tanpa label; labelnya didapat di halaman Anotasi) diperiksa di browser,
	// lalu bila lolos dikirim ke backend: file ke SeaweedFS, metadata ke Postgres. Dataset yang tersimpan tampil di
	// kartu Dataset (DatasetList), bukan di sini. Alur: prompt/Feature-BE/DATASET-UPLOAD.md.
	// Pemicu file = tombol bergaya dashboard; input bawaan tersembunyi karena tombol "Choose File" milik OS tidak
	// sesuai desain.
	let { id = 'upload', onuploaded }: { id?: string; onuploaded: (d: Dataset) => void } = $props();

	let input = $state<HTMLInputElement>();
	let file = $state<File>();
	let checking = $state(false);
	let check = $state<CsvCheck>();
	/** Naik tiap kali file dipilih: hasil pemeriksaan file lama yang selesai belakangan dibuang. */
	let pickSeq = 0;
	let uploading = $state(false);
	let uploadError = $state('');
	/** Nama file yang baru saja tersimpan. Diumumkan oleh ModelsView, jadi di sini hanya teks biasa. */
	let uploaded = $state('');
	let announce = $state('');

	/** Dipakai tombol "Unggah dataset" di judul halaman / menu ⋯. */
	export function pick() {
		if (uploading) return;
		input?.focus();
		input?.click();
	}

	async function onchange() {
		const picked = input?.files?.[0];
		const seq = ++pickSeq;
		checking = false;
		check = undefined;
		uploadError = '';
		uploaded = '';
		file = picked;
		if (!picked) return;
		if (!/\.csv$/i.test(picked.name)) {
			check = { ok: false, errors: ['Pilih file berakhiran .csv.'] };
			return;
		}
		if (picked.size > MAX_CSV_BYTES) {
			check = { ok: false, errors: ['File lebih dari 30 MB. Pecah jadi beberapa file.'] };
			return;
		}
		checking = true;
		let result: CsvCheck;
		try {
			result = checkCsv(await picked.text());
		} catch {
			result = { ok: false, errors: ['File tidak bisa dibaca.'] };
		}
		if (seq !== pickSeq) return;
		check = result;
		checking = false;
	}

	function clearPick() {
		pickSeq++;
		file = undefined;
		check = undefined;
		if (input) input.value = '';
	}

	async function upload() {
		// File dan hasil pemeriksaannya diambil bersamaan; pemilih file nonaktif selama mengunggah.
		const f = file;
		const c = check;
		if (uploading || !f || !c?.ok) return;
		uploading = true;
		uploadError = '';
		try {
			const d = await uploadDataset(f, factsOf(c));
			clearPick();
			uploaded = d.file_name;
			announce = '';
			onuploaded(d);
		} catch (err) {
			uploadError = datasetErrorMessage(err);
			// Pesan merah di bawah tombol tidak berada di area live: umumkan juga lewat role=status.
			announce = `Gagal mengunggah. ${uploadError}`;
		} finally {
			uploading = false;
		}
	}
</script>

<section {id} class="scroll-mt-20 rounded-xl border border-border bg-surface p-4" aria-labelledby="{id}-title">
	<h2 id="{id}-title" class="text-base leading-6 font-bold">Unggah dataset</h2>

	<div class="mt-4 rounded-xl border-2 border-dashed border-border-strong bg-surface-sunken p-4">
		<p class="text-sm leading-[22px] font-bold">Pilih file CSV</p>
		<p id="{id}-hint" class="mt-1 text-xs leading-[18px] text-ink-muted">
			Dipisah koma, baris pertama berisi nama kolom. Maks 30 MB.
		</p>
		<div class="mt-3 flex flex-wrap items-center gap-3">
			<label
				aria-disabled={uploading ? true : undefined}
				class="inline-flex h-11 shrink-0 items-center justify-center gap-2 rounded-lg border border-border-strong bg-surface px-4 text-sm leading-[22px] font-semibold text-ink transition-colors has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-focus {uploading
					? 'pointer-events-none opacity-60'
					: 'cursor-pointer hover:bg-surface-sunken'}"
			>
				<Icon name="upload" />
				Pilih file
				<input
					bind:this={input}
					type="file"
					accept=".csv,text/csv"
					aria-describedby="{id}-hint"
					class="sr-only"
					disabled={uploading}
					{onchange}
				/>
			</label>
			<span class="min-w-0 text-xs leading-[18px] break-all text-ink-muted">
				{file?.name || 'Belum ada file dipilih'}
			</span>
		</div>
	</div>

	<div aria-live="polite">
		{#if checking}
			<p class="mt-3 text-sm leading-[22px] text-ink-muted">Memeriksa file…</p>
		{:else if check && !check.ok}
			<div class="mt-3 rounded-lg border border-brand bg-brand-tint p-3">
				<p class="text-sm leading-[22px] font-semibold text-brand-ink">File belum bisa dipakai</p>
				<ul class="mt-1 list-disc pl-5 text-xs leading-[18px] text-ink">
					{#each check.errors as e (e)}<li>{e}</li>{/each}
				</ul>
			</div>
		{:else if check?.ok}
			<div class="mt-3 rounded-lg border border-border p-3">
				<p class="text-sm leading-[22px] font-semibold">
					<span aria-hidden="true">✓</span> Format sesuai · {formatNumber(check.rows)} baris terbaca
				</p>
				<ul class="mt-2 grid gap-1 text-xs leading-[18px] font-medium text-ink-muted">
					<li>
						{#if check.hasRegion}
							<span aria-hidden="true">✓</span> Ada kolom daerah, bisa dipetakan
						{:else}
							<span aria-hidden="true">✕</span> Tanpa kolom daerah, tidak muncul di peta
						{/if}
					</li>
					<li>
						{#if check.hasSource}
							<span aria-hidden="true">✓</span> Ada kolom sumber
						{:else}
							<span aria-hidden="true">✕</span> Tanpa kolom sumber
						{/if}
					</li>
					<li>
						{#if check.hasDate}
							<span aria-hidden="true">✓</span> Ada kolom tanggal, tren bisa dihitung
						{:else}
							<span aria-hidden="true">✕</span> Tanpa kolom tanggal, tren tidak bisa dihitung
						{/if}
					</li>
				</ul>
				{#if check.skipped > 0}
					<p class="mt-1 text-xs leading-[18px] font-medium text-ink-muted">
						{formatNumber(check.skipped)} baris dilewati: teks kosong atau tanggal bukan YYYY-MM-DD.
					</p>
				{/if}
			</div>
		{/if}
	</div>

	<div class="mt-3">
		<Button variant="primary" disabled={!check?.ok || uploading} onclick={upload}>
			{uploading ? 'Mengunggah…' : 'Unggah dataset'}
		</Button>
		{#if uploadError}
			<p class="mt-2 text-xs leading-[18px] font-semibold text-neg-ink">{uploadError}</p>
		{:else if uploaded}
			<p class="mt-2 text-xs leading-[18px] font-medium break-all text-ink-muted">
				<span aria-hidden="true">✓</span> {uploaded} diunggah.
			</p>
		{/if}
	</div>
	<p class="sr-only" role="status">{announce}</p>

	<h3 class="mt-6 text-xs leading-[18px] font-semibold text-ink-muted">Kolom yang dibaca</h3>
	<dl class="mt-1">
		{#each CSV_COLUMNS as c (c.name)}
			<div class="flex min-h-11 items-center gap-4 border-b border-border px-3 py-2">
				<dt class="w-20 shrink-0 font-mono text-[13px] leading-5 font-semibold">{c.name}</dt>
				<dd class="text-sm leading-5">{c.need} · {c.note}</dd>
			</div>
		{/each}
	</dl>
	<p class="mt-3 text-xs leading-[18px] text-ink-muted">
		Tanpa kolom label: labelnya didapat lewat halaman
		<a href={links.annotation} class="font-semibold text-brand-ink underline underline-offset-2">Anotasi</a>.
	</p>
</section>
