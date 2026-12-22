// Perhitungan murni untuk efek scroll di landing page (tanpa DOM, mudah diuji).

/** Jeda antar-daerah saat peta "terisi", dalam detik. */
export const REVEAL_STAGGER = 0.12;

/**
 * Urutan daerah diwarnai: barat ke timur (bujur titik tengah), agar warna
 * terlihat menyapu peta. Mengembalikan id dalam urutan tampil.
 */
export function revealOrder(items: { id: string; lng: number }[]): string[] {
	return [...items].sort((a, b) => a.lng - b.lng).map((i) => i.id);
}

/**
 * Bagian timeline scroll untuk tiap kartu langkah, dalam satuan "satu kartu".
 * Kartu ke-i muncul pada [i, i+1] dari total n, jadi kartu terakhir baru
 * utuh tepat di akhir rentang scroll. Sedikit tumpang tindih (overlap) agar
 * kartu berikutnya mulai muncul sebelum yang sebelumnya selesai.
 */
export function stepSegments(n: number, overlap = 0.25): { at: number; duration: number }[] {
	return Array.from({ length: n }, (_, i) => {
		const at = Math.max(0, i - overlap);
		return { at, duration: i + 1 - at };
	});
}
