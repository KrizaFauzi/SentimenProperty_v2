<script lang="ts">
	import { links } from '#lib/links.js';
	import Icon from '#lib/ui/Icon.svelte';
	import Logo from '#lib/ui/Logo.svelte';
	import GoogleButton from '#lib/features/auth/GoogleButton.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError, login, resendVerification } from '#lib/api.js';
	import { validateLogin, type LoginErrors, type LoginField } from '#lib/features/auth/login.js';
	import { authErrorMessage, loginNotice } from '#lib/features/auth/messages.js';

	// Isi panel foto di desktop (sama untuk masuk dan daftar).
	const features = [
		'Peta sentimen per daerah',
		'Word cloud dan tren 30 hari',
		'Training model dari data Anda sendiri'
	];

	let email = $state('');
	let password = $state('');
	let showPassword = $state(false);
	let submitted = $state(false);
	// Pesan dari /login?error=… (gagal masuk dengan Google, tautan verifikasi) atau ?notice=verified.
	let notice = $state(loginNotice(page.url.searchParams.get('error'), page.url.searchParams.get('notice')));
	let busy = $state(false);
	// Masuk ditolak karena email belum diverifikasi → tampilkan tombol kirim ulang tautan.
	let unverified = $state(false);
	let resending = $state(false);

	const input = $derived({ email, password });
	// Pesan galat baru muncul setelah tombol Masuk ditekan, lalu ikut diperbarui saat mengetik.
	const errors: LoginErrors = $derived(submitted ? validateLogin(input) : {});

	async function onsubmit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		submitted = true;
		notice = '';
		unverified = false;
		const found = Object.keys(validateLogin(input)) as LoginField[];
		if (found.length) {
			document.getElementById(`login-${found[0]}`)?.focus();
			return;
		}
		busy = true;
		try {
			await login(email.trim(), password);
			await goto(links.dashboard);
		} catch (err) {
			notice = authErrorMessage(err);
			unverified = err instanceof ApiError && err.code === 'email_unverified';
		} finally {
			busy = false;
		}
	}

	async function resend() {
		resending = true;
		try {
			await resendVerification(email.trim());
			unverified = false;
			notice = 'Tautan verifikasi baru sudah dikirim. Cek kotak masuk dan folder spam Anda.';
		} catch (err) {
			notice = authErrorMessage(err);
		} finally {
			resending = false;
		}
	}

	const field =
		'h-12 w-full rounded-xl border bg-surface px-4 text-[15px] leading-6 text-ink placeholder:text-ink-muted focus:border-border-strong';
	const label = 'text-xs leading-[18px] font-semibold';
	const fieldError = 'mt-2 text-xs leading-[18px] font-semibold text-neg-ink';
</script>

