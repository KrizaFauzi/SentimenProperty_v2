<script lang="ts">
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { logout, type User } from '#lib/api.js';
	import { links } from '#lib/links.js';
	import Icon, { type IconName } from '#lib/ui/Icon.svelte';
	import Logo from '#lib/ui/Logo.svelte';
	import ThemeToggle from '#lib/ui/ThemeToggle.svelte';

	// Kerangka dashboard (SYSTEM DESIGN.md §4, §7). Lebar > 600px: menu samping 208px.
	// HP (≤ 600px): top bar 56px (logo + menu ⋯ berisi aksi halaman) dan tab bar bawah 5 tab.
	// Logo di semua halaman (termasuk dashboard) kembali ke beranda `/`.
	type Page = 'summary' | 'map' | 'annotation' | 'training' | 'models';
	let {
		active,
		menu,
		children
	}: {
		active: Page;
		/** Isi menu ⋯ di HP: aksi halaman ini saja. Terima fungsi `close` untuk menutup menu. */
		menu?: Snippet<[() => void]>;
		children: Snippet;
	} = $props();

	const nav: { id: Page; label: string; tab: string; href: string; icon: IconName }[] = [
		{ id: 'summary', label: 'Ringkasan', tab: 'Ringkasan', href: links.dashboard, icon: 'chart' },
		{ id: 'map', label: 'Peta Daerah', tab: 'Peta', href: links.regionMap, icon: 'map' },
		{ id: 'annotation', label: 'Anotasi', tab: 'Anotasi', href: links.annotation, icon: 'tag' },
		{ id: 'training', label: 'Training', tab: 'Training', href: links.training, icon: 'sliders' },
		{ id: 'models', label: 'Model & Dataset', tab: 'Model', href: links.models, icon: 'database' }
	];

	// Diisi penjaga src/routes/dashboard/+layout.ts.
	const user = $derived(page.data.user as User | undefined);

	// Gagal menghapus sesi di server tetap dibawa ke /login (cookie mungkin sudah tidak berlaku).
	async function signOut() {
		try {
			await logout();
		} catch {
			// Cookie sesi tetap dihapus server; abaikan galat agar tidak jadi unhandled rejection.
		}
		await goto(links.login);
	}

	let menuEl = $state<HTMLDivElement>();
	const closeMenu = () => menuEl?.hidePopover();
</script>

<div data-surface="dashboard" class="min-h-dvh bg-bg text-ink">
	<!-- Menu samping: lebar > 600px. -->
	<aside
		class="fixed inset-y-0 left-0 hidden w-52 flex-col border-r border-border bg-surface px-3 pt-6 pb-4 nav:flex"
	>
		<a
			href="/"
			class="mx-3 flex h-11 w-32 items-center rounded-lg"
			aria-label="Sentimen Properti, ke beranda"
		>
			<Logo class="w-32" />
		</a>
		<nav aria-label="Menu dashboard" class="mt-6">
			<ul class="grid gap-1">
				{#each nav as item (item.id)}
					<li>
						<a
							href={item.href}
							aria-current={item.id === active ? 'page' : undefined}
							class="flex h-10 items-center rounded-lg px-3 text-sm leading-[22px] font-medium transition-colors {item.id ===
							active
								? 'bg-brand font-semibold text-on-brand'
								: 'text-ink hover:bg-surface-sunken'}">{item.label}</a
						>
					</li>
				{/each}
			</ul>
		</nav>
		<div class="mt-auto grid gap-3 px-3">
			{#if user}
				<div class="min-w-0 border-t border-border pt-3">
					<p class="truncate text-sm leading-[22px] font-semibold text-ink" title={user.name}>{user.name}</p>
					<p class="truncate text-xs leading-[18px] text-ink-muted" title={user.email}>{user.email}</p>
				</div>
			{/if}
			<button
				type="button"
				class="-mx-3 flex h-10 items-center gap-2 rounded-lg px-3 text-sm leading-[22px] font-medium text-ink hover:bg-surface-sunken"
				onclick={signOut}
			>
				<Icon name="logout" size={16} />Keluar
			</button>
		</div>
	</aside>

	<!-- Tombol tema: desktop, menempel di pojok kanan bawah layar dan mengambang di atas konten. HP tanpa tombol tema. -->
	<div class="fixed right-6 bottom-6 z-[1100] hidden rounded-full shadow-soft nav:block">
		<ThemeToggle />
	</div>

	<!-- Top bar: HP. -->
	<header
		class="sticky top-0 z-[1100] flex h-14 items-center justify-between border-b border-border bg-bg/90 px-4 backdrop-blur nav:hidden"
	>
		<a
			href="/"
			class="flex h-11 items-center rounded-lg"
			aria-label="Sentimen Properti, ke beranda"
		>
			<Logo class="w-32" />
		</a>
		<!-- HP: logo, lalu Keluar + menu ⋯ (SYSTEM DESIGN.md §7); tema mengikuti pilihan tersimpan / sistem. -->
		<div class="flex items-center gap-1">
			<button
				type="button"
				aria-label="Keluar"
				title={user ? `Keluar (${user.email})` : 'Keluar'}
				class="inline-flex size-11 items-center justify-center rounded-lg text-ink hover:bg-surface-sunken"
				onclick={signOut}
			>
				<Icon name="logout" size={20} />
			</button>
			{#if menu}
				<button
					type="button"
					popovertarget="dashboard-menu"
					aria-label="Aksi halaman"
					class="inline-flex size-11 items-center justify-center rounded-lg text-ink hover:bg-surface-sunken"
				>
					<Icon name="more" size={20} class="[stroke-width:3]" />
				</button>
			{/if}
		</div>
	</header>
	{#if menu}
		<div
			bind:this={menuEl}
			id="dashboard-menu"
			popover="auto"
			class="fixed inset-[56px_16px_auto_auto] m-0 min-w-52 rounded-[14px] border border-border bg-surface p-1 text-ink shadow-soft"
		>
			{@render menu(closeMenu)}
		</div>
	{/if}

	<div class="nav:pl-52">
		<main class="mx-auto max-w-[1280px] px-4 pt-6 pb-[calc(48px+env(safe-area-inset-bottom)+24px)] nav:px-8 nav:pt-8 nav:pb-10">
			{@render children()}
		</main>
	</div>

	<!-- Tab bar bawah: HP. 48px (SYSTEM DESIGN.md §7; dulu 54px): 54px terasa terlalu besar saat diuji di iPhone 16 Pro Max, iPhone SE, Pixel 10. -->
	<nav
		aria-label="Menu dashboard"
		class="fixed inset-x-0 bottom-0 z-[1100] border-t border-border bg-surface pb-[env(safe-area-inset-bottom)] nav:hidden"
	>
		<ul class="grid grid-cols-5">
			{#each nav as item (item.id)}
				{@const on = item.id === active}
				<li>
					<a
						href={item.href}
						aria-current={on ? 'page' : undefined}
						class="flex h-[48px] flex-col items-center justify-center gap-0.5 text-[11px] leading-[13px] font-semibold {on
							? 'text-brand-ink'
							: 'text-ink-muted'}"
					>
						<span
							class="flex h-[20px] w-[40px] items-center justify-center rounded-full {on ? 'bg-brand-tint' : ''}"
						>
							<Icon name={item.icon} size={16} />
						</span>
						{item.tab}
					</a>
				</li>
			{/each}
		</ul>
	</nav>
</div>
