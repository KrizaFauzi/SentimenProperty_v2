<script lang="ts">
	import Icon, { type IconName } from '#lib/ui/Icon.svelte';

	// Keadaan kosong yang mengarahkan ke langkah sebelumnya di alur data
	// (unggah CSV → Anotasi → Training → aktifkan model → Ringkasan): ikon, judul, satu kalimat, satu tombol.
	// Dipakai sebagai isi halaman (halaman belum bisa dipakai) atau isi satu kartu.
	let {
		icon,
		title,
		text,
		href,
		action,
		actionIcon = 'arrow-right',
		class: cls = ''
	}: {
		icon: IconName;
		title: string;
		text: string;
		href: string;
		action: string;
		actionIcon?: IconName;
		class?: string;
	} = $props();
</script>

<section
	class="mx-auto w-full max-w-110 rounded-xl border border-border bg-surface p-6 text-center nav:p-8 {cls}"
	aria-label={title}
>
	<span class="mx-auto flex size-12 items-center justify-center rounded-full bg-brand-tint text-brand-ink">
		<Icon name={icon} size={22} />
	</span>
	<h2 class="mt-4 text-lg leading-7 font-bold">{title}</h2>
	<p class="mt-2 text-sm leading-[22px] text-ink-muted">{text}</p>
	<a
		{href}
		class="mt-6 inline-flex h-11 items-center justify-center gap-2 rounded-lg border border-brand bg-brand px-4 text-sm leading-[22px] font-semibold text-on-brand transition-colors hover:border-brand-hover hover:bg-brand-hover"
	>
		<Icon name={actionIcon} />
		{action}
	</a>
</section>
