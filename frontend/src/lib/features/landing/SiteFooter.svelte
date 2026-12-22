<script lang="ts">
	import { legalLinks } from '#lib/links.js';
	import Logo from '#lib/ui/Logo.svelte';

	const CONTACT_EMAIL = 'erakita.ind@gmail.com';

	// Belum ada endpoint backend untuk menyimpan kontak. Sementara, isian dikirim
	// lewat klien email pengunjung (mailto) agar tetap sampai ke tim.
	function contactMe(e: SubmitEvent) {
		e.preventDefault();
		const form = e.currentTarget as HTMLFormElement;
		const email = new FormData(form).get('email')?.toString().trim();
		if (!email) return;
		const subject = encodeURIComponent('Permintaan kontak — Sentimen Properti');
		const body = encodeURIComponent(`Mohon hubungi saya di ${email}.`);
		window.location.href = `mailto:${CONTACT_EMAIL}?subject=${subject}&body=${body}`;
	}
</script>

<footer id="kontak" class="container-page mt-24 scroll-mt-6 pb-8">
	<div class="grid gap-10 border-t-2 border-ink pt-12 md:grid-cols-12">
		<div class="md:col-span-6">
			<Logo class="h-8" />
			<p class="mt-7 max-w-[46ch] text-sm leading-6 text-ink-muted">
				Punya pertanyaan atau ingin mencoba dengan data Anda?<br class="max-sm:hidden" />
				Tinggalkan email, tim kami akan menghubungi Anda.
			</p>
			<form class="mt-5 flex max-w-120 gap-2" onsubmit={contactMe}>
				<label for="footer-email" class="sr-only">Email Anda</label>
				<input
					id="footer-email"
					name="email"
					type="email"
					required
					autocomplete="email"
					placeholder="nama@gmail.com"
					class="h-13 min-w-0 flex-1 rounded-xl border border-border-strong bg-transparent px-4 text-sm placeholder:text-ink-muted focus:border-ink"
				/>
				<button
					type="submit"
					class="h-13 shrink-0 rounded-xl bg-ink px-5 text-sm font-semibold text-bg transition-opacity hover:opacity-85 active:translate-y-px"
				>
					Hubungi saya
				</button>
			</form>
		</div>
		<address class="not-italic md:col-span-4 md:col-start-9">
			<h2 class="text-xs font-semibold tracking-[0.16em] text-ink-muted uppercase">Kontak</h2>
			<p class="mt-3 text-sm font-bold">PT Sieto Utama</p>
			<p class="mt-2 text-sm leading-6 text-ink-muted">
				Jl. Kenjeran No.193 A, Gading, Kec. Tambaksari, Surabaya, Jawa Timur 60134
			</p>
			<a class="mt-2 inline-block text-sm font-semibold hover:text-brand-ink" href="mailto:{CONTACT_EMAIL}"
				>{CONTACT_EMAIL}</a
			>
		</address>
	</div>
	<div
		class="mt-12 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-5 text-[13px]"
	>
		<p class="text-ink-muted">© 2026 PT Sieto Utama</p>
		<ul class="flex gap-6 font-semibold">
			{#each legalLinks as l (l.label)}<li><a href={l.href} class="hover:text-brand-ink">{l.label}</a></li>{/each}
		</ul>
	</div>
</footer>
