<script lang="ts">
	import { links } from '#lib/links.js';
	import Icon from '#lib/ui/Icon.svelte';
	import Logo from '#lib/ui/Logo.svelte';
	import GoogleButton from '#lib/features/auth/GoogleButton.svelte';
	import { ApiError, resendVerification, signup } from '#lib/api.js';
	import { authErrorMessage } from '#lib/features/auth/messages.js';
	import {
		liveServerErrors,
		PASSWORD_MIN,
		passwordStrength,
		resendWait,
		STRENGTH_LABEL,
		validateSignup,
		type SignupErrors,
		type SignupField,
		type SignupInput
	} from '#lib/features/auth/signup.js';

	const features = [
		'Peta sentimen per daerah',
		'Word cloud dan tren 30 hari',
		'Training model dari data Anda sendiri'
	];

	let name = $state('');
	let email = $state('');
	let company = $state('');
	let password = $state('');
	let showPassword = $state(false);
	let submitted = $state(false);
	let notice = $state('');
	let busy = $state(false);
	// Galat per kolom dari server untuk isian yang terakhir dikirim.
	let server = $state<{ fields?: Record<string, string>; sent: SignupInput } | null>(null);
	// Setelah daftar berhasil: email tujuan tautan verifikasi dan waktu kirim terakhir (ms).
	let sentTo = $state('');
	let sentAt = $state(0);
	let now = $state(Date.now());
	let resending = $state(false);

	const input = $derived({ name, email, company, password });
	// Pesan galat baru muncul setelah tombol Daftar ditekan, lalu ikut diperbarui saat mengetik.
	const errors: SignupErrors = $derived(
		submitted ? { ...liveServerErrors(server?.fields, server?.sent ?? input, input), ...validateSignup(input) } : {}
	);
	const strength = $derived(passwordStrength(password));
	const segmentColor = { 1: 'bg-neg', 2: 'bg-ink-muted', 3: 'bg-pos' } as const;
	const wait = $derived(resendWait(sentAt, now));

	// Hitung mundur tombol "Kirim ulang" selama panel "Cek email Anda" tampil.
	$effect(() => {
		if (!sentTo) return;
		const id = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(id);
	});

	async function onsubmit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		submitted = true;
		notice = '';
		server = null;
		const found = Object.keys(validateSignup(input)) as SignupField[];
		if (found.length) {
			document.getElementById(`signup-${found[0]}`)?.focus();
			return;
		}
		const sent = { ...input };
		busy = true;
		try {
			await signup({ ...sent, email: sent.email.trim() });
			sentTo = sent.email.trim();
			sentAt = now = Date.now();
		} catch (err) {
			if (err instanceof ApiError && err.code === 'invalid_input' && err.fields) {
				server = { fields: err.fields, sent };
				const first = (Object.keys(err.fields) as SignupField[])[0];
				if (first) document.getElementById(`signup-${first}`)?.focus();
			} else {
				notice = authErrorMessage(err);
			}
		} finally {
			busy = false;
		}
	}

	async function resend() {
		resending = true;
		notice = '';
		try {
			await resendVerification(sentTo);
			sentAt = now = Date.now();
			notice = 'Tautan baru sudah dikirim.';
		} catch (err) {
			notice = authErrorMessage(err);
		} finally {
			resending = false;
		}
	}

	function changeEmail() {
		sentTo = '';
		notice = '';
	}

	const field =
		'h-12 w-full rounded-xl border bg-surface px-4 text-[15px] leading-6 text-ink placeholder:text-ink-muted focus:border-border-strong';
	const label = 'text-xs leading-[18px] font-semibold';
	const errorText = 'mt-2 text-xs leading-[18px] font-semibold text-neg-ink';
</script>

