// Pemuat Leaflet + Geoman bersama. Geoman memasang dirinya ke `L` global,
// jadi Leaflet wajib selesai dimuat lebih dulu. Dimuat dinamis agar Leaflet
// tidak ikut di bundle awal halaman.
import type { Sentiment } from '#lib/sentiment.js';

/** Koordinat MultiPolygon GeoJSON: poligon → ring → titik [lng, lat]. */
export type MultiPolygonCoords = number[][][][];

/** Satu daerah di peta: batas wilayah administratif, diwarnai sesuai sentimen. */
export type MapRegion = {
	id: string;
	name: string;
	shape: MultiPolygonCoords;
	kind: Sentiment;
};

let loading: Promise<typeof import('leaflet')> | undefined;

export function loadLeaflet() {
	return (loading ??= (async () => {
		const L = (await import('leaflet')).default;
		await import('@geoman-io/leaflet-geoman-free');
		return L;
	})());
}

export const OSM_TILES = 'https://tile.openstreetmap.org/{z}/{x}/{y}.png';
export const OSM_ATTRIBUTION =
	'&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> · Batas: BPS/<a href="https://www.geoboundaries.org">geoBoundaries</a>';

/** Atribusi peta dashboard: batas BPS lewat HDX/OCHA (CC BY-IGO). */
export const HDX_ATTRIBUTION =
	'&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> · Batas: BPS/<a href="https://data.humdata.org/dataset/cod-ab-idn">OCHA HDX</a>';
