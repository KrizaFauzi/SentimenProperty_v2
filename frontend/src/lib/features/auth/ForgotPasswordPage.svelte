<script lang="ts">
	import { links } from '#lib/links.js';
	import Icon from '#lib/ui/Icon.svelte';
	import Logo from '#lib/ui/Logo.svelte';
	import { forgotPassword } from '#lib/api.js';
	import { authErrorMessage } from '#lib/features/auth/messages.js';
	import {
		validateForgotPassword,
		type ForgotPasswordErrors
	} from '#lib/features/auth/forgot-password.js';

	let email = $state('');
	let submitted = $state(false);
	let notice = $state('');
	let busy = $state(false);

	// Pesan galat baru muncul setelah tombol Kirim ditekan, lalu ikut diperbarui saat mengetik.
	const errors: ForgotPasswordErrors = $derived(submitted ? validateForgotPassword({ email }) : {});

	async function onsubmit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		submitted = true;
		notice = '';
		if (validateForgotPassword({ email }).email) {
			document.getElementById('forgot-email')?.focus();
			return;
		}
		busy = true;
		try {
			await forgotPassword(email.trim());
			// Sama untuk email terdaftar maupun tidak: halaman tidak memberi tahu apakah akun ada.
			notice = 'Kalau email itu terdaftar, tautan atur ulang sudah dikirim. Cek juga folder spam.';
		} catch (err) {
			notice = authErrorMessage(err);
		} finally {
			busy = false;
		}
	}

	const field =
		'h-12 w-full rounded-xl border bg-surface px-4 text-[15px] leading-6 text-ink placeholder:text-ink-muted focus:border-border-strong';
</script>

<!-- Satu gaya untuk HP dan desktop: top bar logo + form di tengah, tanpa foto. -->
<div class="flex min-h-dvh flex-col">
	<header
		class="sticky top-0 z-10 flex h-14 items-center border-b border-border bg-bg/90 px-4 backdrop-blur lg:px-8"
	>
		<a href="/" class="flex h-11 items-center rounded-lg" aria-label="Sentimen Properti, ke beranda">
			<Logo class="h-[26px]" />
		</a>
	</header>

	<main class="flex flex-1 flex-col px-4 pt-6 pb-8 lg:px-8 lg:pt-8">
		<div class="mx-auto w-full max-w-110 lg:my-auto lg:pb-14">
			<!-- Tinggi 44px (target sentuh) ditarik keluar baris agar jarak ke judul tetap rapat. -->
			<a
				href={links.login}
				class="-my-[13px] inline-flex min-h-11 items-center gap-2 rounded-sm text-xs leading-[18px] font-semibold text-ink-muted hover:text-ink"
			>
				<Icon name="arrow-left" size={16} /> Kembali ke Masuk
			</a>

			<h1
				class="mt-4 text-[26px] leading-[30px] font-bold tracking-[-0.03em] lg:mt-6 lg:text-[44px] lg:leading-12"
			>
				Lupa kata sandi
			</h1>
			<p class="mt-2 text-[15px] leading-6 text-ink-muted">
				Masukkan email akun Anda. Kami kirim tautan untuk membuat kata sandi baru.
			</p>

			<form class="mt-6 grid gap-4 lg:gap-6" novalidate {onsubmit}>
				<div>
					<label for="forgot-email" class="text-xs leading-[18px] font-semibold">Email</label>
					<input
						id="forgot-email"
						name="email"
						type="email"
						inputmode="email"
						autocomplete="email"
						placeholder="nama@gmail.com"
						bind:value={email}
						aria-invalid={errors.email ? true : undefined}
						aria-describedby={errors.email ? 'forgot-email-error' : undefined}
						class="{field} mt-2 {errors.email ? 'border-neg-ink' : 'border-border'}"
					/>
					{#if errors.email}
						<p id="forgot-email-error" class="mt-2 text-xs leading-[18px] font-semibold text-neg-ink">
							{errors.email}
						</p>
					{/if}
				</div>

				<div>
					<button
						type="submit"
						disabled={busy}
						class="inline-flex h-13 w-full items-center justify-center gap-3 rounded-full bg-brand text-[15px] font-bold text-on-brand shadow-neumorph-brand transition-[background-color,box-shadow,transform] hover:bg-brand-hover active:translate-y-px active:shadow-neumorph-pressed disabled:cursor-wait disabled:opacity-70"
					>
						{#if busy}Mengirim…{:else}Kirim tautan <Icon name="arrow-right" size={16} />{/if}
					</button>
					<p class="mt-3 text-center text-sm leading-[22px] text-ink-muted empty:hidden" role="status">
						{notice}
					</p>
				</div>

				<p class="text-center text-sm leading-[22px] text-ink-muted">
					Belum punya akun?
					<a
						href={links.signup}
						class="-my-2.5 inline-flex min-h-11 items-center font-bold text-brand-ink hover:underline"
						>Daftar</a
					>
				</p>
			</form>
		</div>
	</main>
</div>
