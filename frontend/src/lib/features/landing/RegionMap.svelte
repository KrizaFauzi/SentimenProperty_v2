<script lang="ts">
	import 'leaflet/dist/leaflet.css';
	import '@geoman-io/leaflet-geoman-free/dist/leaflet-geoman.css';
	import type { Map as LeafletMap, Polygon } from 'leaflet';
	import { inView } from 'motion';
	import { onMount } from 'svelte';
	import { loadLeaflet, OSM_ATTRIBUTION, OSM_TILES, type MapRegion } from '#lib/map/leaflet.js';
	import { REVEAL_STAGGER, revealOrder } from './scroll-effects';

	// Peta Leaflet + toolbar Geoman. Tiap daerah = poligon batas wilayahnya,
	// diwarnai lewat kelas CSS (sp-pos/neu/neg/nodata) agar ikut token tema.
	let {
		regions,
		focus,
		label,
		locked = false,
		reveal = false,
		class: cls = ''
	}: {
		/** Harus referensi stabil: array baru = semua poligon digambar ulang. */
		regions: MapRegion[];
		/** id daerah yang disorot dan diperbesar; tanpa ini peta memuat semua daerah. */
		focus?: string;
		label: string;
		/** Peta seperti gambar: tanpa geser/zoom/toolbar, tampilan tetap di `focus`. */
		locked?: boolean;
		/** Daerah mulai abu-abu, lalu terisi warna sentimennya (barat → timur) saat peta terlihat. */
		reveal?: boolean;
		class?: string;
	} = $props();

	let el: HTMLDivElement;
	let L = $state.raw<typeof import('leaflet')>();
	let map = $state.raw<LeafletMap>();
	let shapes = $state.raw(new Map<string, Polygon>());
	// Sengaja bukan $state: poligon tidak perlu digambar ulang saat efeknya selesai.
	let revealed = false;

	onMount(() => {
		let disposed = false;
		let m: LeafletMap | undefined;
		let ro: ResizeObserver | undefined;

		void loadLeaflet().then((lib) => {
			if (disposed) return;
			// Scroll & keyboard dimatikan: halaman tetap bisa di-scroll melewati peta,
			// dan tombol panah tetap milik carousel.
			// Zoom tetap bulat: zoom pecahan memunculkan garis tipis di antara tile.
			m = lib.map(el, {
				scrollWheelZoom: false,
				keyboard: false,
				...(locked && {
					dragging: false,
					touchZoom: false,
					doubleClickZoom: false,
					boxZoom: false,
					zoomControl: false
				})
			});
			m.attributionControl.setPrefix(false);
			lib.tileLayer(OSM_TILES, { maxZoom: 19, attribution: OSM_ATTRIBUTION }).addTo(m);
			if (!locked) {
				m.pm.addControls({
					position: 'topleft',
					drawMarker: false,
					drawCircleMarker: false,
					drawPolyline: false,
					drawText: false,
					cutPolygon: false,
					rotateMode: false
				});
			}
			ro = new ResizeObserver(() => m?.invalidateSize());
			ro.observe(el);
			L = lib;
			map = m;
		});

		return () => {
			disposed = true;
			ro?.disconnect();
			m?.remove();
		};
	});

	$effect(() => {
		if (!L || !map) return;
		const group = L.layerGroup().addTo(map);
		// Map biasa disengaja: diisi lalu diganti utuh ke `$state.raw` (shapes), bukan diubah di tempat.
		// eslint-disable-next-line svelte/prefer-svelte-reactivity
		const next = new Map<string, Polygon>();
		const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
		const pending = reveal && !revealed && !reduce ? ' sp-pending' : '';
		for (const r of regions) {
			// GeoJSON menyimpan [lng, lat]; Leaflet butuh [lat, lng].
			const latlngs = L.GeoJSON.coordsToLatLngs(r.shape, 2);
			const p = L.polygon(latlngs, { className: `sp-region sp-${r.kind}${pending}` }).bindTooltip(r.name, {
				sticky: true
			});
			p.addTo(group);
			next.set(r.id, p);
		}
		shapes = next;
		return () => group.remove();
	});

	// Efek "peta terisi": Motion mendeteksi kapan peta terlihat (sekali saja),
	// lalu kelas sp-pending dilepas bergiliran. Warnanya tetap dari kelas CSS
	// sp-* (transisi fill), bukan nilai warna di JS, agar ikut tema.
	$effect(() => {
		if (!reveal || revealed || shapes.size === 0) return;
		if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
		const current = shapes;
		const stop = inView(
			el,
			() => {
				revealed = true;
				stop();
				play(current);
			},
			{ amount: 0.5 }
		);
		return stop;
	});

	function play(polys: Map<string, Polygon>) {
		const order = revealOrder(
			[...polys].map(([id, p]) => ({ id, lng: p.getBounds().getCenter().lng }))
		);
		const els = order.flatMap((id) => polys.get(id)?.getElement() ?? []) as SVGElement[];
		els.forEach((e, i) => {
			e.style.transitionDelay = `${i * REVEAL_STAGGER}s`;
			e.classList.add('sp-revealing');
			e.classList.remove('sp-pending');
		});
		// Bersihkan jeda agar transisi berikutnya (mis. sorotan) tidak ikut tertunda.
		setTimeout(
			() => {
				for (const e of els) {
					e.style.transitionDelay = '';
					e.classList.remove('sp-revealing');
				}
			},
			(els.length * REVEAL_STAGGER + 0.7) * 1000
		);
	}

	let placed = false;

	$effect(() => {
		if (!L || !map || shapes.size === 0) return;

		// Batas poligon dihitung dari titiknya sendiri, jadi aman dipakai
		// sebelum peta punya tampilan awal.
		const target = focus ? shapes.get(focus) : undefined;
		const bounds = L.latLngBounds([]);
		for (const p of target ? [target] : shapes.values()) bounds.extend(p.getBounds());

		const opts = { padding: [24, 24] as [number, number], maxZoom: 12 };
		const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
		// flyTo butuh tampilan awal dan ukuran > 0 (kalau tidak, hasilnya NaN).
		const size = map.getSize();
		if (!placed || reduce || size.x === 0 || size.y === 0) map.fitBounds(bounds, opts);
		else map.flyToBounds(bounds, { ...opts, duration: 0.8 });
		placed = true;

		for (const [id, p] of shapes) {
			p.getElement()?.classList.toggle('sp-focus', id === focus);
			if (id === focus) p.bringToFront();
		}
	});
