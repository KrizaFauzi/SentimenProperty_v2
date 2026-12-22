// Konfirmasi dua langkah untuk aksi yang tidak bisa dibatalkan (mis. hapus model):
// klik pertama hanya menyiagakan baris itu, klik kedua dalam `timeout` ms baru menjalankan.
// Satu siaga dalam satu waktu; siaga batal sendiri bila dibiarkan.

export type Confirm = {
	/** true = klik kedua pada id yang sedang siaga (jalankan aksinya); false = baru disiagakan. */
	press(id: string): boolean;
	/** Batalkan siaga yang ada. */
	cancel(): void;
};

export function createConfirm(opts: { timeout: number; onChange: (armed: string | null) => void }): Confirm {
	let armed: string | null = null;
	let timer: ReturnType<typeof setTimeout> | undefined;

	function set(id: string | null) {
		clearTimeout(timer);
		timer = undefined;
		if (armed === id) return;
		armed = id;
		opts.onChange(id);
	}

	return {
		press(id) {
			if (armed === id) {
				set(null);
				return true;
			}
			set(id);
			timer = setTimeout(() => set(null), opts.timeout);
			return false;
		},
		cancel: () => set(null)
	};
}
