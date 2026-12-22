// Posisi kartu di carousel coverflow. Logika murni; animasinya di RegionPreview.

/**
 * Jarak melingkar kartu `i` dari kartu aktif, dalam rentang
 * [-floor(n/2), ceil(n/2) - 1]: 0 = tengah, negatif = kiri, positif = kanan.
 */
export function coverflowOffset(i: number, active: number, n: number): number {
	const half = Math.floor(n / 2);
	return ((((i - active + half) % n) + n) % n) - half;
}

/** Target transform kartu untuk offset tertentu. Lebih dari satu langkah = tersembunyi. */
export function coverflowPose(offset: number) {
	const side = Math.sign(offset);
	const far = Math.abs(offset) > 1;
	return {
		x: `${side * (far ? 80 : 58)}%`,
		rotateY: offset === 0 ? 0 : -side * 38,
		scale: offset === 0 ? 1 : 0.8,
		opacity: far ? 0 : 1,
		/** Kerudung peredup di atas kartu samping. */
		veil: offset === 0 ? 0 : 0.6,
		zIndex: 10 - Math.abs(offset)
	};
}
