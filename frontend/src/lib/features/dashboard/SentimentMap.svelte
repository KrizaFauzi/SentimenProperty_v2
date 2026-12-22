<script lang="ts" module>
	import type { MapKind } from '#lib/sentiment.js';
	import type { MultiPolygonCoords } from '#lib/map/leaflet.js';

	export type MapArea = {
		id: string;
		name: string;
		short: string;
		shape: MultiPolygonCoords;
		kind: MapKind;
		/** Isi baris kedua label: skor atau "n = 18" (kind 'empty': "Belum ada data"). */
		value: string;
		labelAt?: [number, number];
	};

	let uid = 0;
</script>

<script lang="ts">
	import 'leaflet/dist/leaflet.css';
	import '@geoman-io/leaflet-geoman-free/dist/leaflet-geoman.css';
	import type { LatLngTuple, Map as LeafletMap, Polygon, Tooltip } from 'leaflet';
	import { onMount } from 'svelte';
	import { HDX_ATTRIBUTION, loadLeaflet, OSM_TILES } from '#lib/map/leaflet.js';
	import { SENTIMENT_LABEL } from '#lib/ui/SentimentChip.svelte';

	// Peta sentimen dashboard: Leaflet + toolbar Geoman. Daerah diwarnai lewat kelas CSS
	// (sp-pos/neu/neg/nodata/empty) agar ikut tema; "Data kurang" diarsir lewat pola SVG.
	// Klik daerah = pilih (klik lagi = lepas); pilihan dipegang induk lewat `selected`.
	let {
		areas,
		view,
		selected,
		dimmed = [],
		tools = true,
		minZoom = 10,
		onselect,
		label
	}: {
		/** Harus referensi stabil: array baru = semua poligon digambar ulang. */
		areas: MapArea[];
		/** Tampilan awal peta; zoom dibulatkan ke bawah agar seluruhnya muat. */
		view: [LatLngTuple, LatLngTuple];
		selected?: string;
		/** Daerah yang diredupkan (mis. tidak cocok dengan "Sorot di peta"); tanpa menggambar ulang. */
		dimmed?: readonly string[];
		/** Toolbar gambar Geoman; HP tanpa toolbar (layar sempit). */
		tools?: boolean;
		/** Batas bawah zoom awal; HP memakai lebih kecil agar semua daerah muat. */
		minZoom?: number;
		onselect: (id: string | undefined) => void;
		label: string;
	} = $props();

	// eslint-disable-next-line no-useless-assignment -- uid di <script module>: penghitung bersama semua instance.
	const hatchId = `sp-hatch-${++uid}`;
	let el: HTMLDivElement;
	let L = $state.raw<typeof import('leaflet')>();
	let map = $state.raw<LeafletMap>();
	let shapes = $state.raw(new Map<string, Polygon>());
	let labels = $state.raw(new Map<string, Tooltip>());
	const LABEL_ZOOM = 11;
	let zoomedOut = $state(false);

	onMount(() => {
		let disposed = false;
		let m: LeafletMap | undefined;
		let ro: ResizeObserver | undefined;

		void loadLeaflet().then((lib) => {
			if (disposed) return;
			// Scroll-zoom dimatikan agar halaman tetap bisa di-scroll melewati peta.
			m = lib.map(el, { scrollWheelZoom: false, zoomSnap: 1 });
			m.attributionControl.setPrefix(false);
			lib.tileLayer(OSM_TILES, { maxZoom: 19, attribution: HDX_ATTRIBUTION }).addTo(m);
			if (tools)
				m.pm.addControls({
					position: 'topright',
					drawMarker: false,
					drawCircleMarker: false,
					drawPolyline: false,
					drawText: false,
					cutPolygon: false,
					rotateMode: false
				});
			// Zoom bulat terbesar yang memuat `view`, tapi minimal `minZoom`.
			const b = lib.latLngBounds(view);
			m.setView(b.getCenter(), Math.max(m.getBoundsZoom(b), minZoom));
			// Label baru terbaca pada LABEL_ZOOM ke atas; di bawahnya label saling tumpuk,
			// jadi disembunyikan (ketuk daerah untuk rinciannya).
			const sync = () => (zoomedOut = (m?.getZoom() ?? 0) < LABEL_ZOOM);
			sync();
			m.on('zoomend', sync);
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
		// Map biasa disengaja: diisi lalu diganti utuh ke `$state.raw` (shapes/labels), bukan diubah di tempat.
		/* eslint-disable svelte/prefer-svelte-reactivity */
		const next = new Map<string, Polygon>();
		const nextLabels = new Map<string, Tooltip>();
		/* eslint-enable svelte/prefer-svelte-reactivity */
		for (const a of areas) {
			// GeoJSON menyimpan [lng, lat]; Leaflet butuh [lat, lng].
			const latlngs = L.GeoJSON.coordsToLatLngs(a.shape, 2);
			const p = L.polygon(latlngs, { className: `sp-region sp-${a.kind}`, pmIgnore: true });
			// Daerah 0 teks ("Belum ada data") tidak bisa dipilih: tidak ada teks untuk disaring.
			if (a.kind !== 'empty') p.on('click', () => onselect(a.id === selectedNow() ? undefined : a.id));
			// Tidak bisa diklik dan labelnya baru muncul di zoom 11: nama + keterangan lewat tooltip hover.
			if (a.kind === 'empty')
				p.bindTooltip(labelContent(a.name, 'Belum ada data'), { sticky: true, direction: 'top', className: 'sp-tip' });
			p.addTo(group);
			next.set(a.id, p);

			const symbol = a.kind === 'nodata' || a.kind === 'empty' ? '' : `${SENTIMENT_LABEL[a.kind].symbol} `;
			const t = L.tooltip({
				permanent: true,
				direction: 'center',
				className: `sp-label sp-label-${a.kind === 'empty' ? 'nodata' : a.kind}`
			})
				.setLatLng(a.labelAt ?? p.getBounds().getCenter())
				.setContent(labelContent(a.short, a.kind === 'empty' ? 'Belum ada data' : symbol + a.value))
				.addTo(group);
			nextLabels.set(a.id, t);
		}
		addHatch();
		shapes = next;
		labels = nextLabels;
		return () => group.remove();
	});

	// Dibangun dengan DOM (bukan string HTML): nama daerah nanti datang dari backend.
	function labelContent(name: string, value: string) {
		const wrap = document.createElement('span');
		for (const [cls, text] of [['sp-label-name', name], ['sp-label-value', value]]) {
			const s = document.createElement('span');
			s.className = cls;
			s.textContent = text;
			wrap.append(s);
		}
		return wrap;
	}

	// Dibaca lewat fungsi agar klik memakai nilai terbaru tanpa menggambar ulang poligon.
	function selectedNow() {
		return selected;
	}

	// Pola arsir untuk "Data kurang" di dalam SVG overlay Leaflet (warna dari token lewat CSS).
	function addHatch() {
		const svg = el.querySelector('.leaflet-overlay-pane svg');
		if (!svg || svg.querySelector(`#${hatchId}`)) return;
		const ns = 'http://www.w3.org/2000/svg';
		const defs = document.createElementNS(ns, 'defs');
		defs.innerHTML = `<pattern id="${hatchId}" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><rect class="sp-hatch-bg" width="8" height="8"/><rect class="sp-hatch-line" width="3" height="8"/></pattern>`;
		svg.prepend(defs);
	}

	$effect(() => {
		for (const [id, p] of shapes) {
			p.getElement()?.classList.toggle('sp-selected', id === selected);
			if (id === selected) p.bringToFront();
		}
	});

	$effect(() => {
		const off = new Set(dimmed);
		for (const [id, p] of shapes) p.getElement()?.classList.toggle('sp-dim', off.has(id));
		for (const [id, t] of labels) t.getElement()?.classList.toggle('sp-dim', off.has(id));
	});
</script>

<div
	bind:this={el}
	role="region"
	aria-label={label}
	class="sp-map size-full min-h-80 overflow-hidden rounded-lg"
	class:sp-zoomed-out={zoomedOut}
	style:--sp-hatch="url(#{hatchId})"
></div>

<style>
	.sp-map:global(.leaflet-container) {
		background: var(--sp-surface-sunken);
		font-family: inherit;
	}
	/* Tile OSM hanya punya versi terang: dibalik agar menyatu dengan tema gelap. */
	:global([data-theme='dark']) .sp-map :global(.leaflet-tile-pane) {
		filter: invert(1) hue-rotate(180deg) brightness(0.95) contrast(0.9);
	}

	.sp-map :global(.leaflet-control-attribution) {
		font-size: 10px;
		line-height: 14px;
	}

	.sp-map :global(.sp-region) {
		stroke: var(--sp-border-strong);
		stroke-width: 1.5;
		fill-opacity: 0.88;
		cursor: pointer;
		transition:
			fill-opacity 0.2s,
			stroke-width 0.2s;
	}
	.sp-map :global(.sp-region:hover) {
		fill-opacity: 1;
	}
	.sp-map :global(.sp-pos) {
		fill: var(--sp-pos);
	}
	.sp-map :global(.sp-neu) {
		fill: var(--sp-neu);
	}
	.sp-map :global(.sp-neg) {
		fill: var(--sp-neg);
	}
	.sp-map :global(.sp-nodata) {
		fill: var(--sp-hatch);
		fill-opacity: 1;
	}
	.sp-map :global(.sp-empty) {
		fill: var(--sp-empty);
		cursor: default;
	}
	.sp-map :global(.sp-hatch-bg) {
		fill: var(--sp-surface);
	}
	.sp-map :global(.sp-hatch-line) {
		fill: var(--sp-nodata);
	}
	.sp-map :global(.sp-region.sp-selected) {
		stroke: var(--sp-ink);
		stroke-width: 3.5;
		fill-opacity: 1;
	}

	/* "Sorot di peta": daerah lain diredupkan, labelnya ikut redup dan memakai warna teks biasa. */
	.sp-map :global(.sp-region.sp-dim) {
		fill-opacity: 0.18;
	}
	.sp-map :global(.sp-region.sp-dim:hover) {
		fill-opacity: 0.4;
	}
	.sp-map :global(.sp-label.sp-dim) {
		color: var(--sp-ink);
		background: transparent;
		opacity: 0.5;
	}

	/* Label daerah: dua baris (nama, skor mono), tanpa kotak kecuali "Data kurang". */
	.sp-map :global(.sp-label > span) {
		display: flex;
		flex-direction: column;
		align-items: center;
	}
	.sp-map :global(.sp-label) {
		display: flex;
		flex-direction: column;
		align-items: center;
		padding: 0;
		border: 0;
		background: transparent;
		box-shadow: none;
		font-size: 11px;
		line-height: 14px;
		font-weight: 600;
		text-align: center;
		pointer-events: none;
	}
	.sp-map :global(.sp-label::before) {
		display: none;
	}
	.sp-map :global(.sp-label-value) {
		font-family: 'JetBrains Mono', ui-monospace, monospace;
		font-weight: 500;
	}
	.sp-map :global(.sp-label-pos) {
		color: var(--sp-on-pos);
	}
	.sp-map :global(.sp-label-neu) {
		color: var(--sp-on-neu);
	}
	.sp-map :global(.sp-label-neg) {
		color: var(--sp-on-neg);
	}
	.sp-map :global(.sp-label-nodata) {
		padding: 2px 6px;
		border-radius: 4px;
		background: var(--sp-surface);
		color: var(--sp-ink);
	}
	/* Tooltip hover daerah "Belum ada data": kotak kecil dengan token tema (ikut tema gelap). */
	.sp-map :global(.sp-tip) {
		padding: 2px 8px;
		border: 1px solid var(--sp-border-strong);
		border-radius: 4px;
		background: var(--sp-surface);
		color: var(--sp-ink);
		box-shadow: none;
		font-size: 11px;
		line-height: 14px;
		font-weight: 600;
	}
	.sp-map :global(.sp-tip::before) {
		display: none;
	}
	.sp-map :global(.sp-tip > span) {
		display: flex;
		flex-direction: column;
	}
	.sp-map.sp-zoomed-out :global(.sp-label) {
		display: none;
	}
</style>