</script>

<div class="isolate w-full {cls}">
	<div
		bind:this={el}
		role="region"
		aria-label={label}
		class="aspect-[380/250] w-full overflow-hidden rounded-xl"
	></div>
</div>

<style>
	div :global(.leaflet-container) {
		background: var(--sp-bg);
		font: inherit;
	}
	/* Tile OSM hanya punya versi terang: dibalik agar menyatu dengan tema gelap. */
	:global([data-theme='dark']) div :global(.leaflet-tile-pane) {
		filter: invert(1) hue-rotate(180deg) brightness(0.95) contrast(0.9);
	}

	div :global(.sp-region) {
		stroke: var(--sp-ink-muted);
		stroke-width: 1.5;
		fill-opacity: 0.6;
		transition:
			fill 0.3s,
			stroke-width 0.3s;
	}
	div :global(.sp-pos) {
		fill: var(--sp-pos);
	}
	div :global(.sp-neu) {
		fill: var(--sp-neu);
	}
	div :global(.sp-neg) {
		fill: var(--sp-neg);
	}
	div :global(.sp-nodata) {
		fill: var(--sp-nodata);
		stroke-dasharray: 4 3;
	}
	div :global(.sp-region.sp-pending) {
		fill: var(--sp-nodata);
	}
	div :global(.sp-region.sp-revealing) {
		transition: fill 0.6s ease-out;
	}
	div :global(.sp-region.sp-focus) {
		stroke: var(--sp-ink);
		stroke-width: 3;
		fill-opacity: 0.75;
	}
</style>
