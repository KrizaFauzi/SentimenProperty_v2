<script lang="ts">
	// Tombol "… dengan Google" untuk halaman akun, diawali garis pemisah "atau".
	// Gaya: tombol landing kedua (pil terang, neumorphism lembut). Logo G memakai warna resmi
	// Google (aturan merek), jadi berupa aset gambar, bukan token warna.
	import googleG from '#lib/assets/google-g.svg';

	let { label, onclick }: { label: string; onclick: () => void } = $props();
</script>

<div class="flex items-center gap-4 text-xs leading-[18px] font-semibold text-ink-muted" aria-hidden="true">
	<span class="h-px flex-1 bg-border"></span>atau<span class="h-px flex-1 bg-border"></span>
</div>

<button
	type="button"
	class="inline-flex h-13 w-full items-center justify-center gap-3 rounded-full border border-border bg-surface text-[15px] font-bold text-ink shadow-neumorph transition-[background-color,box-shadow,transform] hover:bg-bg active:translate-y-px active:shadow-neumorph-pressed"
	{onclick}
>
	<img src={googleG} alt="" width="18" height="18" />
	{label}
</button>