<div class="min-h-dvh lg:grid lg:grid-cols-[55fr_45fr]">
	<!-- Panel foto: hanya desktop. -->
	<aside class="relative hidden overflow-hidden lg:flex lg:min-h-dvh lg:flex-col lg:p-8">
		<enhanced:img
			src="#lib/assets/hero-house.webp"
			sizes="55vw"
			alt=""
			class="absolute inset-0 size-full object-cover object-[42%_30%]"
			loading="lazy"
		/>
		<!-- Foto memudar ke warna latar di bawah agar judul terbaca; di tema gelap sedikit diredupkan. -->
		<div class="absolute inset-0 dark:bg-bg/35"></div>
		<div
			class="absolute inset-0 bg-linear-to-t from-bg from-8% via-bg/75 via-30% to-transparent to-55%"
		></div>

		<a href="/" class="relative w-fit rounded-lg" aria-label="Sentimen Properti, ke beranda">
			<Logo class="h-10" />
		</a>
		<div class="relative mt-auto">
			<p class="text-xs leading-[18px] font-semibold tracking-[0.18em] text-ink-muted uppercase">
				Selamat datang kembali
			</p>
			<p
				class="mt-6 text-[clamp(3rem,4.7vw,4.25rem)] leading-[1.03] font-extrabold tracking-[-0.035em]"
			>
				Lanjutkan membaca<br /><span class="text-brand-ink">suara warga</span>.
			</p>
			<ul class="mt-6 grid gap-2 text-lg leading-7 font-semibold">
				{#each features as f (f)}
					<li class="flex items-center gap-4">
						<Icon name="check" size={18} class="shrink-0 text-brand-ink" />{f}
					</li>
				{/each}
			</ul>
		</div>
	</aside>

	<!-- Top bar: HP dan tablet (halaman akun hanya memakai logo, tanpa tab bar). -->
	<header
		class="sticky top-0 z-10 flex h-14 items-center border-b border-border bg-bg/90 px-4 backdrop-blur lg:hidden"
	>
		<a href="/" class="flex h-11 items-center rounded-lg" aria-label="Sentimen Properti, ke beranda">
			<Logo class="h-[26px]" />
		</a>
	</header>

	<main class="flex flex-col px-4 pt-6 pb-8 lg:min-h-dvh lg:px-8 lg:pt-8">
		<p class="hidden text-sm leading-[22px] text-ink-muted lg:block lg:text-right">
			Belum punya akun?
			<a
				href={links.signup}
				class="inline-flex min-h-11 items-center font-bold text-brand-ink hover:underline"
				>Daftar</a
			>
		</p>

		<div class="mx-auto w-full max-w-110 lg:my-auto">
			<h1 class="text-[26px] leading-[30px] font-bold tracking-[-0.03em] lg:text-[44px] lg:leading-12">
				Masuk
			</h1>
			<p class="mt-2 text-[15px] leading-6 text-ink-muted">
				Masuk untuk melihat dashboard sentimen Anda.
			</p>

			<form class="mt-6 grid gap-4 lg:gap-6" novalidate {onsubmit}>
				<div>
					<label for="login-email" class={label}>Email</label>
					<input
						id="login-email"
						name="email"
						type="email"
						inputmode="email"
						autocomplete="email"
						placeholder="nama@gmail.com"
						bind:value={email}
						aria-invalid={errors.email ? true : undefined}
						aria-describedby={errors.email ? 'login-email-error' : undefined}
						class="{field} mt-2 {errors.email ? 'border-neg-ink' : 'border-border'}"
					/>
					{#if errors.email}<p id="login-email-error" class={fieldError}>{errors.email}</p>{/if}
				</div>

				<div>
					<!-- Baris tetap setinggi label (18px). Tautan setinggi 44px (target sentuh) ditarik
					     13px ke atas dan bawah lewat margin negatif, jadi isian tidak terdorong turun. -->
					<div class="flex items-center justify-between gap-4">
						<label for="login-password" class={label}>Kata sandi</label>
						<a
							href={links.forgotPassword}
							class="-my-[13px] inline-flex min-h-11 items-center rounded-sm text-xs leading-[18px] font-semibold text-brand-ink hover:underline"
							>Lupa kata sandi?</a
						>
					</div>
					<div class="relative mt-2">
						<input
							id="login-password"
							name="password"
							type={showPassword ? 'text' : 'password'}
							autocomplete="current-password"
							placeholder="Kata sandi Anda"
							bind:value={password}
							aria-invalid={errors.password ? true : undefined}
							aria-describedby={errors.password ? 'login-password-error' : undefined}
							class="{field} pr-20 {errors.password ? 'border-neg-ink' : 'border-border'}"
						/>
						<button
							type="button"
							class="absolute inset-y-0 right-0 min-w-11 rounded-r-xl px-4 text-xs leading-[18px] font-semibold hover:bg-surface-sunken"
							aria-controls="login-password"
							aria-pressed={showPassword}
							onclick={() => (showPassword = !showPassword)}
						>
							{showPassword ? 'Sembunyikan' : 'Lihat'}
						</button>
					</div>
					{#if errors.password}
						<p id="login-password-error" class={fieldError}>{errors.password}</p>
					{/if}
				</div>

				<p class="text-center text-sm leading-[22px] text-ink-muted lg:hidden">
					Belum punya akun?
					<!-- Tinggi 44px (target sentuh) ditarik keluar baris agar jarak ke tombol tetap rapat. -->
					<a
						href={links.signup}
						class="-my-2.5 inline-flex min-h-11 items-center font-bold text-brand-ink hover:underline"
						>Daftar</a
					>
				</p>

				<div>
					<button
						type="submit"
						disabled={busy}
						class="inline-flex h-13 w-full items-center justify-center gap-3 rounded-full bg-brand text-[15px] font-bold text-on-brand shadow-neumorph-brand transition-[background-color,box-shadow,transform] hover:bg-brand-hover active:translate-y-px active:shadow-neumorph-pressed disabled:cursor-wait disabled:opacity-70"
					>
						{#if busy}Memproses…{:else}Masuk <Icon name="arrow-right" size={16} />{/if}
					</button>
					<p class="mt-3 text-center text-sm leading-[22px] text-ink-muted empty:hidden" role="status">
						{notice}
					</p>
					{#if unverified}
						<p class="text-center">
							<button
								type="button"
								disabled={resending}
								class="inline-flex min-h-11 items-center rounded-sm text-sm leading-[22px] font-bold text-brand-ink hover:underline disabled:cursor-wait disabled:opacity-70"
								onclick={() => void resend()}
							>
								{resending ? 'Mengirim…' : 'Kirim ulang tautan verifikasi'}
							</button>
						</p>
					{/if}
				</div>

				<GoogleButton
					label="Masuk dengan Google"
					onclick={() => location.assign(links.googleAuth)}
				/>
			</form>
		</div>
	</main>
</div>
