// Data contoh halaman dashboard. Backend belum punya data, jadi bawaannya KOSONG (tampilan kosong yang
// jujur). Saat dev, `?contoh` mengisi semua bagian dengan data contoh dan `?contoh&kosongkan=a,b`
// mengosongkan bagian terpilih untuk mencoba keadaan setengah terisi.

type Query = { searchParams: { has(name: string): boolean; get(name: string): string | null } };

/** Mode data contoh (dev + `?contoh`), juga saat semua bagian dikosongkan. */
export function isSampleMode(url: Query, dev: boolean): boolean {
	return dev && url.searchParams.has('contoh');
}

/** Bagian yang diisi data contoh. Production atau tanpa `?contoh` → tidak ada. */
export function sampleParts<P extends string>(url: Query, dev: boolean, parts: readonly P[]): Set<P> {
	if (!isSampleMode(url, dev)) return new Set();
	const skip = new Set((url.searchParams.get('kosongkan') ?? '').split(',').map((s) => s.trim()));
	return new Set(parts.filter((p) => !skip.has(p)));
}
