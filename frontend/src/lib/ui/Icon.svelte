<script lang="ts" module>
	// Ikon garis, tebal 1,75px, warna mengikuti teks (currentColor).
	const paths = {
		'arrow-right': 'M5 12h14M13 6l6 6-6 6',
		'arrow-left': 'M19 12H5M11 6l-6 6 6 6',
		moon: 'M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5Z',
		sun: 'M12 4V2M12 22v-2M4 12H2M22 12h-2M5.6 5.6 4.2 4.2M19.8 19.8l-1.4-1.4M5.6 18.4l-1.4 1.4M19.8 4.2l-1.4 1.4M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
		map: 'M9 4 3 6v14l6-2 6 2 6-2V4l-6 2-6-2ZM9 4v14M15 6v14',
		chart: 'M4 20h16M6 20v-6M10 20V8M14 20v-9M18 20v-4',
		sliders: 'M4 7h9M17 7h3M15 5v4M4 17h3M11 17h9M9 15v4',
		database:
			'M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3ZM4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3',
		upload: 'M12 16V4M7 9l5-5 5 5M4 20h16',
		check: 'M5 12.5l4.5 4.5L19 7',
		grid: 'M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z',
		more: 'M5 12h.01M12 12h.01M19 12h.01',
		search: 'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14ZM20 20l-4-4',
		download: 'M12 4v12M7 11l5 5 5-5M4 20h16',
		x: 'M6 6l12 12M18 6 6 18',
		filter: 'M4 7h16M7 12h10M10 17h4',
		'chevron-down': 'M6 9l6 6 6-6',
		tag: 'M3 12V4h8l10 10-8 8L3 12ZM7.5 7.5h.01',
		logout: 'M9 4H5v16h4M14 8l4 4-4 4M18 12H9'
	} as const;
	export type IconName = keyof typeof paths;
</script>

<script lang="ts">
	let { name, size = 16, class: cls = '' }: { name: IconName; size?: number; class?: string } =
		$props();
</script>

<svg
	class={cls}
	width={size}
	height={size}
	viewBox="0 0 24 24"
	fill="none"
	stroke="currentColor"
	stroke-width="1.75"
	stroke-linecap="round"
	stroke-linejoin="round"
	aria-hidden="true"><path d={paths[name]} /></svg
>
