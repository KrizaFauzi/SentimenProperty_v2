<script lang="ts">
	import { tick } from 'svelte';
	import Icon from './Icon.svelte';

	// Dropdown dengan daftar pilihan bergaya menu pop-up (SYSTEM DESIGN.md §7): sudut 14px,
	// item 44px, bayangan lembut, centang di pilihan aktif. Pola ARIA "select-only combobox":
	// fokus tetap di pemicu, pilihan disorot lewat aria-activedescendant.
	// Tanpa pilihan: pemicu nonaktif dan menampilkan `placeholder`.
	type Option = { value: string; label: string };
	let {
		id,
		options,
		value = $bindable(),
		labelledby,
		placeholder = '',
		disabled = false,
		class: cls = ''
	}: {
		id: string;
		options: Option[];
		value: string;
		/** id elemen label (pemicu bukan elemen form, jadi `<label for>` tidak berlaku). */
		labelledby: string;
		placeholder?: string;
		disabled?: boolean;
		/** Kelas tambahan pemicu, mis. warna latar. */
		class?: string;
	} = $props();

	let open = $state(false);
	let active = $state(0);
	let up = $state(false);
	let trigger = $state<HTMLDivElement>();
	let list = $state<HTMLUListElement>();

	const off = $derived(disabled || options.length === 0);
	const selectedIndex = $derived(options.findIndex((o) => o.value === value));
	const current = $derived(options[selectedIndex]);
	const optionId = (i: number) => `${id}-opt-${i}`;

	const ITEM = 44;
	const PAD = 8;
	const MAX_ITEMS = 6;

	async function show(at = Math.max(0, selectedIndex)) {
		if (off) return;
		active = at;
		// Buka ke atas bila ruang di bawah (di atas tab bar HP) tidak cukup.
		const r = trigger?.getBoundingClientRect();
		const need = Math.min(options.length, MAX_ITEMS) * ITEM + PAD + 64;
		up = !!r && window.innerHeight - r.bottom < need && r.top > need;
		open = true;
		await tick();
		reveal();
	}

	function hide() {
		open = false;
	}

	function choose(i: number) {
		value = options[i].value;
		hide();
		trigger?.focus();
	}

	function reveal() {
		list?.querySelector(`#${CSS.escape(optionId(active))}`)?.scrollIntoView({ block: 'nearest' });
	}

	function move(to: number) {
		active = Math.max(0, Math.min(options.length - 1, to));
		reveal();
	}

	// Ketik huruf = lompat ke pilihan berawalan huruf itu.
	let typed = '';
	let typedTimer: ReturnType<typeof setTimeout> | undefined;
	function typeahead(ch: string) {
		clearTimeout(typedTimer);
		typed += ch.toLowerCase();
		typedTimer = setTimeout(() => (typed = ''), 500);
		const start = open ? active : Math.max(0, selectedIndex);
		const order = [...options.keys()].map((k) => (start + 1 + k) % options.length);
		const hit = order.find((i) => options[i].label.toLowerCase().startsWith(typed));
		if (hit === undefined) return;
		if (open) move(hit);
		else value = options[hit].value;
	}

	function onkeydown(e: KeyboardEvent) {
		if (off) return;
		const last = options.length - 1;
		if (!open) {
			if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) {
				e.preventDefault();
				void show();
			} else if (e.key === 'Home' || e.key === 'End') {
				e.preventDefault();
				void show(e.key === 'Home' ? 0 : last);
			} else if (e.key.length === 1 && /\S/.test(e.key)) typeahead(e.key);
			return;
		}
		switch (e.key) {
			case 'ArrowDown':
				e.preventDefault();
				move(active + 1);
				break;
			case 'ArrowUp':
				e.preventDefault();
				if (e.altKey) choose(active);
				else move(active - 1);
				break;
			case 'Home':
			case 'PageUp':
				e.preventDefault();
				move(0);
				break;
			case 'End':
			case 'PageDown':
				e.preventDefault();
				move(last);
				break;
			case 'Enter':
			case ' ':
				e.preventDefault();
				choose(active);
				break;
			case 'Escape':
				e.preventDefault();
				hide();
				break;
			case 'Tab':
				choose(active);
				break;
			default:
				if (e.key.length === 1 && /\S/.test(e.key)) typeahead(e.key);
		}
	}
</script>

<div class="relative">
	<div
		bind:this={trigger}
		{id}
		role="combobox"
		tabindex={off ? -1 : 0}
		aria-labelledby={labelledby}
		aria-controls="{id}-list"
		aria-expanded={open}
		aria-haspopup="listbox"
		aria-disabled={off || undefined}
		aria-activedescendant={open ? optionId(active) : undefined}
		onclick={() => (open ? hide() : show())}
		{onkeydown}
		onblur={hide}
		class="flex h-11 w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-3 text-sm leading-[22px] text-ink select-none aria-disabled:cursor-not-allowed aria-disabled:text-ink-muted {open
			? 'border-ink'
			: 'border-border-strong'} {cls}"
	>
		<span class="truncate">{current?.label ?? placeholder}</span>
		<Icon name="chevron-down" size={16} class="shrink-0 text-ink-muted {open ? 'rotate-180' : ''}" />
	</div>

	<ul
		bind:this={list}
		id="{id}-list"
		role="listbox"
		aria-labelledby={labelledby}
		hidden={!open}
		class="absolute inset-x-0 z-20 max-h-[272px] min-w-52 overflow-y-auto rounded-[14px] border border-border bg-surface p-1 text-ink shadow-soft {up
			? 'bottom-full mb-1'
			: 'top-full mt-1'}"
	>
		{#each options as o, i (o.value)}
			{@const selected = i === selectedIndex}
			<!-- Klik ditangani di pointerdown + preventDefault agar fokus tidak lepas dari pemicu. -->
			<li
				id={optionId(i)}
				role="option"
				aria-selected={selected}
				onpointerdown={(e) => {
					e.preventDefault();
					choose(i);
				}}
				onpointermove={() => (active = i)}
				class="flex h-11 cursor-pointer items-center justify-between gap-3 rounded-[10px] px-3 text-sm leading-[22px] {i ===
				active
					? 'bg-surface-sunken'
					: ''} {selected ? 'font-semibold' : 'font-medium'}"
			>
				<span class="truncate">{o.label}</span>
				{#if selected}<Icon name="check" size={16} class="shrink-0 text-brand-ink" />{/if}
			</li>
		{/each}
	</ul>
</div>
