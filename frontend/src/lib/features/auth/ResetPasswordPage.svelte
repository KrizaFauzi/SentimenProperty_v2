<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { links } from '#lib/links.js';
	import Icon from '#lib/ui/Icon.svelte';
	import Logo from '#lib/ui/Logo.svelte';
	import { ApiError, resetPassword } from '#lib/api.js';
	import { authErrorMessage } from '#lib/features/auth/messages.js';
	import { validateResetPassword, type ResetPasswordErrors } from '#lib/features/auth/reset-password.js';
	import { PASSWORD_MIN, passwordStrength, STRENGTH_LABEL } from '#lib/features/auth/signup.js';

	// Token dari tautan di email atur ulang sandi (/reset-password?token=…).
	const token = page.url.searchParams.get('token') ?? '';

	let password = $state('');
	let showPassword = $state(false);
	let submitted = $state(false);
	let notice = $state('');
	let busy = $state(false);
	// Server menolak token (dipakai, kedaluwarsa, atau salah): form tidak berguna lagi.
	let expired = $state(false);

	// Pesan galat baru muncul setelah tombol Simpan ditekan, lalu ikut diperbarui saat mengetik.
	const errors: ResetPasswordErrors = $derived(submitted ? validateResetPassword({ password }) : {});
	const strength = $derived(passwordStrength(password));
	const segmentColor = { 1: 'bg-neg', 2: 'bg-ink-muted', 3: 'bg-pos' } as const;

	async function onsubmit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		submitted = true;
		notice = '';
		if (validateResetPassword({ password }).password) {
			document.getElementById('reset-password')?.focus();
			return;
		}
		busy = true;
		try {
			await resetPassword(token, password);
			await goto(links.dashboard);
		} catch (err) {
			expired = err instanceof ApiError && err.code === 'invalid_token';
			notice = err instanceof ApiError && err.fields?.password ? err.fields.password : authErrorMessage(err);
		} finally {
			busy = false;
		}
	}

	const field =
		'h-12 w-full rounded-xl border bg-surface px-4 text-[15px] leading-6 text-ink placeholder:text-ink-muted focus:border-border-strong';
	const brandButton =
		'inline-flex h-13 w-full items-center justify-center gap-3 rounded-full bg-brand text-[15px] font-bold text-on-brand shadow-neumorph-brand transition-[background-color,box-shadow,transform] hover:bg-brand-hover active:translate-y-px active:shadow-neumorph-pressed';
</script>

<!-- Tata letak sama dengan Lupa kata sandi: top bar logo + form di tengah, tanpa foto. -->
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
				Buat kata sandi baru
			</h1>

			{#if !token || expired}
				<p class="mt-2 text-[15px] leading-6 text-ink-muted" role="status">
					{token
						? 'Tautan ini sudah tidak berlaku: sudah dipakai, atau lewat dari 1 jam.'
						: 'Tautan atur ulang tidak lengkap. Buka lagi tautan dari email Anda, atau minta tautan baru.'}
				</p>
				<a href={links.forgotPassword} class="{brandButton} mt-6">
					Minta tautan baru <Icon name="arrow-right" size={16} />
				</a>
			{:else}
				<p class="mt-2 text-[15px] leading-6 text-ink-muted">
					Setelah disimpan, Anda langsung masuk dan perangkat lain akan keluar.
				</p>

				<form class="mt-6 grid gap-4 lg:gap-6" novalidate {onsubmit}>
					<div>
						<label for="reset-password" class="text-xs leading-[18px] font-semibold">Kata sandi baru</label>
						<div class="relative mt-2">
							<input
								id="reset-password"
								name="password"
								type={showPassword ? 'text' : 'password'}
								autocomplete="new-password"
								placeholder="Minimal {PASSWORD_MIN} karakter"
								bind:value={password}
								aria-invalid={errors.password ? true : undefined}
								aria-describedby="reset-password-hint{errors.password ? ' reset-password-error' : ''}"
								class="{field} pr-24 {errors.password ? 'border-neg-ink' : 'border-border'}"
							/>
							<button
								type="button"
								class="absolute inset-y-0 right-0 min-w-11 rounded-r-xl px-4 text-xs leading-[18px] font-semibold hover:bg-surface-sunken"
								aria-controls="reset-password"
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
						<p id="reset-password-hint" class="mt-2 text-sm leading-[22px] text-ink-muted" aria-live="polite">
							Kekuatan kata sandi: {STRENGTH_LABEL[strength]}. Gabungkan huruf besar, angka, dan simbol.
						</p>
						{#if errors.password}
							<p id="reset-password-error" class="mt-2 text-xs leading-[18px] font-semibold text-neg-ink">
								{errors.password}
							</p>
						{/if}
					</div>

					<div>
						<button type="submit" disabled={busy} class="{brandButton} disabled:cursor-wait disabled:opacity-70">
							{#if busy}Menyimpan…{:else}Simpan dan masuk <Icon name="arrow-right" size={16} />{/if}
						</button>
						<p class="mt-3 text-center text-sm leading-[22px] text-ink-muted empty:hidden" role="status">
							{notice}
						</p>
					</div>
				</form>
			{/if}
		</div>
	</main>
</div>