{#snippet loginLink()}
	<p class="text-sm leading-[22px] text-ink-muted">
		Sudah punya akun?
		<a href={links.login} class="inline-flex min-h-11 items-center font-bold text-brand-ink hover:underline"
			>Masuk</a
		>
	</p>
{/snippet}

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
			<p class="text-xs leading-[18px] font-semibold tracking-[0.18em] text-ink-muted uppercase">Akun baru</p>
			<p
				class="mt-6 text-[clamp(3rem,4.7vw,4.25rem)] leading-[1.03] font-extrabold tracking-[-0.035em]"
			>
				Dengar suara<br />warga <span class="text-brand-ink">sebelum</span><br />memilih lokasi.
			</p>
			<ul class="mt-6 grid gap-2 text-lg leading-7 font-semibold">
				{#each features as f (f)}
					<li class="flex items-center gap-4">
						<Icon name="check" size={18} class="text-brand-ink" />{f}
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
		<div class="hidden justify-end lg:flex">{@render loginLink()}</div>

		<div class="mx-auto w-full max-w-110 lg:my-auto">
			{#if sentTo}
				<span
					class="inline-flex size-12 items-center justify-center rounded-2xl bg-surface text-brand-ink shadow-neumorph"
					aria-hidden="true"
				>
					<Icon name="check" size={22} />
				</span>
				<h1
					class="mt-6 text-[26px] leading-[30px] font-bold tracking-[-0.03em] lg:text-[44px] lg:leading-12"
				>
					Cek email Anda
				</h1>
				<p class="mt-2 text-[15px] leading-6 text-ink-muted">
					Kami mengirim tautan verifikasi ke <strong class="font-semibold break-all text-ink">{sentTo}</strong>.
					Buka tautan itu untuk mengaktifkan akun, lalu masuk dengan kata sandi Anda. Tautan berlaku 24 jam.
				</p>
				<p class="mt-4 text-sm leading-[22px] text-ink-muted">
					Tidak ada di kotak masuk? Cek folder spam, atau kirim ulang tautannya.
				</p>

				<div class="mt-6 grid gap-3">
					<button
						type="button"
						disabled={wait > 0 || resending}
						class="inline-flex h-13 w-full items-center justify-center gap-3 rounded-full border border-border bg-surface text-[15px] font-bold text-ink transition-colors hover:bg-surface-sunken disabled:cursor-not-allowed disabled:text-ink-muted disabled:hover:bg-surface"
						onclick={() => void resend()}
					>
						{#if resending}Mengirim…{:else if wait > 0}Kirim ulang ({wait} dtk){:else}Kirim ulang{/if}
					</button>
					<p class="text-center text-sm leading-[22px] text-ink-muted empty:hidden" role="status">{notice}</p>
					<p class="text-center text-sm leading-[22px] text-ink-muted">
						Salah email?
						<button
							type="button"
							class="-my-2.5 inline-flex min-h-11 items-center font-bold text-brand-ink hover:underline"
							onclick={changeEmail}>Ganti email</button
						>
					</p>
				</div>
			{:else}
			<h1 class="text-[26px] leading-[30px] font-bold tracking-[-0.03em] lg:text-[44px] lg:leading-12">
				Buat akun
			</h1>
			<p class="mt-2 text-[15px] leading-6 text-ink-muted">Isi data di bawah ini. Hanya butuh satu menit.</p>

			<form class="mt-6 grid gap-4 lg:gap-6" novalidate {onsubmit}>
				<div>
					<label for="signup-name" class={label}>Nama lengkap</label>
					<input
						id="signup-name"
						name="name"
						autocomplete="name"
						placeholder="Contoh: Rina Wijaya"
						bind:value={name}
						aria-invalid={errors.name ? true : undefined}
						aria-describedby={errors.name ? 'signup-name-error' : undefined}
						class="{field} mt-2 {errors.name ? 'border-neg-ink' : 'border-border'}"
					/>
					{#if errors.name}<p id="signup-name-error" class={errorText}>{errors.name}</p>{/if}
				</div>

				<div>
					<label for="signup-email" class={label}>Email</label>
					<input
						id="signup-email"
						name="email"
						type="email"
						inputmode="email"
						autocomplete="email"
						placeholder="nama@gmail.com"
						bind:value={email}
						aria-invalid={errors.email ? true : undefined}
						aria-describedby={errors.email ? 'signup-email-error' : undefined}
						class="{field} mt-2 {errors.email ? 'border-neg-ink' : 'border-border'}"
					/>
					{#if errors.email}<p id="signup-email-error" class={errorText}>{errors.email}</p>{/if}
				</div>

				<div>
					<label for="signup-company" class={label}>
						Perusahaan <span class="font-normal text-ink-muted">(opsional)</span>
					</label>
					<input
						id="signup-company"
						name="company"
						autocomplete="organization"
						placeholder="Contoh: PT Sieto Utama"
						bind:value={company}
						aria-invalid={errors.company ? true : undefined}
						aria-describedby={errors.company ? 'signup-company-error' : undefined}
						class="{field} mt-2 {errors.company ? 'border-neg-ink' : 'border-border'}"
					/>
					{#if errors.company}<p id="signup-company-error" class={errorText}>{errors.company}</p>{/if}
				</div>

				<div>
					<label for="signup-password" class={label}>Kata sandi</label>
					<div class="relative mt-2">
						<input
							id="signup-password"
							name="password"
							type={showPassword ? 'text' : 'password'}
							autocomplete="new-password"
							placeholder="Minimal {PASSWORD_MIN} karakter"
							bind:value={password}
							aria-invalid={errors.password ? true : undefined}
							aria-describedby="signup-password-hint{errors.password ? ' signup-password-error' : ''}"
							class="{field} pr-24 {errors.password ? 'border-neg-ink' : 'border-border'}"
						/>
						<button
							type="button"
							class="absolute inset-y-0 right-0 min-w-11 rounded-r-xl px-4 text-xs leading-[18px] font-semibold hover:bg-surface-sunken"
							aria-controls="signup-password"
							aria-pressed={showPassword}
							onclick={() => (showPassword = !showPassword)}
						>
							{showPassword ? 'Sembunyikan' : 'Lihat'}
						</button>
					</div>
					<div class="mt-2 grid grid-cols-3 gap-2" aria-hidden="true">
						{#each [1, 2, 3] as seg (seg)}
							<span
								class="h-1 rounded-full transition-colors {strength >= seg
									? segmentColor[strength as 1 | 2 | 3]
									: 'bg-border'}"
							></span>
						{/each}
					</div>
					<p id="signup-password-hint" class="mt-2 text-sm leading-[22px] text-ink-muted" aria-live="polite">
						Kekuatan kata sandi: {STRENGTH_LABEL[strength]}. Gabungkan huruf besar, angka, dan simbol.
					</p>
					{#if errors.password}
						<p id="signup-password-error" class={errorText}>{errors.password}</p>
					{/if}
				</div>

				<div class="flex justify-center lg:hidden">{@render loginLink()}</div>

				<div>
					<button
						type="submit"
						disabled={busy}
						class="inline-flex h-13 w-full items-center justify-center gap-3 rounded-full bg-brand text-[15px] font-bold text-on-brand shadow-neumorph-brand transition-[background-color,box-shadow,transform] hover:bg-brand-hover active:translate-y-px active:shadow-neumorph-pressed disabled:cursor-wait disabled:opacity-70"
					>
						{#if busy}Memproses…{:else}Daftar <Icon name="arrow-right" size={16} />{/if}
					</button>
					<p class="mt-3 text-center text-sm leading-[22px] text-ink-muted empty:hidden" role="status">{notice}</p>
				</div>

				<GoogleButton
					label="Daftar dengan Google"
					onclick={() => location.assign(links.googleAuth)}
				/>
			</form>
			{/if}
		</div>
	</main>
</div>
